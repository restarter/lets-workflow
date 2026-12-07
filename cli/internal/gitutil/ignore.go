// ignore.go: whether git tracks or ignores a path.

package gitutil

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// Tracked reports whether git's index holds rel (a file, or any file under the
// directory rel) in dir's repository. Any git failure is an error - never
// "untracked". The caller owns the deadline through ctx.
func Tracked(ctx context.Context, dir, rel string) (bool, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "ls-files", "--cached", "--", rel).Output()
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) != "", nil
}

// Ignored reports whether git ignores rel in dir: .gitignore files at every
// level (anchored or not), .git/info/exclude and core.excludesFile. Exit 0 =
// ignored, exit 1 = not ignored; any other outcome is an error - never "not
// ignored". A tracked path is never reported ignored (git's own rule).
func Ignored(ctx context.Context, dir, rel string) (bool, error) {
	err := exec.CommandContext(ctx, "git", "-C", dir, "check-ignore", "-q", "--", rel).Run()
	if err == nil {
		return true, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}
