package gitutil_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/gitutil"
)

func TestProjectRoot_OutsideGit_ReturnsEmpty(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir() // NOT a git repo
	got := gitutil.ProjectRoot(tmp, time.Second)
	if got != "" {
		t.Errorf("ProjectRoot(non-git) = %q, want empty string (bash parity: no os.Getwd fallback)", got)
	}
}

func TestProjectRoot_InsideGit_ReturnsToplevel(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)

	// On macOS, t.TempDir() lives under /var/folders/... which is symlinked
	// from /private/var/folders/... - git resolves to the latter, so use Eval
	// to compare apples to apples.
	wantResolved, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}

	got := gitutil.ProjectRoot(tmp, time.Second)
	gotResolved, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatalf("EvalSymlinks(got=%q): %v", got, err)
	}
	if gotResolved != wantResolved {
		t.Errorf("ProjectRoot(git repo) = %q (resolved %q), want %q", got, gotResolved, wantResolved)
	}
}

func TestProjectRoot_NoTimeout_StillWorks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)

	// Pass timeout=0 - no context bound. Should still resolve quickly for
	// a local git command (no network involved).
	got := gitutil.ProjectRoot(tmp, 0)
	if got == "" {
		t.Error("ProjectRoot(... timeout=0) returned empty for valid git repo")
	}
}

func TestHasCommits_NotARepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir() // NOT a git repo
	if gitutil.HasCommits(tmp, time.Second) {
		t.Error("HasCommits(non-git) = true, want false")
	}
}

func TestHasCommits_UnbornHEAD(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	// Fresh `git init` — HEAD points at refs/heads/main but no commits exist.
	if gitutil.HasCommits(tmp, time.Second) {
		t.Error("HasCommits(unborn HEAD) = true, want false")
	}
}

func TestHasCommits_AfterCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	cmd := exec.Command("git", "commit", "--allow-empty", "-m", "init")
	cmd.Dir = tmp
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit --allow-empty: %v\n%s", err, out)
	}
	if !gitutil.HasCommits(tmp, time.Second) {
		t.Error("HasCommits(after commit) = false, want true")
	}
}

// gitInit runs `git init` in dir. Helper kept private to this test file.
func gitInit(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init in %s: %v\n%s", dir, err, out)
	}
	// Ensure git allows operations (some sandboxed CIs need this; harmless on dev).
	_ = os.Setenv("GIT_AUTHOR_NAME", "test")
	_ = os.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	_ = os.Setenv("GIT_COMMITTER_NAME", "test")
	_ = os.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

// ProjectRootErr names why it failed, with real git: a plain dir is ErrNotARepo, an
// expired budget ErrGitTimeout, an unreadable dir neither - git's own diagnostic.
func TestProjectRootErr(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	if _, err := gitutil.ProjectRootErr(t.TempDir(), time.Second); !errors.Is(err, gitutil.ErrNotARepo) {
		t.Errorf("a plain dir: %v", err)
	}

	repo := t.TempDir()
	gitInit(t, repo)
	want, _ := filepath.EvalSymlinks(repo)
	root, err := gitutil.ProjectRootErr(repo, time.Second)
	if got, _ := filepath.EvalSymlinks(root); err != nil || got != want {
		t.Errorf("a repo: %q %v, want %q", root, err, want)
	}

	if _, err := gitutil.ProjectRootErr(repo, time.Nanosecond); !errors.Is(err, gitutil.ErrGitTimeout) {
		t.Errorf("a 1 ns budget: %v", err)
	}

	if os.Geteuid() == 0 {
		t.Skip("running as root: chmod 000 does not lock the dir")
	}
	locked := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	_, err = gitutil.ProjectRootErr(locked, time.Second)
	if err == nil || errors.Is(err, gitutil.ErrNotARepo) || errors.Is(err, gitutil.ErrGitTimeout) || !strings.Contains(err.Error(), "locked") {
		t.Errorf("an unreadable dir: want git's diagnostic, got %v", err)
	}
}
