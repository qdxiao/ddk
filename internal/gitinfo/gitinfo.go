package gitinfo

import (
	"os/exec"
	"path/filepath"
	"strings"
)

type Info struct {
	Root    string
	Branch  string
	Project string
}

func Detect(cwd string) Info {
	info := Info{Project: filepath.Base(filepath.Clean(cwd))}
	if cwd == "" {
		return info
	}
	root, err := run(cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return info
	}
	info.Root = root
	info.Project = filepath.Base(root)
	branch, err := run(cwd, "branch", "--show-current")
	if err == nil && branch != "" {
		info.Branch = branch
	} else if head, headErr := run(cwd, "rev-parse", "--short", "HEAD"); headErr == nil {
		info.Branch = "detached@" + head
	}
	return info
}

func run(cwd string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", cwd}, args...)...)
	data, err := cmd.Output()
	return strings.TrimSpace(string(data)), err
}
