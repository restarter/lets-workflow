package gitutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MainCheckoutOf is the main checkout of the repository that contains path, read
// from the filesystem only - no git fork, because it runs once per distinct cwd of
// the machine-wide session registry (lets-t5cfa). It agrees with mainRootOf
// (DetectInsideWorktreeAt: the parent of --git-common-dir, whatever the common dir is
// called). It walks up from path (path included) to the nearest `.git`, probed with
// os.Stat so a symlinked `.git` counts as what it points at:
//
//   - a `.git` directory makes that ancestor the main checkout;
//   - a `.git` file is resolved by gitFileMain: a linked worktree, the root of a
//     bare repo with a `.git` pointer file, or a submodule - which keeps walking up,
//     so a session inside a submodule stays the superproject's.
//
// ok=false when no `.git` exists up to the filesystem root, a `.git` file fits none
// of those shapes, or an entry cannot be read. The nearest `.git` wins, so a
// repository nested inside another resolves to itself. The result is
// symlink-resolved.
func MainCheckoutOf(path string) (string, bool) {
	dir, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	for {
		fi, err := os.Stat(filepath.Join(dir, ".git"))
		switch {
		case err == nil && fi.IsDir():
			return dir, true
		case err == nil && fi.Mode().IsRegular():
			main, ok, up := gitFileMain(dir)
			if up {
				break // a submodule: its superproject is further up
			}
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

// gitFileMain resolves the `.git` FILE of dir by its `gitdir:` (relative joined to
// dir), in this order:
//
//  1. the gitdir holds `commondir` -> the main checkout is the parent of the common
//     dir, for ANY common-dir name (a linked worktree, also of a bare repo);
//  2. the gitdir is `<git dir>/modules/<name>` under ANY git dir (isSubmoduleGitdir)
//     -> a submodule: up=true, the caller keeps walking up from dir's parent;
//  3. the gitdir holds `HEAD` and an `objects` directory -> dir itself is the main
//     checkout (a bare repo with a `.git` pointer file beside it);
//  4. otherwise ok=false.
//
// LinkedWorktreeMain is left as it is: its render / hook contract accepts only a
// common dir named `.git`.
func gitFileMain(dir string) (main string, ok, up bool) {
	data, err := os.ReadFile(filepath.Join(dir, ".git"))
	if err != nil {
		return "", false, false
	}
	var gitdir string
	for _, line := range strings.Split(string(data), "\n") {
		if v, found := strings.CutPrefix(strings.TrimSpace(line), "gitdir:"); found {
			gitdir = strings.TrimSpace(v)
			break
		}
	}
	if gitdir == "" {
		return "", false, false
	}
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(dir, gitdir)
	}
	gitdir = filepath.Clean(gitdir)
	if common, err := os.ReadFile(filepath.Join(gitdir, "commondir")); err == nil {
		c := strings.TrimSpace(string(common))
		if c == "" {
			return "", false, false
		}
		if !filepath.IsAbs(c) {
			c = filepath.Join(gitdir, c)
		}
		return filepath.Dir(filepath.Clean(c)), true, false
	}
	if isSubmoduleGitdir(gitdir) {
		return "", false, true
	}
	if _, err := os.Stat(filepath.Join(gitdir, "HEAD")); err == nil {
		if fi, err := os.Stat(filepath.Join(gitdir, "objects")); err == nil && fi.IsDir() {
			return dir, true, false
		}
	}
	return "", false, false
}

// isSubmoduleGitdir reports a submodule's gitdir: the part before the LAST
// `/modules/` segment of the cleaned, slash-normalized path is a git dir (it holds a
// HEAD file). That covers `<main>/.git/modules/<n>`, a submodule checked out in a
// linked worktree (`<main>/.git/worktrees/<wt>/modules/<n>`), a bare superproject
// (`/x/.bare/modules/<n>`) and nested submodules (`.git/modules/a/modules/b`).
func isSubmoduleGitdir(gitdir string) bool {
	slash := filepath.ToSlash(filepath.Clean(gitdir))
	i := strings.LastIndex(slash, "/modules/")
	if i <= 0 {
		return false
	}
	fi, err := os.Stat(filepath.Join(filepath.FromSlash(slash[:i]), "HEAD"))
	return err == nil && fi.Mode().IsRegular()
}
