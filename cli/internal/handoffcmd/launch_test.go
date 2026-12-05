//go:build unix

package handoffcmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// useLaunchHome points the user-level LETS_LAUNCH_MODE lookup at an empty temp
// home, so the developer's own ~/.lets/.env never leaks into a test.
func useLaunchHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	old := launchHome
	launchHome = func() string { return home }
	t.Cleanup(func() { launchHome = old })
	return home
}

func writeLaunchEnv(t *testing.T, dir, mode string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".lets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".lets", ".env"), []byte("LETS_LAUNCH_MODE="+mode+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveLaunch(t *testing.T) {
	for _, c := range []struct {
		name, project, user, flag string
		mode, source, command     string
		warn                      string // a substring of the warning; "" = none
	}{
		{name: "flag beats project", project: "all-in", flag: "auto", mode: "auto", source: "flag", command: "codex --sandbox workspace-write"},
		{name: "project", project: "all-in", mode: "all-in", source: "project", command: "codex --dangerously-bypass-approvals-and-sandbox"},
		{name: "user only", user: "auto", mode: "auto", source: "user", command: "codex --sandbox workspace-write"},
		{name: "nothing", mode: "default", source: "unset", command: "codex --sandbox read-only"},
		{name: "invalid key", project: "yolo", mode: "default", source: "project", command: "codex --sandbox read-only", warn: `"yolo"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := useLaunchHome(t)
			root := t.TempDir()
			if c.project != "" {
				writeLaunchEnv(t, root, c.project)
			}
			if c.user != "" {
				writeLaunchEnv(t, home, c.user)
			}
			li, warn, err := resolveLaunch(root, c.flag, "codex")
			if err != nil {
				t.Fatal(err)
			}
			if li.Mode != c.mode || li.Source != c.source || li.Command != c.command {
				t.Errorf("launch = %+v, want %s/%s/%q", li, c.mode, c.source, c.command)
			}
			if (c.warn == "") != (warn == "") || !strings.Contains(warn, c.warn) {
				t.Errorf("warn = %q, want one containing %q", warn, c.warn)
			}
			if li.Mode == "all-in" && c.project != "all-in" && c.flag != "all-in" {
				t.Errorf("all-in without naming it: %+v", li)
			}
		})
	}
}

func TestResolveLaunch_InvalidFlag(t *testing.T) {
	useLaunchHome(t)
	li, _, err := resolveLaunch(t.TempDir(), "yolo", "codex exec")
	var he *Error
	if li != nil || !errors.As(err, &he) || he.Kind != "usage" || he.ExitCode() != ExitUsage {
		t.Errorf("launch=%+v err=%v", li, err)
	}
}

// A linked worktree without its own .lets reads the main checkout's .lets/.env -
// the root lets worktree info reads.
func TestResolveLaunch_WorktreeReadsMain(t *testing.T) {
	useLaunchHome(t)
	base := t.TempDir()
	main := filepath.Join(base, "main")
	wt := filepath.Join(base, "wt")
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@example.com", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(main, 0o700); err != nil {
		t.Fatal(err)
	}
	git(main, "init", "-q")
	git(main, "commit", "-q", "--allow-empty", "-m", "init")
	git(main, "worktree", "add", "-q", wt)
	writeLaunchEnv(t, main, "auto")
	li, warn, err := resolveLaunch(wt, "", "codex")
	if err != nil || warn != "" || li.Mode != "auto" || li.Source != "project" {
		t.Errorf("launch=%+v warn=%q err=%v", li, warn, err)
	}
}
