// Package gitutil provides shared git-related helpers used across cli/.
//
// Split out so that hook/sessionstart, initcmd, and statusline don't each
// own a slightly-different copy of "find the git toplevel" with subtly
// different fallback semantics.
package gitutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrGitTimeout is ProjectRootErr's answer when git did not finish in time.
var ErrGitTimeout = errors.New("git timed out")

// ErrNotARepo is ProjectRootErr's answer when git positively said dir is not in
// a git repository ("not a git repository" on its stderr).
var ErrNotARepo = errors.New("not inside a git repository")

// ProjectRootErr is ProjectRoot with the reason it failed: ErrGitTimeout,
// ErrNotARepo, or any other git failure (a safe.directory refusal, an
// inaccessible dir, git missing) as an error carrying git's own diagnostic.
func ProjectRootErr(dir string, timeout time.Duration) (string, error) {
	args := []string{"rev-parse", "--show-toplevel"}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C") // git's diagnostics in English, whatever the locale
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil { // a git that finished as the deadline passed still answered
		return strings.TrimSpace(string(out)), nil
	}
	if ctx.Err() == context.DeadlineExceeded { // git failed and the budget is spent
		return "", ErrGitTimeout
	}
	msg := strings.TrimSpace(stderr.String())
	if strings.Contains(msg, "not a git repository") {
		return "", ErrNotARepo
	}
	if msg == "" {
		return "", err // git missing, or no diagnostic at all
	}
	return "", fmt.Errorf("%w: %s", err, msg)
}

// ProjectRoot returns the git repository toplevel.
//
//   - dir == "" → uses the caller's cwd (omits `git -C`).
//   - dir != "" → runs `git -C dir rev-parse --show-toplevel`.
//   - timeout == 0 → no timeout (use sparingly; recommended for one-shot CLI).
//   - timeout > 0 → context-bounded; recommended on hot paths (hooks, statusline).
//
// Returns "" on any failure (git not installed, not a git repo, timeout, etc.).
//
// Deliberately matches the bash `git rev-parse --show-toplevel 2>/dev/null`
// contract: silent on failure, no os.Getwd() fallback. Callers that need a
// fallback should make it explicit at the call site - silently injecting
// arbitrary cwd as "project root" can mislead downstream commands that trust
// the value.
func ProjectRoot(dir string, timeout time.Duration) string {
	root, _ := ProjectRootErr(dir, timeout)
	return root
}

// Branch returns the current git branch name in dir (or cwd if dir == "").
// Returns "" on failure (detached HEAD, not a repo, etc.). Same silent-failure
// semantics as ProjectRoot — callers decide how to render absence.
func Branch(dir string, timeout time.Duration) string {
	args := []string{"rev-parse", "--abbrev-ref", "HEAD"}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}

	var cmd *exec.Cmd
	if timeout > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd = exec.CommandContext(ctx, "git", args...)
	} else {
		cmd = exec.Command("git", args...)
	}

	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(out))
	if branch == "HEAD" {
		// Detached HEAD - not a useful branch name; surface as empty.
		return ""
	}
	return branch
}

// HasCommits reports whether HEAD resolves to a commit in dir (or cwd if
// dir == ""). Returns false for a freshly `git init`'d repo with no commits
// yet ("unborn HEAD") and for any other case where `git rev-parse --verify
// HEAD` fails (not a repo, git not installed, timeout). Same silent-failure
// semantics as Branch.
//
// Use this to distinguish an unborn HEAD (no commits yet) from a detached
// HEAD (HEAD points at a commit SHA, not a ref) — both make Branch return "",
// but the user-facing wording should differ.
func HasCommits(dir string, timeout time.Duration) bool {
	args := []string{"rev-parse", "--verify", "--quiet", "HEAD"}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}

	var cmd *exec.Cmd
	if timeout > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd = exec.CommandContext(ctx, "git", args...)
	} else {
		cmd = exec.Command("git", args...)
	}

	out, err := cmd.Output()
	return err == nil && len(strings.TrimSpace(string(out))) > 0
}

// DefaultBranch returns the remote's default branch name in dir (or cwd if
// dir == ""), derived from `git symbolic-ref refs/remotes/origin/HEAD`.
// origin/HEAD only exists after a clone (or `git remote set-head origin -a`);
// for fresh `git init` repos or remotes without a set head this returns "".
//
// Returns "" on any failure (no remote, no origin/HEAD ref, not a repo,
// timeout). Same silent-failure semantics as ProjectRoot/Branch - the caller
// decides the fallback (the SessionStart hook falls back to "main", matching
// the model-side fallback documented in local_config_explainer.md).
func DefaultBranch(dir string, timeout time.Duration) string {
	args := []string{"symbolic-ref", "--short", "refs/remotes/origin/HEAD"}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}

	var cmd *exec.Cmd
	if timeout > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd = exec.CommandContext(ctx, "git", args...)
	} else {
		cmd = exec.Command("git", args...)
	}

	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	// --short on refs/remotes/origin/HEAD yields "origin/main" - strip the
	// remote segment so callers get a bare branch name.
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "origin/")
}
