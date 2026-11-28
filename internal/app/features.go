package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/qdxiao/ddk/internal/claude"
	"github.com/qdxiao/ddk/internal/codex"
	"github.com/qdxiao/ddk/internal/gitinfo"
	"github.com/qdxiao/ddk/internal/model"
	searcher "github.com/qdxiao/ddk/internal/search"
)

func (r *runtime) all(args []string) error {
	fs := flag.NewFlagSet("all", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	group := fs.String("group", "", "group by project")
	workflow := fs.String("status", "", "filter by workflow status")
	project := fs.String("project", "", "filter by project")
	favorites := fs.Bool("favorites", false, "show favorites only")
	provider := fs.String("provider", "", "filter by codex or claude")
	activeOnly := fs.Bool("active-only", false, "exclude archived sessions")
	if err := fs.Parse(args); err != nil {
		return err
	}
	sessions, err := r.store.List()
	if err != nil {
		return err
	}
	sessions = filterMetadata(sessions, *workflow, *project, *favorites)
	sessions = filterProvider(sessions, *provider)
	sessions = searcher.Sessions(sessions, strings.Join(fs.Args(), " "), !*activeOnly)
	if *asJSON {
		encoder := json.NewEncoder(r.out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(sessions)
	}
	if *group == "project" {
		printGroupedSessions(r.out, sessions)
	} else {
		printSessions(r.out, sessions)
	}
	return nil
}

func (r *runtime) favorite(args []string) error {
	fs := flag.NewFlagSet("favorite", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	on := fs.Bool("on", false, "mark as favorite")
	off := fs.Bool("off", false, "remove favorite")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *on && *off {
		return errors.New("--on and --off cannot be used together")
	}
	session, err := r.resolve(strings.Join(fs.Args(), " "), true)
	if err != nil {
		return err
	}
	pinned := !session.Favorite
	if *on {
		pinned = true
	}
	if *off {
		pinned = false
	}
	if session.Provider == "codex" {
		client, err := codex.Start(r.errOut)
		if err != nil {
			return err
		}
		setErr := client.SetPinned(session.SessionID, pinned)
		_ = client.Close()
		if setErr != nil {
			return fmt.Errorf("update Codex pinned state: %w", setErr)
		}
	}
	session.Favorite = pinned
	session.UpdatedAt = time.Now()
	if err := r.store.Upsert(session); err != nil {
		return err
	}
	if pinned {
		if session.Provider == "codex" {
			fmt.Fprintln(r.out, "已收藏并同步置顶", session.Title)
		} else {
			fmt.Fprintln(r.out, "已收藏", session.Title)
		}
	} else {
		fmt.Fprintln(r.out, "已取消收藏", session.Title)
	}
	return nil
}

func (r *runtime) setStatus(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: ddk status <todo|doing|blocked|done> [query]")
	}
	status, err := validWorkflowStatus(args[0])
	if err != nil {
		return err
	}
	session, err := r.resolve(strings.Join(args[1:], " "), true)
	if err != nil {
		return err
	}
	session.WorkflowStatus = status
	session.UpdatedAt = time.Now()
	if err := r.store.Upsert(session); err != nil {
		return err
	}
	fmt.Fprintf(r.out, "已将 %s 标记为 %s\n", session.Title, status)
	return nil
}

func (r *runtime) last(args []string) error {
	fs := flag.NewFlagSet("last", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	prompt := fs.String("prompt", "", "optional follow-up prompt")
	project := fs.String("project", "", "limit to a project")
	if err := fs.Parse(args); err != nil {
		return err
	}
	sessions, err := r.store.List()
	if err != nil {
		return err
	}
	sessions = filterMetadata(sessions, "", *project, false)
	var active []model.Session
	for _, session := range sessions {
		if session.Status != "archived" {
			active = append(active, session)
		}
	}
	if len(active) == 0 {
		return errors.New("no active managed sessions")
	}
	sort.SliceStable(active, func(i, j int) bool { return recency(active[i]).After(recency(active[j])) })
	return r.launch(active[0], *prompt)
}

func (r *runtime) fork(args []string) error {
	fs := flag.NewFlagSet("fork", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	name := fs.String("name", "", "fork title")
	description := fs.String("description", "", "fork description")
	priority := fs.String("priority", "", "fork priority")
	workflow := fs.String("status", "todo", "fork workflow status")
	noOpen := fs.Bool("no-open", false, "do not open the fork")
	prompt := fs.String("prompt", "", "optional first prompt in the fork")
	if err := fs.Parse(args); err != nil {
		return err
	}
	source, err := r.resolve(strings.Join(fs.Args(), " "), false)
	if err != nil {
		return err
	}
	if *name == "" {
		*name = source.Title + " (fork)"
	}
	if *description == "" {
		*description = source.Description
	}
	if *priority == "" {
		*priority = source.Priority
	}
	*priority, err = validPriority(*priority)
	if err != nil {
		return err
	}
	*workflow, err = validWorkflowStatus(*workflow)
	if err != nil {
		return err
	}
	now := time.Now()
	git := gitinfo.Detect(source.CWD)
	forked := model.Session{
		Provider: source.Provider, Title: strings.TrimSpace(*name), Description: strings.TrimSpace(*description),
		Priority: *priority, WorkflowStatus: *workflow, Tags: append([]string(nil), source.Tags...),
		CWD: source.CWD, Status: "active", Project: git.Project, RepoRoot: git.Root, GitBranch: git.Branch,
		ForkedFrom: source.SessionID, CreatedAt: now, UpdatedAt: now,
	}
	if source.Provider == "claude" {
		forked.SessionID, err = claude.NewSessionID()
		if err != nil {
			return err
		}
		forked.Started = false
	} else {
		client, startErr := codex.Start(r.errOut)
		if startErr != nil {
			return startErr
		}
		thread, forkErr := client.ForkThread(source.SessionID, strings.TrimSpace(*name))
		_ = client.Close()
		if forkErr != nil {
			return fmt.Errorf("fork Codex session: %w", forkErr)
		}
		forked.SessionID = thread.ID
		forked.Started = true
		forked.CodexName = strings.TrimSpace(*name)
		forked.CodexPreview = thread.Preview
		forked.LastSyncedAt = now
	}
	if err := r.store.Upsert(forked); err != nil {
		return fmt.Errorf("fork %s was created, but metadata could not be saved: %w", forked.SessionID, err)
	}
	fmt.Fprintf(r.out, "已分叉 %s -> %s (%s)\n", source.Title, forked.Title, forked.SessionID)
	if *noOpen {
		return nil
	}
	return r.launch(forked, *prompt)
}

func (r *runtime) projects(args []string) error {
	fs := flag.NewFlagSet("projects", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	archived := fs.Bool("archived", false, "include archived sessions")
	if err := fs.Parse(args); err != nil {
		return err
	}
	sessions, err := r.store.List()
	if err != nil {
		return err
	}
	sessions = searcher.Sessions(sessions, "", *archived)
	printGroupedSessions(r.out, sessions)
	return nil
}

type exportFile struct {
	Version    int             `json:"version"`
	ExportedAt time.Time       `json:"exported_at"`
	Sessions   []model.Session `json:"sessions"`
}

func (r *runtime) exportData(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	output := fs.String("output", "-", "output file or - for stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	sessions, err := r.store.List()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(exportFile{Version: 3, ExportedAt: time.Now(), Sessions: sessions}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *output == "-" {
		_, err = r.out.Write(data)
		return err
	}
	if err := writeAtomic(*output, data); err != nil {
		return err
	}
	fmt.Fprintf(r.out, "已导出 %d 个会话到 %s\n", len(sessions), *output)
	return nil
}

func (r *runtime) importData(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	replace := fs.Bool("replace", false, "replace all local metadata")
	yes := fs.Bool("yes", false, "skip replace confirmation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(fs.Args()) != 1 {
		return errors.New("usage: ddk import [--replace --yes] FILE")
	}
	data, err := os.ReadFile(fs.Args()[0])
	if err != nil {
		return err
	}
	var exported exportFile
	if err := json.Unmarshal(data, &exported); err != nil {
		return fmt.Errorf("decode import file: %w", err)
	}
	if len(exported.Sessions) == 0 {
		return errors.New("import file contains no sessions")
	}
	seen := map[string]bool{}
	for i := range exported.Sessions {
		session := &exported.Sessions[i]
		if strings.TrimSpace(session.SessionID) == "" || strings.TrimSpace(session.Title) == "" {
			return fmt.Errorf("session %d has an empty id or title", i+1)
		}
		key := session.Provider + ":" + session.SessionID
		if seen[key] {
			return fmt.Errorf("duplicate session id %s", session.SessionID)
		}
		seen[key] = true
		model.Normalize(session)
	}
	if *replace {
		if !*yes {
			if !isTerminal(r.in) {
				return errors.New("--replace requires --yes when stdin is not a terminal")
			}
			answer, askErr := ask(bufio.NewReader(r.in), r.out, "替换全部本地 ddk 元数据？y/N", "N")
			if askErr != nil {
				return askErr
			}
			if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
				fmt.Fprintln(r.out, "已取消")
				return nil
			}
		}
		if err := r.store.Replace(exported.Sessions); err != nil {
			return err
		}
		fmt.Fprintf(r.out, "已替换为 %d 个会话\n", len(exported.Sessions))
		return nil
	}
	for _, session := range exported.Sessions {
		if err := r.store.Upsert(session); err != nil {
			return err
		}
	}
	fmt.Fprintf(r.out, "已合并 %d 个会话\n", len(exported.Sessions))
	return nil
}

func (r *runtime) shellInit(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ddk shell-init <zsh|bash|fish>")
	}
	commands := "create list all open last fork favorite status projects sync archive unarchive edit forget export import doctor"
	switch args[0] {
	case "zsh":
		fmt.Fprintf(r.out, "alias ddl='ddk all'\nalias ddo='ddk open'\nalias ddkn='ddk create'\nalias ddkl='ddk last'\ntypeset -a _ddk_commands\n_ddk_commands=(%s)\ncompctl -k _ddk_commands ddk\n", commands)
	case "bash":
		fmt.Fprintf(r.out, "alias ddl='ddk all'\nalias ddo='ddk open'\nalias ddkn='ddk create'\nalias ddkl='ddk last'\n_ddk_complete(){ COMPREPLY=( $(compgen -W '%s' -- \"${COMP_WORDS[COMP_CWORD]}\") ); }\ncomplete -F _ddk_complete ddk\n", commands)
	case "fish":
		fmt.Fprintln(r.out, "alias ddl 'ddk all'\nalias ddo 'ddk open'\nalias ddkn 'ddk create'\nalias ddkl 'ddk last'")
		for _, command := range strings.Fields(commands) {
			fmt.Fprintf(r.out, "complete -c ddk -f -a %s\n", command)
		}
	default:
		return fmt.Errorf("unsupported shell %q", args[0])
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".ddk-export-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, abs)
}
