//go:build unix

package worktreecmd_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/worktreecmd"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

func TestCreate_HappyDefault(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "foo", Mode: worktreecmd.BranchAuto,
	})
	if err != nil || !res.OK {
		t.Fatalf("Create: err=%v ok=%v", err, res.OK)
	}
	if res.Worktree.Branch != "worktree-foo" {
		t.Errorf("branch %s", res.Worktree.Branch)
	}
	if res.Worktree.BranchMode != "created" {
		t.Errorf("mode %s", res.Worktree.BranchMode)
	}

	// Symlink assertions: Lstat + Readlink-relative + round-trip-write.
	wtLets := filepath.Join(res.Worktree.Path, ".lets")
	fi, err := os.Lstat(wtLets)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(".lets is not a symlink: %v", err)
	}
	target, _ := os.Readlink(wtLets)
	if filepath.IsAbs(target) {
		t.Errorf("symlink target absolute %q, want relative", target)
	}
	if err := os.WriteFile(filepath.Join(wtLets, "probe.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(repo, ".lets", "probe.txt"))
	if string(b) != "hi" {
		t.Errorf("round-trip via symlink failed: got %q", b)
	}
}

func TestCreate_AttachExistingBranch(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	runIn(t, repo, "git", "branch", "myfeature")
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "myfeature", Mode: worktreecmd.BranchAuto,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Worktree.Branch != "myfeature" || res.Worktree.BranchMode != "attached" {
		t.Errorf("got %s (%s)", res.Worktree.Branch, res.Worktree.BranchMode)
	}
	// Attached branch's HEAD matches main repo's branch HEAD.
	hwt, _ := exec.Command("git", "-C", res.Worktree.Path, "rev-parse", "HEAD").Output()
	hm, _ := exec.Command("git", "-C", repo, "rev-parse", "refs/heads/myfeature").Output()
	if string(hwt) != string(hm) {
		t.Errorf("HEADs differ: worktree=%s main=%s", hwt, hm)
	}
}

// lets-x5ucf: attach a branch whose ref contains '/' while the worktree dir
// name stays slash-free. End-to-end: dir == .worktrees/<name>, branch == ref.
func TestCreate_ExplicitBranch_AttachSlashRef(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	runIn(t, repo, "git", "branch", "feature/pwa-46696")
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "pwa-46696", Branch: "feature/pwa-46696", Mode: worktreecmd.BranchAuto,
	})
	if err != nil || !res.OK {
		t.Fatalf("Create: err=%v ok=%v", err, res.OK)
	}
	if res.Worktree.Name != "pwa-46696" {
		t.Errorf("dir name=%q, want pwa-46696", res.Worktree.Name)
	}
	if res.Worktree.Branch != "feature/pwa-46696" || res.Worktree.BranchMode != "attached" {
		t.Errorf("got branch=%q mode=%q, want feature/pwa-46696 attached", res.Worktree.Branch, res.Worktree.BranchMode)
	}
	// Dir lives at the sanitized name, not the slash ref.
	if _, err := os.Stat(filepath.Join(repo, ".worktrees", "pwa-46696")); err != nil {
		t.Errorf(".worktrees/pwa-46696 missing: %v", err)
	}
	// Worktree HEAD tracks the attached branch.
	hwt, _ := exec.Command("git", "-C", res.Worktree.Path, "rev-parse", "HEAD").Output()
	hm, _ := exec.Command("git", "-C", repo, "rev-parse", "refs/heads/feature/pwa-46696").Output()
	if string(hwt) != string(hm) {
		t.Errorf("HEADs differ: worktree=%s main=%s", hwt, hm)
	}
}

// lets-x5ucf: create a NEW slash-bearing branch off base, verbatim (no
// worktree- prefix), with a slash-free dir name.
func TestCreate_ExplicitBranch_CreatesVerbatim(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "pwa-46696", Branch: "feature/pwa-46696", Mode: worktreecmd.BranchNewBranch,
	})
	if err != nil || !res.OK {
		t.Fatalf("Create: err=%v ok=%v", err, res.OK)
	}
	if res.Worktree.Branch != "feature/pwa-46696" || res.Worktree.BranchMode != "created" {
		t.Errorf("got branch=%q mode=%q, want feature/pwa-46696 created", res.Worktree.Branch, res.Worktree.BranchMode)
	}
	out, _ := exec.Command("git", "-C", repo, "branch", "--list", "feature/pwa-46696").Output()
	if !strings.Contains(string(out), "feature/pwa-46696") {
		t.Errorf("branch feature/pwa-46696 not created: %q", out)
	}
}

// lets-x5ucf: LETS-managed symlinks must be ignored INSIDE the worktree via the
// shared info/exclude, so they don't surface as untracked noise (the branch's
// committed .gitignore the worktree checks out can lack the entry / carry only a
// dir-only `/.lets/`). Also asserts idempotency: a second create must not append
// a duplicate `.lets` line to the shared file.
func TestCreate_WorktreeExcludesSymlinks(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".beads", ".env"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	installAdapter(t, repo, "beads", "links: `.beads/.env` (0600).")
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "foo", Mode: worktreecmd.BranchAuto,
	})
	if err != nil || !res.OK {
		t.Fatalf("Create: err=%v ok=%v", err, res.OK)
	}
	exclPath := filepath.Join(repo, ".git", "info", "exclude")
	excl, err := os.ReadFile(exclPath)
	if err != nil {
		t.Fatalf("read info/exclude: %v", err)
	}
	for _, want := range []string{".lets", ".beads/.env"} {
		if !strings.Contains(string(excl), want) {
			t.Errorf("info/exclude missing %q; got:\n%s", want, excl)
		}
	}
	// The worktree no longer reports .lets as untracked.
	out, _ := exec.Command("git", "-C", res.Worktree.Path, "status", "--porcelain").Output()
	if strings.Contains(string(out), ".lets") {
		t.Errorf("worktree still shows .lets as untracked:\n%s", out)
	}

	// Idempotency: a second worktree must not duplicate the `.lets` exclude line.
	if _, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "foo2", Mode: worktreecmd.BranchAuto,
	}); err != nil {
		t.Fatalf("second Create: %v", err)
	}
	excl2, _ := os.ReadFile(exclPath)
	n := 0
	for _, line := range strings.Split(string(excl2), "\n") {
		if strings.TrimSpace(line) == ".lets" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("expected exactly one `.lets` line in info/exclude, got %d:\n%s", n, excl2)
	}
}

func TestCreate_NoBeadsDir(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "foo", Mode: worktreecmd.BranchAuto,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Worktree.BeadsSymlinked {
		t.Error("expected beads_symlinked=false")
	}
}

func TestCreate_NoSymlinkFlags(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".beads", ".env"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	installAdapter(t, repo, "beads", "links: `.beads/.env` (0600).")
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "foo", Mode: worktreecmd.BranchAuto,
		NoSymlinkLets: true, NoStoreLinks: true,
	})
	if err != nil || !res.OK {
		t.Fatal(err)
	}
	if res.Worktree.LetsSymlinked || res.Worktree.BeadsSymlinked {
		t.Errorf("expected both symlinks skipped, got lets=%v beads=%v",
			res.Worktree.LetsSymlinked, res.Worktree.BeadsSymlinked)
	}
}

func TestCreate_LETSMergeBranchOther(t *testing.T) {
	repo := initRepo(t)
	runIn(t, repo, "git", "branch", "develop")
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".lets", ".env"), []byte("LETS_MERGE_BRANCH=develop\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "feat", Mode: worktreecmd.BranchAuto,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Worktree.BaseRef != "develop" {
		t.Errorf("base_ref=%s, want develop", res.Worktree.BaseRef)
	}
}

// Review S-2: a branch already checked out in ANOTHER worktree must surface
// as ExitBranchConflict / kind=branch_in_use_other_worktree, not the generic
// ExitGitFailed. Pre-fix, the catch-all classifier routed this to
// ExitGitFailed and broke the typed-exit-code contract for scripts.
//
// We pre-create a worktree via raw `git worktree add` (simulating "user has
// the branch in use from another tool or manual setup"), then attempt our
// own Create against the same branch.
func TestCreate_BranchInUseOtherWorktree(t *testing.T) {
	repo := initRepo(t)
	runIn(t, repo, "git", "branch", "feat")
	// Pre-existing worktree on `feat` outside our managed `.worktrees/`.
	externalWt := filepath.Join(repo, "external-wt")
	runIn(t, repo, "git", "worktree", "add", externalWt, "feat")
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "feat", Mode: worktreecmd.BranchAttach,
	})
	var e *worktreecmd.Error
	if !errors.As(err, &e) {
		t.Fatalf("expected *worktreecmd.Error, got %T: %v", err, err)
	}
	if e.Code != worktreecmd.ExitBranchConflict {
		t.Errorf("Code=%d, want ExitBranchConflict (%d); err=%v", e.Code, worktreecmd.ExitBranchConflict, err)
	}
	if e.Kind != "branch_in_use_other_worktree" {
		t.Errorf("Kind=%q, want branch_in_use_other_worktree", e.Kind)
	}
	if !strings.Contains(e.Message, externalWt) {
		t.Errorf("message %q does not name the other worktree %s", e.Message, externalWt)
	}
	if _, err := os.Stat(filepath.Join(repo, ".worktrees", "feat")); err == nil {
		t.Error("a refused attach created the worktree directory")
	}
}

func TestCreate_NoOp_Idempotency(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _ = worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	_, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitWorktreeExists {
		t.Errorf("got %v, want ExitWorktreeExists", err)
	}
}

// QA F2: pre-existing real .lets/ dir gets replaced by symlink.
func TestCreate_PreExistingDotLets_GetsReplaced(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Direct exercise of CreateRelativeSymlink after RemoveAll — full path
	// (Create + git race) requires intercepting between git worktree add
	// and symlink, which the public API doesn't expose.
	wt := filepath.Join(repo, ".worktrees", "test")
	if err := os.MkdirAll(filepath.Join(wt, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	wtLets := filepath.Join(wt, ".lets")
	if err := os.RemoveAll(wtLets); err != nil {
		t.Fatal(err)
	}
	if err := worktreecmd.CreateRelativeSymlink(wtLets, filepath.Join(repo, ".lets"), repo); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Lstat(wtLets)
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("expected symlink after RemoveAll+CreateRelativeSymlink")
	}
}

// QA F1: re-create after rollback must succeed.
func TestCreate_Rollback_InvariantsAndReCreate(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	wtPath := filepath.Join(repo, ".worktrees", "test-rollback")
	runIn(t, repo, "git", "worktree", "add", "-b", "worktree-test-rollback", wtPath, "main")

	plan := worktreecmd.BranchPlan{Mode: "created", Branch: "worktree-test-rollback"}
	res := &worktreecmd.CreateResult{Envelope: worktreecmd.Envelope{SchemaVersion: 1, Subcommand: "create"}}
	_, _ = worktreecmd.PerformRollbackForTesting(context.Background(), res, repo, wtPath, plan, "", "induced", errors.New("test"))

	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Errorf("wtPath still exists after rollback")
	}
	out, _ := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
	if strings.Contains(string(out), "test-rollback") {
		t.Errorf("git worktree list still has stale entry:\n%s", out)
	}
	out, _ = exec.Command("git", "-C", repo, "branch", "--list", "worktree-test-rollback").Output()
	if strings.Contains(string(out), "worktree-test-rollback") {
		t.Errorf("branch survived rollback: %s", out)
	}
	if res.Rollback == nil || !res.Rollback.Attempted || !res.Rollback.Succeeded {
		t.Errorf("Rollback info: %+v", res.Rollback)
	}

	// Re-create after rollback succeeds.
	res2, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "test-rollback", Mode: worktreecmd.BranchAuto,
	})
	if err != nil || !res2.OK {
		t.Errorf("re-create after rollback failed: err=%v ok=%v", err, res2.OK)
	}
}

// Review item 61: --switch-main-if-needed restores prev branch on rollback.
func TestCreate_SwitchMainIfNeeded_RollbackRestoresPrev(t *testing.T) {
	repo := initRepo(t)
	runIn(t, repo, "git", "branch", "develop")
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	wtPath := filepath.Join(repo, ".worktrees", "test-restore")
	runIn(t, repo, "git", "worktree", "add", "-b", "worktree-test-restore", wtPath, "main")
	// Switch main to develop (simulates the --switch-main-if-needed effect).
	runIn(t, repo, "git", "switch", "develop")

	plan := worktreecmd.BranchPlan{Mode: "created", Branch: "worktree-test-restore"}
	res := &worktreecmd.CreateResult{Envelope: worktreecmd.Envelope{SchemaVersion: 1, Subcommand: "create"}}
	_, _ = worktreecmd.PerformRollbackForTesting(context.Background(), res, repo, wtPath, plan, "main", "induced", errors.New("test"))

	out, _ := exec.Command("git", "-C", repo, "branch", "--show-current").Output()
	if strings.TrimSpace(string(out)) != "main" {
		t.Errorf("main not restored to main, currently on: %s", out)
	}
}

// S-11: TestRollback_RefusesPathEscape previously asserted only
// `res.Rollback.Succeeded == false` and passed for the wrong reason
// (/tmp/evil didn't exist so the destructive ops would have failed
// harmlessly anyway). Hardened version creates a real attacker-controlled
// directory outside the repo with a sentinel file, calls rollback, and
// verifies:
//
//  1. The descendant guard refused (Rollback.Succeeded == false).
//  2. The error kind matches the documented contract.
//  3. The sentinel file is untouched (no destructive op ran).
func TestRollback_RefusesPathEscape(t *testing.T) {
	repo := initRepo(t)
	// A real directory OUTSIDE the repo - rollback must NOT touch it.
	evil := filepath.Join(t.TempDir(), "evil-outside-repo")
	if err := os.MkdirAll(evil, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(evil, "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("must survive"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := worktreecmd.BranchPlan{Mode: "created", Branch: "worktree-escape"}
	res := &worktreecmd.CreateResult{Envelope: worktreecmd.Envelope{SchemaVersion: 1}}
	_, _ = worktreecmd.PerformRollbackForTesting(context.Background(), res, repo, evil, plan, "", "test", errors.New("x"))

	if res.Rollback == nil || res.Rollback.Succeeded {
		t.Errorf("rollback should have refused: %+v", res.Rollback)
	}
	if res.Error == nil || res.Error.Kind != "rollback_refused_path_escape" {
		t.Errorf("expected rollback_refused_path_escape kind, got %+v", res.Error)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Errorf("sentinel deleted - rollback should have refused BEFORE destructive ops: %v", err)
	}
}

// S-13: assertion test for the symlink_source_missing typed error
// (ExitSymlinkSourceMissing=19). Was defined but had no test coverage.
func TestCreateRelativeSymlink_SourceMissing(t *testing.T) {
	repo := initRepo(t)
	linkPath := filepath.Join(repo, "link-from")
	missingTarget := filepath.Join(repo, "does-not-exist")
	err := worktreecmd.CreateRelativeSymlink(linkPath, missingTarget, repo)
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitSymlinkSourceMissing {
		t.Errorf("got %v, want ExitSymlinkSourceMissing", err)
	}
	if e.Kind != "symlink_source_missing" {
		t.Errorf("Kind=%q, want symlink_source_missing", e.Kind)
	}
}

// S-13: assertion test for symlink_target_escapes_repo. Defense-in-depth
// guard previously had no direct test.
func TestCreateRelativeSymlink_TargetEscapesRepo(t *testing.T) {
	repo := initRepo(t)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside-target")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(repo, "link-from")
	err := worktreecmd.CreateRelativeSymlink(linkPath, outside, repo)
	var e *worktreecmd.Error
	if !errors.As(err, &e) {
		t.Fatalf("expected *worktreecmd.Error, got %T: %v", err, err)
	}
	if e.Kind != "symlink_target_escapes_repo" {
		t.Errorf("Kind=%q, want symlink_target_escapes_repo (Code=%d)", e.Kind, e.Code)
	}
}

// installAdapter writes <repo>/.claude/rules/tracker-<name>.md with a ## Worktree
// section, the way `lets init` installs the active adapter.
func installAdapter(t *testing.T, repo, name, worktree string) {
	t.Helper()
	dir := filepath.Join(repo, ".claude", "rules")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# Tracker adapter: " + name + "\n\n## Worktree\n\n" + worktree + "\n"
	if err := os.WriteFile(filepath.Join(dir, "tracker-"+name+".md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCreate_DeclaredStoreLinks(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".beads", ".env"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	installAdapter(t, repo, "beads", "links: `.beads/.env` (0600).")
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil || !res.OK {
		t.Fatalf("Create: %v", err)
	}
	w := res.Worktree
	if len(w.StoreLinks) != 1 || w.StoreLinks[0].Path != ".beads/.env" || !w.StoreLinks[0].Linked || !w.StoreLinked || !w.BeadsSymlinked {
		t.Errorf("store links = %+v linked=%v beads=%v", w.StoreLinks, w.StoreLinked, w.BeadsSymlinked)
	}
	if fi, err := os.Lstat(filepath.Join(w.Path, ".beads", ".env")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf(".beads/.env is not a symlink in the worktree: %v", err)
	}
}

func TestCreate_NoneAdapterLinksNothing(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".lets", ".env"), []byte("LETS_TRACKER=none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".beads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".beads", ".env"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	installAdapter(t, repo, "none", "links: nothing.")
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil || !res.OK {
		t.Fatalf("Create: %v", err)
	}
	if len(res.Worktree.StoreLinks) != 0 || res.Worktree.StoreLinked {
		t.Errorf("none adapter linked %+v", res.Worktree.StoreLinks)
	}
	if _, err := os.Lstat(filepath.Join(res.Worktree.Path, ".beads", ".env")); !os.IsNotExist(err) {
		t.Error("the none adapter must not link .beads/.env even when it exists")
	}
}

func TestCreate_DeclaresLetsAdditionalDir(t *testing.T) {
	isolateGitIgnore(t)
	repo := initRepo(t)
	mustMkdir(t, filepath.Join(repo, ".lets"))
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "foo", Mode: worktreecmd.BranchAuto,
	})
	if err != nil || !res.OK {
		t.Fatalf("Create: err=%v ok=%v", err, res.OK)
	}
	if got := settingsDirs(t, res.Worktree.Path); len(got) != 1 || got[0] != filepath.Join(repo, ".lets") {
		t.Errorf("additionalDirectories = %v", got)
	}
	if !stepsContain(res.Steps, "permissions.additionalDirectories") {
		t.Errorf("no additionalDirectories step: %+v", res.Steps)
	}
	if !settingsIgnored(res.Worktree.Path) {
		t.Errorf("git does not ignore settings.local.json in the new worktree")
	}
}

// withOrigin gives repo a bare origin with main pushed (upstream set) and a .lets dir.
func withOrigin(t *testing.T, repo string) string {
	t.Helper()
	origin := filepath.Join(realTempDir(t), "origin.git")
	runIn(t, repo, "git", "init", "-q", "--bare", "-b", "main", origin)
	runIn(t, repo, "git", "remote", "add", "origin", origin)
	runIn(t, repo, "git", "push", "-q", "-u", "origin", "main")
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	return origin
}

// advanceOrigin pushes one commit to origin's main from a second clone; returns it.
func advanceOrigin(t *testing.T, origin string) string {
	t.Helper()
	other := filepath.Join(realTempDir(t), "other")
	runIn(t, filepath.Dir(other), "git", "clone", "-q", origin, other)
	runIn(t, other, "git", "-c", "user.email=t@e", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "upstream")
	runIn(t, other, "git", "push", "-q", "origin", "main")
	return strings.TrimSpace(gitOutput(t, other, "rev-parse", "HEAD"))
}

func createFeat(t *testing.T, repo string, base string) (*worktreecmd.CreateResult, error) {
	t.Helper()
	return worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "feat", Mode: worktreecmd.BranchAuto, Base: base})
}

func hasStep(res *worktreecmd.CreateResult, status, sub string) bool {
	for _, s := range res.Steps {
		if s.Status == status && strings.Contains(s.Message, sub) {
			return true
		}
	}
	return false
}

func TestCreate_ImplicitBaseBehindRemote(t *testing.T) {
	repo := initRepo(t)
	origin := withOrigin(t, repo)
	tip := advanceOrigin(t, origin)
	res, err := createFeat(t, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	br := res.Worktree.BaseResolution
	if res.Worktree.BaseRef != "origin/main" || br == nil || br.Source != "remote" || br.Sha != tip || br.LocalBehind != 1 || !br.Fetched {
		t.Fatalf("base_ref=%s resolution=%+v, want origin/main at %s, behind 1", res.Worktree.BaseRef, br, tip)
	}
	if head := strings.TrimSpace(gitOutput(t, res.Worktree.Path, "rev-parse", "HEAD")); head != tip {
		t.Errorf("cut from %s, want the remote tip %s - never the stale local main", head, tip)
	}
	if up := exec.Command("git", "-C", repo, "config", "--get", "branch.worktree-feat.merge"); up.Run() == nil {
		t.Error("the implicit cut set an upstream; want --no-track")
	}
}

func TestCreate_ImplicitBaseLocalAheadWarns(t *testing.T) {
	repo := initRepo(t)
	withOrigin(t, repo)
	remoteTip := strings.TrimSpace(gitOutput(t, repo, "rev-parse", "origin/main"))
	runIn(t, repo, "git", "commit", "--allow-empty", "-m", "local only")
	res, err := createFeat(t, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if br := res.Worktree.BaseResolution; br.Sha != remoteTip || br.LocalAhead != 1 || !hasStep(res, worktreecmd.StepWarn, "not in the base") {
		t.Fatalf("resolution=%+v steps=%+v, want the remote sha, ahead 1 and a warn", br, res.Steps)
	}
}

func TestCreate_ImplicitBaseEqual(t *testing.T) {
	repo := initRepo(t)
	withOrigin(t, repo)
	res, err := createFeat(t, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if br := res.Worktree.BaseResolution; br.LocalAhead != 0 || br.LocalBehind != 0 || hasStep(res, worktreecmd.StepWarn, "not in the base") || hasStep(res, worktreecmd.StepWarn, "last fetched") || hasStep(res, worktreecmd.StepWarn, "no remote configured") {
		t.Fatalf("equal: resolution=%+v steps=%+v", br, res.Steps)
	}
}

func TestCreate_NoRemoteCutsLocalWithNotice(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := createFeat(t, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if br := res.Worktree.BaseResolution; res.Worktree.BaseRef != "main" || br.Source != "local" || !hasStep(res, worktreecmd.StepWarn, "no remote configured") {
		t.Fatalf("no remote: base_ref=%s resolution=%+v", res.Worktree.BaseRef, br)
	}
}

func TestCreate_RemoteWithoutMergeRefuses(t *testing.T) {
	repo := initRepo(t)
	empty := filepath.Join(realTempDir(t), "empty.git")
	runIn(t, repo, "git", "init", "-q", "--bare", empty)
	runIn(t, repo, "git", "remote", "add", "origin", empty)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := createFeat(t, repo, "")
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitNoRemoteBase || e.Kind != "no_remote_base" || !strings.Contains(e.Remediation, "--base main") {
		t.Fatalf("err=%v, want 31 no_remote_base naming --base main", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".worktrees")); err == nil {
		t.Error("a refused base wrote .worktrees/")
	}
	// initRepo writes no .gitignore and Step 6 is its first writer: a refusal before
	// Step 6 leaves none (KD8, c3-F1)
	if _, err := os.Stat(filepath.Join(repo, ".gitignore")); err == nil {
		t.Error("a refused base wrote .gitignore - the base must be resolved before Step 6")
	}
}

func TestCreate_RemoteAmbiguousRefuses(t *testing.T) {
	repo := initRepo(t)
	for _, name := range []string{"a", "b"} {
		bare := filepath.Join(realTempDir(t), name+".git")
		runIn(t, repo, "git", "init", "-q", "--bare", "-b", "main", bare)
		runIn(t, repo, "git", "remote", "add", name, bare)
		runIn(t, repo, "git", "push", "-q", name, "main")
	}
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := createFeat(t, repo, "")
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitNoRemoteBase || e.Kind != "remote_ambiguous" {
		t.Fatalf("err=%v, want 31 remote_ambiguous", err)
	}
}

func TestCreate_StaleFetchUsesRemoteRef(t *testing.T) {
	repo := initRepo(t)
	withOrigin(t, repo)
	runIn(t, repo, "git", "remote", "set-url", "origin", filepath.Join(realTempDir(t), "gone.git"))
	res, err := createFeat(t, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if br := res.Worktree.BaseResolution; !br.Stale || br.Fetched || !hasStep(res, worktreecmd.StepWarn, "last fetched") {
		t.Fatalf("stale: resolution=%+v steps=%+v", br, res.Steps)
	}
}

func TestCreate_ExplicitBaseWinsWithoutFetch(t *testing.T) {
	repo := initRepo(t)
	withOrigin(t, repo)
	runIn(t, repo, "git", "remote", "set-url", "origin", filepath.Join(realTempDir(t), "gone.git"))
	res, err := createFeat(t, repo, "main")
	if err != nil {
		t.Fatal(err)
	}
	if br := res.Worktree.BaseResolution; res.Worktree.BaseRef != "main" || br.Source != "explicit" || br.Fetched || hasStep(res, worktreecmd.StepWarn, "fetch") {
		t.Fatalf("explicit: base_ref=%s resolution=%+v steps=%+v", res.Worktree.BaseRef, br, res.Steps)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "FETCH_HEAD")); err == nil {
		t.Error("an explicit --base fetched")
	}
}

func TestCreate_AttachHasNoBaseResolution(t *testing.T) {
	repo := initRepo(t)
	withOrigin(t, repo)
	runIn(t, repo, "git", "branch", "feat")
	res, err := createFeat(t, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Worktree.BranchMode != "attached" || res.Worktree.BaseResolution != nil {
		t.Fatalf("attach: mode=%s resolution=%+v", res.Worktree.BranchMode, res.Worktree.BaseResolution)
	}
}

// TestCreate_FailingPostCheckoutHookRollsBack: git creates the checkout, then the
// repo's post-checkout hook fails and git exits non-zero (lets-41cpf) - create
// rolls back what its own add made instead of leaving an unlinked checkout.
func TestCreate_FailingPostCheckoutHookRollsBack(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := filepath.Join(realTempDir(t), "hooks")
	mustWrite(t, filepath.Join(hooks, "post-checkout"), "#!/bin/sh\nexit 1\n", 0o755)
	runIn(t, repo, "git", "config", "core.hooksPath", hooks)

	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Code != worktreecmd.ExitGitFailed || e.Kind != "git_worktree_add_failed" {
		t.Fatalf("want code 16 git_worktree_add_failed, got err=%v", err)
	}
	if res.OK || res.Error == nil || res.Error.Kind != "git_worktree_add_failed" || !strings.Contains(res.Error.Remediation, "post-checkout hook") {
		t.Errorf("envelope error: %+v", res.Error)
	}
	if res.Rollback == nil || !res.Rollback.Attempted || !res.Rollback.Succeeded {
		t.Errorf("Rollback info: %+v", res.Rollback)
	}
	wtPath := filepath.Join(repo, ".worktrees", "foo")
	if _, err := os.Lstat(wtPath); !os.IsNotExist(err) {
		t.Errorf("the checkout survived: %v", err)
	}
	if out, _ := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output(); strings.Contains(string(out), wtPath) {
		t.Errorf("git worktree list still has it:\n%s", out)
	}
	if out, _ := exec.Command("git", "-C", repo, "branch", "--list", "worktree-foo").Output(); strings.TrimSpace(string(out)) != "" {
		t.Errorf("branch survived: %s", out)
	}

	runIn(t, repo, "git", "config", "--unset", "core.hooksPath")
	res2, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil || !res2.OK {
		t.Errorf("re-create after the hook fix: err=%v res=%+v", err, res2)
	}
}

// A directory that existed before the add is never rolled back.
func TestCreate_PreExistingPathRefusedUntouched(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	wtPath := filepath.Join(repo, ".worktrees", "foo")
	mustWrite(t, filepath.Join(wtPath, "mine.txt"), "keep", 0o644)
	_, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != "worktree_path_exists" {
		t.Fatalf("want worktree_path_exists, got %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(wtPath, "mine.txt")); err != nil || string(data) != "keep" {
		t.Errorf("pre-existing directory touched: %q %v", data, err)
	}
}

// The ownership guard: another creator wins the path between the absence check and
// the add. Create never rolls back the winner's checkout.
func TestCreate_AddRaceLeavesTheWinner(t *testing.T) {
	for _, tc := range []struct {
		name, out, kind string
	}{
		{"collision reported", "", "worktree_path_exists"},
		{"generic failure, other branch", "hook failed", "git_worktree_add_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initRepo(t)
			if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
				t.Fatal(err)
			}
			wtPath := filepath.Join(repo, ".worktrees", "foo")
			out := tc.out
			if out == "" {
				out = "fatal: '" + wtPath + "' already exists"
			}
			restore := worktreecmd.SetGitWorktreeAddForTesting(func(ctx context.Context, _ []string) ([]byte, error) {
				if o, err := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "add", "-q", "-b", "winner", wtPath).CombinedOutput(); err != nil {
					t.Fatalf("winner add: %v\n%s", err, o)
				}
				return []byte(out), errors.New("exit status 128")
			})
			defer restore()

			res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
			var e *worktreecmd.Error
			if !errors.As(err, &e) || e.Kind != tc.kind {
				t.Fatalf("want %s, got %v", tc.kind, err)
			}
			if res.Rollback != nil {
				t.Errorf("no rollback of another creator's checkout: %+v", res.Rollback)
			}
			if _, err := os.Stat(filepath.Join(wtPath, ".git")); err != nil {
				t.Errorf("the winner's checkout is gone: %v", err)
			}
			if o, _ := exec.Command("git", "-C", repo, "branch", "--list", "winner").Output(); !strings.Contains(string(o), "winner") {
				t.Error("the winner's branch is gone")
			}
			if o, _ := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output(); !strings.Contains(string(o), wtPath) {
				t.Errorf("the winner's worktree entry is gone:\n%s", o)
			}
		})
	}
}

// --switch-main-if-needed + attach + a failing post-checkout hook in the new
// worktree: rollback removes the checkout first, then puts main back on the
// branch it held (lets-5whww review fix 6).
func TestCreate_SwitchMainAttachHookFailureRestoresMain(t *testing.T) {
	repo := initRepo(t)
	mustWrite(t, filepath.Join(repo, ".gitignore"), ".lets/\n.worktrees/\n", 0o644)
	runIn(t, repo, "git", "add", ".gitignore")
	runIn(t, repo, "git", "commit", "-m", "ignore .lets/.worktrees")
	runIn(t, repo, "git", "branch", "develop")
	mustWrite(t, filepath.Join(repo, ".lets", ".env"), "LETS_MERGE_BRANCH=develop\n", 0o600)
	// Fail only inside a linked worktree: main's own switches must pass the hook.
	hooks := filepath.Join(realTempDir(t), "hooks")
	mustWrite(t, filepath.Join(hooks, "post-checkout"), "#!/bin/sh\ncase \"$(git rev-parse --git-dir)\" in *worktrees*) exit 1;; esac\nexit 0\n", 0o755)
	runIn(t, repo, "git", "config", "core.hooksPath", hooks)

	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{
		Name: "main", Mode: worktreecmd.BranchAttach, SwitchMainIfNeeded: true,
	})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != "git_worktree_add_failed" {
		t.Fatalf("want git_worktree_add_failed, got %v", err)
	}
	if res.Rollback == nil || !res.Rollback.Attempted || !res.Rollback.Succeeded {
		t.Errorf("Rollback: %+v steps=%+v", res.Rollback, res.Steps)
	}
	out, _ := exec.Command("git", "-C", repo, "branch", "--show-current").Output()
	if got := strings.TrimSpace(string(out)); got != "main" {
		t.Errorf("main was not restored: on %q", got)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".worktrees", "main")); !os.IsNotExist(err) {
		t.Errorf("the checkout survived: %v", err)
	}
}

// git runs in the C locale, so collision messages stay English (fix 5).
func TestGitCEnv(t *testing.T) {
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	env := worktreecmd.GitCEnvForTesting()
	var lcAll []string
	for _, kv := range env {
		if strings.HasPrefix(kv, "LC_ALL=") {
			lcAll = append(lcAll, kv)
		}
	}
	if len(lcAll) != 1 || lcAll[0] != "LC_ALL=C" {
		t.Errorf("want exactly LC_ALL=C, got %q", lcAll)
	}
	if !slicesContainsPrefix(env, "PATH=") {
		t.Error("the rest of the environment must be kept")
	}
}

func slicesContainsPrefix(env []string, prefix string) bool {
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return true
		}
	}
	return false
}

// A failing hook that prints "already exists" is still the add's own failure:
// only git's fatal: lines classify a collision (lets-5whww Codex review fix 2).
func TestCreate_HookPrintingAlreadyExistsStillRollsBack(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := filepath.Join(realTempDir(t), "hooks")
	mustWrite(t, filepath.Join(hooks, "post-checkout"), "#!/bin/sh\necho 'cache already exists'\nexit 1\n", 0o755)
	runIn(t, repo, "git", "config", "core.hooksPath", hooks)

	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != "git_worktree_add_failed" {
		t.Fatalf("want git_worktree_add_failed, got %v", err)
	}
	if res.Rollback == nil || !res.Rollback.Attempted || !res.Rollback.Succeeded {
		t.Errorf("Rollback: %+v", res.Rollback)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".worktrees", "foo")); !os.IsNotExist(err) {
		t.Errorf("the checkout survived: %v", err)
	}
}

// A hook whose own git call prints a fatal "already exists" line is still the
// add's own failure: only a fatal line naming this add's path or branch is a
// collision (lets-5whww Codex round 2, fix 3).
func TestCreate_HookGitFatalAlreadyExistsStillRollsBack(t *testing.T) {
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".lets"), 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := filepath.Join(realTempDir(t), "hooks")
	mustWrite(t, filepath.Join(hooks, "post-checkout"), "#!/bin/sh\ngit branch cache 2>&1\ngit branch cache 2>&1\nexit 1\n", 0o755)
	runIn(t, repo, "git", "config", "core.hooksPath", hooks)

	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	var e *worktreecmd.Error
	if !errors.As(err, &e) || e.Kind != "git_worktree_add_failed" {
		t.Fatalf("want git_worktree_add_failed, got %v", err)
	}
	if !strings.Contains(e.Message, "fatal: a branch named 'cache' already exists") {
		t.Fatalf("the hook's fatal line must be in the output for this test to mean anything: %q", e.Message)
	}
	if res.Rollback == nil || !res.Rollback.Attempted || !res.Rollback.Succeeded {
		t.Errorf("Rollback: %+v", res.Rollback)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".worktrees", "foo")); !os.IsNotExist(err) {
		t.Errorf("the checkout survived: %v", err)
	}
}

// lets-t5nom: Create records who created the worktree.
func TestCreate_RecordsGoCreator(t *testing.T) {
	repo := initRepo(t)
	mustMkdir(t, filepath.Join(repo, ".lets"))
	res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
	if err != nil || !res.OK {
		t.Fatalf("Create: %v", err)
	}
	if v, err := wtcreator.Of(res.Worktree.Path); err != nil || v != wtcreator.Go {
		t.Errorf("creator = %q, %v; want go", v, err)
	}
}

// createGitIsolate keeps the host's git excludes out of a create test: an empty
// global config with core.excludesFile on an empty file (unset, git would read
// ~/.config/git/ignore).
func createGitIsolate(t *testing.T) {
	t.Helper()
	dir := realTempDir(t)
	excludes := filepath.Join(dir, "ignore")
	mustWrite(t, excludes, "", 0o600)
	global := filepath.Join(dir, "gitconfig")
	mustWrite(t, global, "[core]\n\texcludesFile = "+excludes+"\n", 0o600)
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func hasCreateStep(res *worktreecmd.CreateResult, status, msg string) bool {
	for _, s := range res.Steps {
		if s.Status == status && s.Message == msg {
			return true
		}
	}
	return false
}

// Step 6 relays EnsureGitignore's result: what it added, that git already
// ignores everything (no `.lets` appended beside `.lets/` - K4), and a commit
// nudge when it changed a tracked .gitignore.
func TestCreate_GitignoreSteps(t *testing.T) {
	t.Run("fresh repo adds both entries", func(t *testing.T) {
		createGitIsolate(t)
		repo := initRepo(t)
		mustWrite(t, filepath.Join(repo, ".lets", ".keep"), "", 0o644)
		res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
		if err != nil || !res.OK {
			t.Fatalf("Create: err=%v ok=%v", err, res.OK)
		}
		if !hasCreateStep(res, worktreecmd.StepOK, ".gitignore: added .worktrees/, .lets") {
			t.Errorf("no added step; steps: %+v", res.Steps)
		}
	})

	t.Run("already ignored by git", func(t *testing.T) {
		createGitIsolate(t)
		repo := initRepo(t)
		body := ".lets/\n.worktrees/\n"
		mustWrite(t, filepath.Join(repo, ".gitignore"), body, 0o644)
		runIn(t, repo, "git", "add", ".gitignore")
		runIn(t, repo, "git", "commit", "-m", "ignore")
		mustWrite(t, filepath.Join(repo, ".lets", ".keep"), "", 0o644)
		res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
		if err != nil || !res.OK {
			t.Fatalf("Create: err=%v ok=%v", err, res.OK)
		}
		if !hasCreateStep(res, worktreecmd.StepSkip, ".gitignore: entries already ignored by git") {
			t.Errorf("no skip step; steps: %+v", res.Steps)
		}
		if got, _ := os.ReadFile(filepath.Join(repo, ".gitignore")); string(got) != body {
			t.Errorf(".gitignore changed: %q", got)
		}
	})

	t.Run("tracked gitignore gets the commit nudge", func(t *testing.T) {
		createGitIsolate(t)
		repo := initRepo(t)
		mustWrite(t, filepath.Join(repo, ".gitignore"), ".lets/\n", 0o644)
		runIn(t, repo, "git", "add", ".gitignore")
		runIn(t, repo, "git", "commit", "-m", "ignore")
		mustWrite(t, filepath.Join(repo, ".lets", ".keep"), "", 0o644)
		res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
		if err != nil || !res.OK {
			t.Fatalf("Create: err=%v ok=%v", err, res.OK)
		}
		if !hasCreateStep(res, worktreecmd.StepWarn, ".gitignore changed (added .worktrees/) - git tracks it: commit it") {
			t.Errorf("no commit-nudge warn; steps: %+v", res.Steps)
		}
	})

	// lets-ga2s4 F1: a directory holding a tracked file is not a tracked entry -
	// `.worktrees/` is still added and no "is tracked by git" warn appears.
	t.Run("a directory holding a tracked file is added, not warned", func(t *testing.T) {
		createGitIsolate(t)
		repo := initRepo(t)
		mustWrite(t, filepath.Join(repo, ".gitignore"), ".lets/\n", 0o644)
		mustWrite(t, filepath.Join(repo, ".worktrees", "README"), "x", 0o644)
		runIn(t, repo, "git", "add", ".gitignore", ".worktrees/README")
		runIn(t, repo, "git", "commit", "-m", "track .worktrees")
		mustWrite(t, filepath.Join(repo, ".lets", ".keep"), "", 0o644)
		res, err := worktreecmd.Create(context.Background(), repo, worktreecmd.CreateOptions{Name: "foo", Mode: worktreecmd.BranchAuto})
		if err != nil || !res.OK {
			t.Fatalf("Create: err=%v ok=%v steps=%+v", err, res.OK, res.Steps)
		}
		for _, s := range res.Steps {
			if strings.Contains(s.Message, "is tracked by git") {
				t.Errorf("tracked warn for a directory: %q", s.Message)
			}
		}
		if got, _ := os.ReadFile(filepath.Join(repo, ".gitignore")); !strings.Contains(string(got), ".worktrees/\n") {
			t.Errorf(".worktrees/ not added: %q", got)
		}
	})
}
