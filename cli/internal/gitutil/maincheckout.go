package gitutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// MainCheckoutOf is the main checkout of the repository that contains path, read
// from the filesystem only - no git fork, because it runs once per distinct cwd of
// the machine-wide session registry (lets-t5cfa). It is the nearest ancestor of path
// (path included) that holds `.git`: a `.git` directory makes that ancestor the main
// checkout, a `.git` file is a linked worktree resolved through LinkedWorktreeMain.
// ok=false when no `.git` exists up to the filesystem root, the `.git` file is not a
// linked worktree's (a submodule), or an entry cannot be read. The nearest `.git`
// wins, so a repository nested inside another resolves to itself. The result is
// symlink-resolved.
func MainCheckoutOf(path string) (string, bool) {
	dir, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	for {
		fi, err := os.Lstat(filepath.Join(dir, ".git"))
		switch {
		case err == nil && fi.IsDir():
			return dir, true
		case err == nil && fi.Mode().IsRegular():
			main, ok := LinkedWorktreeMain(dir)
			if !ok {
				return "", false
			}
			r, err := filepath.EvalSymlinks(main)
			if err != nil {
				return "", false
			}
			return r, true
		case err == nil, !errors.Is(err, fs.ErrNotExist):
			return "", false // a .git that is neither a directory nor a file, or unreadable
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
