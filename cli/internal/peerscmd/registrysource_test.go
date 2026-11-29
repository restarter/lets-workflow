//go:build unix

package peerscmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
)

// fakeRegistry writes <dir>/sessions/<pid>.json entries and points the registry
// seams at them (every listed pid is alive).
func fakeRegistry(t *testing.T, entries map[int]map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	alive := map[int]bool{}
	for pid, e := range entries {
		b, _ := json.Marshal(e)
		if err := os.WriteFile(filepath.Join(dir, "sessions", itoa(pid)+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
		alive[pid] = true
	}
	oldHome, oldAlive := ccregistry.HomeDir, ccregistry.ProcAlive
	ccregistry.HomeDir = func() string { return dir }
	ccregistry.ProcAlive = func(pid int) bool { return alive[pid] }
	t.Cleanup(func() { ccregistry.HomeDir, ccregistry.ProcAlive = oldHome, oldAlive })
	return dir
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func gitRepo(t *testing.T) string {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(dir, "repo")
	_ = os.Mkdir(repo, 0o755)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "--allow-empty", "-m", "i"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return repo
}

// Every live entry is returned, each with its repo: the caller's root and a
// subdirectory map to the caller's repo, an unrelated directory to no repo.
func TestRegistry_MachineWide(t *testing.T) {
	repo := gitRepo(t)
	sub := filepath.Join(repo, "cli")
	_ = os.Mkdir(sub, 0o755)
	outside, _ := filepath.EvalSymlinks(t.TempDir())
	fakeRegistry(t, map[int]map[string]any{
		2001: {"sessionId": "11111111-1111-4111-8111-111111111111", "cwd": repo, "peerProtocol": 1, "name": "MAIN"},
		2002: {"sessionId": "22222222-2222-4222-8222-222222222222", "cwd": sub, "peerProtocol": 1, "name": "SUB"},
		2003: {"sessionId": "33333333-3333-4333-8333-333333333333", "cwd": outside, "peerProtocol": 1, "name": "ELSEWHERE"},
	})
	entries, repos, caller, _, degraded := registryPeers(repo)
	if len(degraded) != 0 || len(entries) != 3 {
		t.Fatalf("entries %d (%+v), degraded %+v", len(entries), entries, degraded)
	}
	if caller.main != repo {
		t.Errorf("caller repo: %+v", caller)
	}
	for pid, want := range map[int]string{2001: relSame, 2002: relSame, 2003: relNone} {
		if got := relationOf(caller, repos[pid]); got != want {
			t.Errorf("pid %d: relation %s, want %s (%+v)", pid, got, want, repos[pid])
		}
	}
	if repos[2003].main != "" {
		t.Errorf("a directory outside any repo has no main checkout: %+v", repos[2003])
	}
	if kept := sameRepo(entries, repos, caller); len(kept) != 2 {
		t.Errorf("sameRepo keeps the caller's two sessions: %+v", kept)
	}
}

// Each distinct cwd is resolved once per call.
func TestRegistry_ResolvesEachCwdOnce(t *testing.T) {
	repo := gitRepo(t)
	fakeRegistry(t, map[int]map[string]any{
		2001: {"sessionId": "11111111-1111-4111-8111-111111111111", "cwd": repo, "peerProtocol": 1, "name": "A"},
		2002: {"sessionId": "22222222-2222-4222-8222-222222222222", "cwd": repo, "peerProtocol": 1, "name": "B"},
	})
	calls := 0
	old := mainCheckoutOf
	mainCheckoutOf = func(p string) (string, bool) { calls++; return old(p) }
	t.Cleanup(func() { mainCheckoutOf = old })
	registryPeers(repo)
	if calls != 1 {
		t.Errorf("one distinct cwd, %d resolutions", calls)
	}
}

// c2-F1: the bare + worktrees layout (/x/.bare a bare repo, /x/.git a pointer file,
// worktrees /x/main and /x/feat). A caller in /x/main and a session in /x/feat are
// the same repo, as mainRootOf (git's common dir) says.
func TestRegistry_BareLayout(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	x := filepath.Join(base, "x")
	bare := filepath.Join(x, ".bare")
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(x, 0o755); err != nil {
		t.Fatal(err)
	}
	run("init", "-q", "--bare", "-b", "main", bare)
	tree := run("-C", bare, "mktree")
	commit := run("-C", bare, "-c", "user.name=t", "-c", "user.email=t@e", "commit-tree", tree, "-m", "i")
	run("-C", bare, "update-ref", "refs/heads/main", commit)
	if err := os.WriteFile(filepath.Join(x, ".git"), []byte("gitdir: ./.bare\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	main, feat := filepath.Join(x, "main"), filepath.Join(x, "feat")
	run("-C", bare, "worktree", "add", "-q", "-b", "main2", main)
	run("-C", bare, "worktree", "add", "-q", "-b", "feat", feat)
	fakeRegistry(t, map[int]map[string]any{
		2001: {"sessionId": "11111111-1111-4111-8111-111111111111", "cwd": main, "peerProtocol": 1, "name": "MAIN"},
		2002: {"sessionId": "22222222-2222-4222-8222-222222222222", "cwd": feat, "peerProtocol": 1, "name": "FEAT"},
	})
	mainRoot, e := mainRootOf(main)
	if e != nil {
		t.Fatalf("mainRootOf: %+v", e)
	}
	entries, repos, caller, _, _ := registryPeers(mainRoot)
	if caller.main != x {
		t.Errorf("caller repo: %+v, want %s", caller, x)
	}
	for _, pid := range []int{2001, 2002} {
		if got := relationOf(caller, repos[pid]); got != relSame {
			t.Errorf("pid %d: relation %s (%+v)", pid, got, repos[pid])
		}
	}
	if kept := sameRepo(entries, repos, caller); len(kept) != 2 {
		t.Errorf("both worktrees' sessions are this repo's: %+v", kept)
	}
}
