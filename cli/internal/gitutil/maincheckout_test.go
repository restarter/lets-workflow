//go:build unix

package gitutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMainCheckoutOf(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	parent := filepath.Join(base, "parent")
	nested := filepath.Join(parent, "code", "nested")
	for _, d := range []string{parent, nested} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		git(d, "init", "-q", "-b", "main")
		git(d, "-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "--allow-empty", "-m", "i")
	}
	wt := filepath.Join(nested, ".worktrees", "lead")
	git(nested, "worktree", "add", "-q", "-b", "feature/x", wt)
	sub := filepath.Join(wt, "cli", "internal")
	plain := filepath.Join(base, "plain")
	submod := filepath.Join(base, "submod")
	for _, d := range []string{sub, plain, submod} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// a submodule-shaped .git file: a gitdir with no commondir
	if err := os.WriteFile(filepath.Join(submod, ".git"), []byte("gitdir: ../nowhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(nested, link); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, path, want string
		ok               bool
	}{
		{"main checkout", parent, parent, true},
		{"a subdirectory of the parent", filepath.Join(parent, "code"), parent, true},
		{"a nested repo resolves to itself", nested, nested, true},
		{"a linked worktree of the nested repo", wt, nested, true},
		{"a subdirectory of that worktree", sub, nested, true},
		{"a symlink to the nested repo", link, nested, true},
		{"outside any repo", plain, "", false},
		{"a submodule-shaped .git file", submod, "", false},
		{"a missing path", filepath.Join(base, "missing"), "", false},
	} {
		got, ok := MainCheckoutOf(c.path)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: MainCheckoutOf(%s) = %q %v, want %q %v", c.name, c.path, got, ok, c.want, c.ok)
		}
	}
}
