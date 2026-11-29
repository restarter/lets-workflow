//go:build unix

package gitutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	// the bare + worktrees layout: /x/.bare is a bare repo, /x/.git a pointer file,
	// /x/main a worktree of it (c2-F1)
	bare := filepath.Join(base, "x")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	git(bare, "init", "-q", "--bare", "-b", "main", ".bare")
	bareGit := filepath.Join(bare, ".bare")
	out, err := exec.Command("git", "-C", bareGit, "mktree").Output()
	if err != nil {
		t.Fatalf("mktree: %v", err)
	}
	commit, err := exec.Command("git", "-C", bareGit, "-c", "user.name=t", "-c", "user.email=t@e", "commit-tree", strings.TrimSpace(string(out)), "-m", "i").Output()
	if err != nil {
		t.Fatalf("commit-tree: %v", err)
	}
	git(bareGit, "update-ref", "refs/heads/main", strings.TrimSpace(string(commit)))
	if err := os.WriteFile(filepath.Join(bare, ".git"), []byte("gitdir: ./.bare\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bareWt := filepath.Join(bare, "main")
	git(bareGit, "worktree", "add", "-q", "-b", "main2", bareWt)
	bareSub := filepath.Join(bareWt, "src")
	// a submodule-shaped .git file whose gitdir lies under the superproject's
	// .git/modules: the session stays the superproject's (c2-F2)
	modDir := filepath.Join(parent, ".git", "modules", "sub")
	subRepo := filepath.Join(parent, "sub")
	for _, d := range []string{bareSub, filepath.Join(modDir, "objects"), subRepo} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(modDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subRepo, ".git"), []byte("gitdir: ../.git/modules/sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// a .git that is a symlink to a repo's real .git directory (c2-F3)
	symRepo := filepath.Join(base, "symgit")
	if err := os.MkdirAll(symRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(nested, ".git"), filepath.Join(symRepo, ".git")); err != nil {
		t.Fatal(err)
	}
	// a real submodule, checked out in the main checkout and in a linked worktree of
	// the superproject: its gitdir is <super>/.git/modules/sub and
	// <super>/.git/worktrees/<wt>/modules/sub - both stay the superproject's
	subSrc := filepath.Join(base, "subsrc")
	super := filepath.Join(base, "super")
	superWt := filepath.Join(base, "superwt")
	for _, d := range []string{subSrc, super} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		git(d, "init", "-q", "-b", "main")
		git(d, "-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "--allow-empty", "-m", "i")
	}
	git(super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", subSrc, "sub")
	git(super, "-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "-m", "sub")
	git(super, "worktree", "add", "-q", "-b", "wt", superWt)
	git(superWt, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "-q")
	// a submodule of the bare + pointer superproject, hand-made: its gitdir is
	// /x/.bare/modules/bm (HEAD + objects/), and /x/.bare holds HEAD
	bareMod := filepath.Join(bareGit, "modules", "bm")
	bareSubmod := filepath.Join(bare, "bm")
	for _, d := range []string{filepath.Join(bareMod, "objects"), bareSubmod} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bareMod, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bareSubmod, ".git"), []byte("gitdir: ../.bare/modules/bm\n"), 0o644); err != nil {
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
		{"the root of a bare repo with a .git pointer file", bare, bare, true},
		{"a worktree of that bare repo", bareWt, bare, true},
		{"a subdirectory of that worktree", bareSub, bare, true},
		{"a submodule stays the superproject's", subRepo, parent, true},
		{"a symlinked .git directory", symRepo, symRepo, true},
		{"a real submodule in the main checkout", filepath.Join(super, "sub"), super, true},
		{"a submodule checked out in a linked worktree", filepath.Join(superWt, "sub"), super, true},
		{"a submodule of a bare + pointer superproject", bareSubmod, bare, true},
	} {
		got, ok := MainCheckoutOf(c.path)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: MainCheckoutOf(%s) = %q %v, want %q %v", c.name, c.path, got, ok, c.want, c.ok)
		}
	}
}
