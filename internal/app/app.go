package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/qdxiao/ddk/internal/claude"
	"github.com/qdxiao/ddk/internal/codex"
	ddkcore "github.com/qdxiao/ddk/internal/core"
	"github.com/qdxiao/ddk/internal/gitinfo"
	ddkhook "github.com/qdxiao/ddk/internal/hook"
	ddkinstall "github.com/qdxiao/ddk/internal/install"
	ddkmcp "github.com/qdxiao/ddk/internal/mcp"
	"github.com/qdxiao/ddk/internal/model"
	"github.com/qdxiao/ddk/internal/reconcile"
	searcher "github.com/qdxiao/ddk/internal/search"
	"github.com/qdxiao/ddk/internal/store"
)

type runtime struct {
	version string
	in      io.Reader
	out     io.Writer
	errOut  io.Writer
	store   *store.Store
}

func Run(args []string, version string, in io.Reader, out, errOut io.Writer) error {
	if len(args) == 0 {
		usage(out)
		return nil
	}
	path, err := store.DefaultPath()
	if err != nil {
		return err
	}
	r := &runtime{version: version, in: in, out: out, errOut: errOut, store: store.New(path)}
	switch args[0] {
	case "create", "new":
		return r.create(args[1:])
	case "list", "ls":
		return r.list(args[1:])
	case "all":
		return r.all(args[1:])
	case "open", "o":
		return r.open(args[1:])
	case "last":
		return r.last(args[1:])
	case "fork":
		return r.fork(args[1:])
	case "favorite", "fav", "pin":
		return r.favorite(args[1:])
	case "status":
		return r.setStatus(args[1:])
	case "projects":
		return r.projects(args[1:])
	case "edit":
		return r.edit(args[1:])
	case "sync":
		return r.sync(args[1:])
	case "archive":
		return r.archive(args[1:])
	case "unarchive":
		return r.unarchive(args[1:])
	case "forget":
		return r.forget(args[1:])
	case "export":
		return r.exportData(args[1:])
	case "import":
		return r.importData(args[1:])
	case "shell-init":
		return r.shellInit(args[1:])
	case "doctor":
		return r.doctor(args[1:])
	case "hook":
		return r.hook(args[1:])
	case "mcp-server":
		return ddkmcp.Serve(r.in, r.out, r.store)
	case "daemon":
		return r.daemon(args[1:])
	case "install":
		return r.install(args[1:])
	case "version", "--version", "-v":
		fmt.Fprintln(out, version)
		return nil
	case "help", "--help", "-h":
		usage(out)
		return nil
	default:
		return fmt.Errorf("unknown command %q; run ddk help", args[0])
	}
}

func usage(out io.Writer) {
	fmt.Fprintln(out, `ddk - manage and open Codex CLI and Claude Code sessions

Usage:
  ddk create [flags]             Create a managed Codex or Claude session
  ddk list [flags] [query]       List, search, and optionally open sessions
  ddk all [flags]                Pure list of every managed session
  ddk open [flags] [query]       Open a matching session
  ddk last                       Open the most recently used session
  ddk fork [flags] [query]       Fork a session with its original tool
  ddk favorite [query]           Toggle or set favorite/pinned state
  ddk status <state> [query]     Set todo/doing/blocked/done
  ddk projects                   Show sessions grouped by project
  ddk edit [flags] [query]       Edit local metadata
  ddk sync [--provider TOOL]     Import and refresh sessions
  ddk archive [query]            Archive a session
  ddk unarchive [query]          Restore an archived session
  ddk forget [query]             Remove only the ddk metadata
  ddk export [--output FILE]     Export metadata as JSON
  ddk import FILE                Merge imported metadata
  ddk shell-init <shell>         Print shell aliases/completion setup
  ddk doctor                     Check the installation
  ddk hook session-start          Register a Codex session from a lifecycle hook
  ddk mcp-server                  Run the ddk Session Mesh MCP server over stdio
  ddk daemon [--once]             Reconcile Codex sessions in the background
  ddk install codex               Install the Codex plugin and background monitor
  ddk version                    Print the ddk version

Run "ddk <command> -h" for command-specific flags.`)
}

func (r *runtime) hook(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ddk hook <session-start|lifecycle>")
	}
	switch args[0] {
	case "session-start":
		return ddkhook.SessionStart(r.in, r.out, r.store)
	case "lifecycle":
		return ddkhook.Lifecycle(r.in, r.out, r.store)
	default:
		return errors.New("usage: ddk hook <session-start|lifecycle>")
	}
}

func (r *runtime) daemon(args []string) error {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	once := fs.Bool("once", false, "run one reconciliation pass and exit")
	interval := fs.Duration("interval", 5*time.Second, "time between reconciliation passes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *interval < 5*time.Second {
		return errors.New("daemon interval must be at least 5s")
	}
	run := func() error {
		report, err := reconcile.Once(r.store, r.errOut)
		if err != nil {
			return err
		}
		if os.Getenv("DDK_DEBUG") != "" {
			fmt.Fprintf(r.errOut, "ddk: reconciliation saw=%d observed=%d skipped=%d errors=%d\n", report.Seen, report.Observed, report.Skipped, len(report.Errors))
		}
		for _, item := range report.Errors {
			fmt.Fprintln(r.errOut, "ddk: reconcile:", item)
		}
		return nil
	}
	if *once {
		return run()
	}
	socketPath, err := ddkcore.DefaultSocketPath()
	if err != nil {
		return err
	}
	coreService, err := ddkcore.Listen(socketPath, r.store)
	if err != nil {
		return fmt.Errorf("start ddk core service: %w", err)
	}
	defer coreService.Close()
	ctx, stop := signal.NotifyContext(signalContext(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for {
		if err := run(); err != nil {
			fmt.Fprintln(r.errOut, "ddk: reconcile:", err)
		}
		timer := time.NewTimer(*interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

// signalContext is separated so daemon setup remains small and testable.
func signalContext() context.Context { return context.Background() }

func (r *runtime) install(args []string) error {
	if len(args) != 1 || args[0] != "codex" {
		return errors.New("usage: ddk install codex")
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate ddk executable: %w", err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(executable); resolveErr == nil {
		executable = resolved
	}
	result, err := ddkinstall.Codex(executable, "", "")
	if err != nil {
		return err
	}
	fmt.Fprintf(r.out, "Codex 集成安装完成。\nddk：%s\n插件：%s\n后台监测：%s\n请在 Codex 中打开 /hooks，审核并信任 ddk-session-mesh 的全部生命周期 Hook（SessionStart、UserPromptSubmit、PreToolUse、PostToolUse、PermissionRequest、Stop、Interrupt、SessionEnd）；然后新建或重新打开一个 Codex 对话。\n", result.Executable, result.PluginDir, result.LaunchAgent)
	if result.Warning != "" {
		fmt.Fprintf(r.out, "警告：后台监测未能由当前进程重新加载：%s\n请退出并重新打开 Codex，或在普通终端重新运行 ddk install codex。插件与托管二进制已经更新。\n", result.Warning)
	}
	return nil
}

func (r *runtime) create(args []string) error {
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	name := fs.String("name", "", "session title")
	description := fs.String("description", "", "session description")
	priority := fs.String("priority", "", "P0, P1, P2, or P3")
	tags := fs.String("tags", "", "comma-separated tags")
	cwd := fs.String("cwd", "", "session working directory")
	noOpen := fs.Bool("no-open", false, "create without opening the selected CLI")
	prompt := fs.String("prompt", "", "optional first prompt sent after resume")
	workflow := fs.String("status", "todo", "todo, doing, blocked, or done")
	favorite := fs.Bool("favorite", false, "favorite and pin the session")
	provider := fs.String("provider", "", "codex or claude")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reader := bufio.NewReader(r.in)
	var err error
	if strings.TrimSpace(*provider) == "" {
		if isTerminal(r.in) {
			*provider, err = ask(reader, r.out, "工具 codex/claude", "codex")
			if err != nil {
				return err
			}
		} else {
			*provider = "codex"
		}
	}
	*provider, err = validProvider(*provider)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		*name, err = ask(reader, r.out, "名称", "")
		if err != nil {
			return err
		}
	}
	if strings.TrimSpace(*description) == "" && isTerminal(r.in) {
		*description, err = ask(reader, r.out, "描述（可选）", "")
		if err != nil {
			return err
		}
	}
	if strings.TrimSpace(*priority) == "" {
		if isTerminal(r.in) {
			*priority, err = ask(reader, r.out, "优先级 P0/P1/P2/P3", "P2")
			if err != nil {
				return err
			}
		} else {
			*priority = "P2"
		}
	}
	*priority, err = validPriority(*priority)
	if err != nil {
		return err
	}
	if *cwd == "" {
		*cwd, err = os.Getwd()
		if err != nil {
			return err
		}
		if isTerminal(r.in) {
			*cwd, err = ask(reader, r.out, "工作目录", *cwd)
			if err != nil {
				return err
			}
		}
	}
	*cwd, err = validDirectory(*cwd)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		return errors.New("name cannot be empty")
	}
	*workflow, err = validWorkflowStatus(*workflow)
	if err != nil {
		return err
	}
	now := time.Now()
	git := gitinfo.Detect(*cwd)
	session := model.Session{
		Provider: *provider,
		Title:    strings.TrimSpace(*name), Description: strings.TrimSpace(*description),
		Priority: *priority, Tags: splitTags(*tags), CWD: *cwd, Status: "active", WorkflowStatus: *workflow, Favorite: *favorite,
		Project: git.Project, RepoRoot: git.Root, GitBranch: git.Branch,
		CreatedAt: now, UpdatedAt: now, LastSyncedAt: now,
	}
	if *provider == "codex" {
		client, startErr := codex.Start(r.errOut)
		if startErr != nil {
			return startErr
		}
		thread, createErr := client.CreateThread(*cwd, strings.TrimSpace(*name))
		if createErr == nil && *favorite {
			createErr = client.SetPinned(thread.ID, true)
		}
		_ = client.Close()
		if createErr != nil {
			return fmt.Errorf("create Codex session: %w", createErr)
		}
		session.SessionID, session.Started = thread.ID, true
		session.CodexName, session.CodexPreview = strings.TrimSpace(*name), thread.Preview
	} else {
		if _, findErr := claude.FindBinary(); findErr != nil {
			return findErr
		}
		session.SessionID, err = claude.NewSessionID()
		if err != nil {
			return err
		}
	}
	if err := r.store.Upsert(session); err != nil {
		return fmt.Errorf("session %s was created, but metadata could not be saved: %w", session.SessionID, err)
	}
	fmt.Fprintf(r.out, "已创建 [%s] %s (%s)\n", session.Provider, session.Title, session.SessionID)
	if *noOpen {
		return nil
	}
	return r.launch(session, *prompt)
}

func (r *runtime) list(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	plain := fs.Bool("plain", false, "print without interactive selection")
	asJSON := fs.Bool("json", false, "print JSON")
	archived := fs.Bool("archived", false, "include archived sessions")
	priority := fs.String("priority", "", "filter by comma-separated priorities")
	tag := fs.String("tag", "", "filter by tag")
	cwd := fs.String("cwd", "", "filter by exact working directory")
	workflow := fs.String("status", "", "filter by workflow status")
	project := fs.String("project", "", "filter by project name")
	favorites := fs.Bool("favorites", false, "show favorites only")
	provider := fs.String("provider", "", "filter by codex or claude")
	group := fs.String("group", "", "group output by project")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.Join(fs.Args(), " ")
	sessions, err := r.store.List()
	if err != nil {
		return err
	}
	sessions = filterMetadata(filterSessions(sessions, *priority, *tag, *cwd), *workflow, *project, *favorites)
	sessions = filterProvider(sessions, *provider)
	sessions = searcher.Sessions(sessions, query, *archived)
	if *asJSON {
		encoder := json.NewEncoder(r.out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(sessions)
	}
	if len(sessions) == 0 || *plain || !isTerminal(r.in) {
		if *group == "project" {
			printGroupedSessions(r.out, sessions)
		} else {
			printSessions(r.out, sessions)
		}
		return nil
	}
	selected, ok, err := choose(r.in, r.out, sessions)
	if err != nil || !ok {
		return err
	}
	return r.launch(selected, "")
}

func (r *runtime) open(args []string) error {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	prompt := fs.String("prompt", "", "optional follow-up prompt")
	archived := fs.Bool("archived", false, "include archived sessions")
	if err := fs.Parse(args); err != nil {
		return err
	}
	session, err := r.resolve(strings.Join(fs.Args(), " "), *archived)
	if err != nil {
		return err
	}
	return r.launch(session, *prompt)
}

func (r *runtime) edit(args []string) error {
	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	name := fs.String("name", "", "new title")
	description := fs.String("description", "", "new description")
	priority := fs.String("priority", "", "new priority")
	tags := fs.String("tags", "", "replacement comma-separated tags")
	cwd := fs.String("cwd", "", "new working directory")
	workflow := fs.String("status", "", "todo, doing, blocked, or done")
	if err := fs.Parse(args); err != nil {
		return err
	}
	session, err := r.resolve(strings.Join(fs.Args(), " "), true)
	if err != nil {
		return err
	}
	interactive := *name == "" && *description == "" && *priority == "" && *tags == "" && *cwd == "" && *workflow == ""
	reader := bufio.NewReader(r.in)
	if interactive {
		if !isTerminal(r.in) {
			return errors.New("edit needs flags when stdin is not a terminal")
		}
		if *name, err = ask(reader, r.out, "名称", session.Title); err != nil {
			return err
		}
		if *description, err = ask(reader, r.out, "描述", session.Description); err != nil {
			return err
		}
		if *priority, err = ask(reader, r.out, "优先级", session.Priority); err != nil {
			return err
		}
		if *tags, err = ask(reader, r.out, "标签（逗号分隔）", strings.Join(session.Tags, ",")); err != nil {
			return err
		}
		if *cwd, err = ask(reader, r.out, "工作目录", session.CWD); err != nil {
			return err
		}
		if *workflow, err = ask(reader, r.out, "状态 todo/doing/blocked/done", session.WorkflowStatus); err != nil {
			return err
		}
	}
	if *name != "" && strings.TrimSpace(*name) != session.Title {
		if session.Provider == "codex" {
			client, startErr := codex.Start(r.errOut)
			if startErr != nil {
				return startErr
			}
			setErr := client.SetName(session.SessionID, strings.TrimSpace(*name))
			_ = client.Close()
			if setErr != nil {
				return fmt.Errorf("update Codex session name: %w", setErr)
			}
			session.CodexName = strings.TrimSpace(*name)
		}
		session.Title = strings.TrimSpace(*name)
	}
	if interactive || *description != "" {
		session.Description = strings.TrimSpace(*description)
	}
	if *priority != "" {
		session.Priority, err = validPriority(*priority)
		if err != nil {
			return err
		}
	}
	if interactive || *tags != "" {
		session.Tags = splitTags(*tags)
	}
	if *cwd != "" {
		session.CWD, err = validDirectory(*cwd)
		if err != nil {
			return err
		}
		git := gitinfo.Detect(session.CWD)
		session.Project, session.RepoRoot, session.GitBranch = git.Project, git.Root, git.Branch
	}
	if *workflow != "" {
		session.WorkflowStatus, err = validWorkflowStatus(*workflow)
		if err != nil {
			return err
		}
	}
	session.UpdatedAt = time.Now()
	if err := r.store.Upsert(session); err != nil {
		return err
	}
	fmt.Fprintln(r.out, "已更新", session.Title)
	return nil
}

func (r *runtime) sync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	archived := fs.Bool("archived", false, "sync archived sessions")
	provider := fs.String("provider", "all", "sync codex, claude, or all")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var err error
	*provider, err = validSyncProvider(*provider)
	if err != nil {
		return err
	}
	added, updated := 0, 0
	if *provider == "all" || *provider == "codex" {
		a, u, syncErr := r.syncCodex(*archived)
		if syncErr != nil {
			return syncErr
		}
		added, updated = added+a, updated+u
	}
	if *provider == "all" || *provider == "claude" {
		a, u, syncErr := r.syncClaude()
		if syncErr != nil {
			return syncErr
		}
		added, updated = added+a, updated+u
	}
	fmt.Fprintf(r.out, "同步完成：新增 %d，更新 %d\n", added, updated)
	return nil
}

func (r *runtime) syncCodex(archived bool) (int, int, error) {
	client, err := codex.Start(r.errOut)
	if err != nil {
		return 0, 0, err
	}
	threads, listErr := client.ListThreads(archived)
	_ = client.Close()
	if listErr != nil {
		return 0, 0, fmt.Errorf("list Codex sessions: %w", listErr)
	}
	added, updated := 0, 0
	now := time.Now()
	for _, thread := range threads {
		existing, found, err := r.store.Get(thread.ID)
		if err != nil {
			return added, updated, err
		}
		if !found {
			title := strings.TrimSpace(thread.Name)
			if title == "" {
				title = truncate(strings.TrimSpace(thread.Preview), 60)
			}
			if title == "" {
				title = "Codex session " + shortID(thread.ID)
			}
			created := unixTime(thread.CreatedAt, now)
			existing = model.Session{Provider: "codex", SessionID: thread.ID, Started: true, Title: title, Priority: "P2", CWD: thread.CWD, Status: "active", WorkflowStatus: "todo", CreatedAt: created, UpdatedAt: created}
			added++
		} else {
			updated++
		}
		if archived {
			existing.Status = "archived"
		} else {
			existing.Status = "active"
		}
		if thread.Name != "" {
			existing.CodexName = thread.Name
		}
		existing.CodexPreview = thread.Preview
		existing.Favorite = thread.IsPinned
		if existing.CWD == "" {
			existing.CWD = thread.CWD
		}
		if thread.UpdatedAt > 0 {
			existing.UpdatedAt = time.Unix(thread.UpdatedAt, 0)
		}
		git := gitinfo.Detect(existing.CWD)
		existing.Project, existing.RepoRoot, existing.GitBranch = git.Project, git.Root, git.Branch
		existing.LastSyncedAt = now
		if err := r.store.Upsert(existing); err != nil {
			return added, updated, err
		}
	}
	return added, updated, nil
}

func (r *runtime) syncClaude() (int, int, error) {
	sessions, err := claude.ListSessions()
	if err != nil {
		return 0, 0, fmt.Errorf("list Claude sessions: %w", err)
	}
	added, updated := 0, 0
	now := time.Now()
	for _, remote := range sessions {
		existing, found, getErr := r.store.Get(remote.ID)
		if getErr != nil {
			return added, updated, getErr
		}
		if !found {
			title := strings.TrimSpace(remote.Title)
			if title == "" {
				title = "Claude session " + shortID(remote.ID)
			}
			created := remote.CreatedAt
			if created.IsZero() {
				created = now
			}
			existing = model.Session{Provider: "claude", SessionID: remote.ID, Started: true, Title: title, Priority: "P2", CWD: remote.CWD, Status: "active", WorkflowStatus: "todo", CreatedAt: created, UpdatedAt: created}
			added++
		} else {
			if existing.Provider != "claude" {
				continue
			}
			updated++
		}
		existing.Started = true
		existing.CodexPreview = remote.Preview
		if existing.CWD == "" {
			existing.CWD = remote.CWD
		}
		if !remote.UpdatedAt.IsZero() {
			existing.UpdatedAt = remote.UpdatedAt
		}
		git := gitinfo.Detect(existing.CWD)
		existing.Project, existing.RepoRoot = git.Project, git.Root
		existing.GitBranch = remote.GitBranch
		if existing.GitBranch == "" {
			existing.GitBranch = git.Branch
		}
		existing.LastSyncedAt = now
		if err := r.store.Upsert(existing); err != nil {
			return added, updated, err
		}
	}
	return added, updated, nil
}

func (r *runtime) archive(args []string) error {
	fs := flag.NewFlagSet("archive", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	all := fs.Bool("all", false, "archive all matching sessions")
	workflow := fs.String("status", "", "archive sessions with this workflow status")
	project := fs.String("project", "", "archive sessions in this project")
	priority := fs.String("priority", "", "archive sessions with these priorities")
	yes := fs.Bool("yes", false, "skip bulk confirmation")
	dryRun := fs.Bool("dry-run", false, "preview bulk archive without changing anything")
	if err := fs.Parse(args); err != nil {
		return err
	}
	bulk := *all || *workflow != "" || *project != "" || *priority != ""
	if bulk {
		if *workflow != "" {
			if _, err := validWorkflowStatus(*workflow); err != nil {
				return err
			}
		}
		sessions, err := r.store.List()
		if err != nil {
			return err
		}
		sessions = filterSessions(sessions, *priority, "", "")
		sessions = filterMetadata(sessions, *workflow, *project, false)
		sessions = searcher.Sessions(sessions, strings.Join(fs.Args(), " "), false)
		if len(sessions) == 0 {
			return errors.New("no active sessions match the archive filters")
		}
		printSessions(r.out, sessions)
		if *dryRun {
			fmt.Fprintf(r.out, "预览完成：将归档 %d 个会话\n", len(sessions))
			return nil
		}
		if !*yes {
			if !isTerminal(r.in) {
				return errors.New("bulk archive requires --yes when stdin is not a terminal")
			}
			answer, askErr := ask(bufio.NewReader(r.in), r.out, fmt.Sprintf("归档以上 %d 个会话？y/N", len(sessions)), "N")
			if askErr != nil {
				return askErr
			}
			if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
				fmt.Fprintln(r.out, "已取消")
				return nil
			}
		}
		archivedCount := 0
		var failures []string
		for _, session := range sessions {
			if session.Provider == "codex" {
				if _, err := codex.RunCommand("archive", session.SessionID); err != nil {
					failures = append(failures, fmt.Sprintf("%s: %v", session.Title, err))
					continue
				}
			}
			session.Status = "archived"
			session.UpdatedAt = time.Now()
			if err := r.store.Upsert(session); err != nil {
				failures = append(failures, fmt.Sprintf("%s: %v", session.Title, err))
				continue
			}
			archivedCount++
		}
		fmt.Fprintf(r.out, "批量归档完成：成功 %d，失败 %d\n", archivedCount, len(failures))
		if len(failures) > 0 {
			return errors.New(strings.Join(failures, "; "))
		}
		return nil
	}
	session, err := r.resolve(strings.Join(fs.Args(), " "), false)
	if err != nil {
		return err
	}
	if session.Provider == "codex" {
		if _, err := codex.RunCommand("archive", session.SessionID); err != nil {
			return err
		}
	}
	session.Status = "archived"
	session.UpdatedAt = time.Now()
	if err := r.store.Upsert(session); err != nil {
		return err
	}
	fmt.Fprintln(r.out, "已归档", session.Title)
	return nil
}

func (r *runtime) unarchive(args []string) error {
	fs := flag.NewFlagSet("unarchive", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	session, err := r.resolve(strings.Join(fs.Args(), " "), true)
	if err != nil {
		return err
	}
	if session.Status != "archived" {
		return fmt.Errorf("session %q is not archived", session.Title)
	}
	if session.Provider == "codex" {
		if _, err := codex.RunCommand("unarchive", session.SessionID); err != nil {
			return err
		}
	}
	session.Status = "active"
	session.UpdatedAt = time.Now()
	if err := r.store.Upsert(session); err != nil {
		return err
	}
	fmt.Fprintln(r.out, "已恢复", session.Title)
	return nil
}

func (r *runtime) forget(args []string) error {
	fs := flag.NewFlagSet("forget", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	yes := fs.Bool("yes", false, "skip confirmation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	session, err := r.resolve(strings.Join(fs.Args(), " "), true)
	if err != nil {
		return err
	}
	if !*yes {
		if !isTerminal(r.in) {
			return errors.New("use --yes when stdin is not a terminal")
		}
		answer, err := ask(bufio.NewReader(r.in), r.out, fmt.Sprintf("只移除 %q 的 ddk 元数据？y/N", session.Title), "N")
		if err != nil {
			return err
		}
		if !strings.EqualFold(strings.TrimSpace(answer), "y") && !strings.EqualFold(strings.TrimSpace(answer), "yes") {
			fmt.Fprintln(r.out, "已取消")
			return nil
		}
	}
	if err := r.store.Delete(session.SessionID); err != nil {
		return err
	}
	fmt.Fprintf(r.out, "已移除本地元数据；%s 会话未删除\n", session.Provider)
	return nil
}

func (r *runtime) doctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	if err := fs.Parse(args); err != nil {
		return err
	}
	path, err := codex.FindBinary()
	if err != nil {
		fmt.Fprintln(r.out, "[FAIL] Codex CLI:", err)
		return err
	}
	version, versionErr := codex.RunCommand("--version")
	if versionErr != nil {
		fmt.Fprintln(r.out, "[FAIL] Codex version:", versionErr)
		return versionErr
	}
	fmt.Fprintf(r.out, "[ OK ] Codex CLI: %s (%s)\n", path, strings.TrimSpace(string(version)))
	client, appErr := codex.Start(r.errOut)
	if appErr != nil {
		fmt.Fprintln(r.out, "[FAIL] App Server:", appErr)
		return appErr
	}
	_ = client.Close()
	fmt.Fprintln(r.out, "[ OK ] App Server: initialize succeeded")
	if claudePath, claudeErr := claude.FindBinary(); claudeErr != nil {
		fmt.Fprintln(r.out, "[WARN] Claude Code:", claudeErr)
	} else if claudeVersion, versionErr := claude.Version(); versionErr != nil {
		fmt.Fprintln(r.out, "[WARN] Claude Code version:", versionErr)
	} else {
		fmt.Fprintf(r.out, "[ OK ] Claude Code: %s (%s)\n", claudePath, claudeVersion)
	}
	sessions, storeErr := r.store.List()
	if storeErr != nil {
		fmt.Fprintln(r.out, "[FAIL] Metadata:", storeErr)
		return storeErr
	}
	fmt.Fprintf(r.out, "[ OK ] Metadata: %s (%d sessions)\n", r.store.Path(), len(sessions))
	return nil
}

func (r *runtime) resolve(query string, includeArchived bool) (model.Session, error) {
	sessions, err := r.store.List()
	if err != nil {
		return model.Session{}, err
	}
	matches := searcher.Sessions(sessions, strings.TrimSpace(query), includeArchived)
	if len(matches) == 0 {
		if query == "" {
			return model.Session{}, errors.New("no managed sessions; run ddk create or ddk sync")
		}
		return model.Session{}, fmt.Errorf("no session matches %q", query)
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if !isTerminal(r.in) {
		return model.Session{}, fmt.Errorf("%d sessions match; run ddk list --plain %q to inspect them", len(matches), query)
	}
	selected, ok, err := choose(r.in, r.out, matches)
	if err != nil {
		return model.Session{}, err
	}
	if !ok {
		return model.Session{}, errors.New("selection cancelled")
	}
	return selected, nil
}

func (r *runtime) launch(session model.Session, prompt string) error {
	if session.Status == "archived" {
		return errors.New("session is archived; run ddk unarchive before opening")
	}
	git := gitinfo.Detect(session.CWD)
	session.Project, session.RepoRoot, session.GitBranch = git.Project, git.Root, git.Branch
	store.TouchOpened(&session)
	if err := r.store.Upsert(session); err != nil {
		return err
	}
	if session.Provider == "claude" {
		var err error
		if !session.Started && session.ForkedFrom != "" {
			err = claude.LaunchFork(session.ForkedFrom, session.SessionID, session.Title, session.CWD, prompt, r.in, r.out, r.errOut)
		} else if !session.Started {
			err = claude.LaunchNew(session.SessionID, session.Title, session.CWD, prompt, r.in, r.out, r.errOut)
		} else {
			err = claude.LaunchResume(session.SessionID, session.Title, session.CWD, prompt, r.in, r.out, r.errOut)
		}
		if err != nil {
			return err
		}
		if !session.Started {
			session.Started = true
			session.UpdatedAt = time.Now()
			return r.store.Upsert(session)
		}
		return nil
	}
	return codex.Launch(session.SessionID, session.CWD, prompt, r.in, r.out, r.errOut)
}

func ask(reader *bufio.Reader, out io.Writer, label, defaultValue string) (string, error) {
	if defaultValue == "" {
		fmt.Fprintf(out, "%s: ", label)
	} else {
		fmt.Fprintf(out, "%s [%s]: ", label, defaultValue)
	}
	value, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultValue, nil
	}
	return value, nil
}

func choose(in io.Reader, out io.Writer, sessions []model.Session) (model.Session, bool, error) {
	printSessions(out, sessions)
	fmt.Fprint(out, "选择会话编号（0 取消）: ")
	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return model.Session{}, false, err
	}
	number, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || number < 0 || number > len(sessions) {
		return model.Session{}, false, errors.New("invalid selection")
	}
	if number == 0 {
		return model.Session{}, false, nil
	}
	return sessions[number-1], true, nil
}

func printSessions(out io.Writer, sessions []model.Session) {
	if len(sessions) == 0 {
		fmt.Fprintln(out, "没有匹配的会话")
		return
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "#\tTOOL\t★\tPRI\tSTATE\tLIFE\tTITLE\tPROJECT\tBRANCH\tUPDATED\tDESCRIPTION")
	for i, session := range sessions {
		project := session.Project
		if project == "" {
			project = filepath.Base(session.CWD)
		}
		if project == "." || project == string(filepath.Separator) {
			project = session.CWD
		}
		favorite := ""
		if session.Favorite {
			favorite = "★"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", i+1, session.Provider, favorite, session.Priority, session.WorkflowStatus, session.Status, truncate(session.Title, 32), truncate(project, 18), truncate(session.GitBranch, 18), relativeTime(recency(session)), truncate(session.Description, 36))
	}
	_ = w.Flush()
}

func printGroupedSessions(out io.Writer, sessions []model.Session) {
	groups := map[string][]model.Session{}
	var names []string
	for _, session := range sessions {
		name := session.Project
		if name == "" {
			name = filepath.Base(session.CWD)
		}
		if _, exists := groups[name]; !exists {
			names = append(names, name)
		}
		groups[name] = append(groups[name], session)
	}
	sort.Strings(names)
	for i, name := range names {
		if i > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "[%s] %d 个会话\n", name, len(groups[name]))
		printSessions(out, groups[name])
	}
}

func filterSessions(sessions []model.Session, priorities, tag, cwd string) []model.Session {
	allowed := map[string]bool{}
	for _, value := range splitTags(priorities) {
		allowed[strings.ToUpper(value)] = true
	}
	out := make([]model.Session, 0, len(sessions))
	for _, session := range sessions {
		if len(allowed) > 0 && !allowed[session.Priority] {
			continue
		}
		if tag != "" && !containsFold(session.Tags, tag) {
			continue
		}
		if cwd != "" && filepath.Clean(session.CWD) != filepath.Clean(cwd) {
			continue
		}
		out = append(out, session)
	}
	return out
}

func filterMetadata(sessions []model.Session, workflow, project string, favorites bool) []model.Session {
	var out []model.Session
	for _, session := range sessions {
		if workflow != "" && !strings.EqualFold(session.WorkflowStatus, workflow) {
			continue
		}
		if project != "" && !strings.EqualFold(session.Project, project) {
			continue
		}
		if favorites && !session.Favorite {
			continue
		}
		out = append(out, session)
	}
	return out
}

func filterProvider(sessions []model.Session, provider string) []model.Session {
	if provider == "" || provider == "all" {
		return sessions
	}
	var out []model.Session
	for _, session := range sessions {
		if strings.EqualFold(session.Provider, provider) {
			out = append(out, session)
		}
	}
	return out
}

func validPriority(value string) (string, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	switch value {
	case "P0", "P1", "P2", "P3":
		return value, nil
	default:
		return "", fmt.Errorf("invalid priority %q; expected P0, P1, P2, or P3", value)
	}
}

func validWorkflowStatus(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "todo", "doing", "blocked", "done":
		return value, nil
	default:
		return "", fmt.Errorf("invalid status %q; expected todo, doing, blocked, or done", value)
	}
}

func validProvider(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "codex", "claude":
		return value, nil
	default:
		return "", fmt.Errorf("invalid provider %q; expected codex or claude", value)
	}
}

func validSyncProvider(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "all" {
		return value, nil
	}
	return validProvider(value)
}

func validDirectory(value string) (string, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if value == "~" {
			value = home
		} else if strings.HasPrefix(value, "~/") {
			value = filepath.Join(home, strings.TrimPrefix(value, "~/"))
		}
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("working directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("working directory is not a directory: %s", abs)
	}
	return filepath.Clean(abs), nil
}

func splitTags(value string) []string {
	seen := map[string]bool{}
	var tags []string
	for _, tag := range strings.Split(value, ",") {
		tag = strings.TrimSpace(tag)
		key := strings.ToLower(tag)
		if tag != "" && !seen[key] {
			seen[key] = true
			tags = append(tags, tag)
		}
	}
	sort.SliceStable(tags, func(i, j int) bool { return strings.ToLower(tags[i]) < strings.ToLower(tags[j]) })
	return tags
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(value, target) {
			return true
		}
	}
	return false
}

func isTerminal(reader io.Reader) bool {
	file, ok := reader.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func truncate(value string, max int) string {
	value = strings.ReplaceAll(strings.TrimSpace(value), "\n", " ")
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max-1]) + "…"
}

func recency(session model.Session) time.Time {
	if !session.LastOpenedAt.IsZero() {
		return session.LastOpenedAt
	}
	if !session.UpdatedAt.IsZero() {
		return session.UpdatedAt
	}
	return session.CreatedAt
}

func relativeTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}
	delta := time.Since(value)
	if delta < time.Minute {
		return "刚刚"
	}
	if delta < time.Hour {
		return fmt.Sprintf("%d分钟前", int(delta.Minutes()))
	}
	if delta < 24*time.Hour {
		return fmt.Sprintf("%d小时前", int(delta.Hours()))
	}
	if delta < 30*24*time.Hour {
		return fmt.Sprintf("%d天前", int(delta.Hours()/24))
	}
	return value.Format("2006-01-02")
}

func unixTime(value int64, fallback time.Time) time.Time {
	if value <= 0 {
		return fallback
	}
	return time.Unix(value, 0)
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}
