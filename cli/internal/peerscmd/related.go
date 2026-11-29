//go:build unix

package peerscmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/restarter/lets-workflow/cli/internal/gitutil"
)

// A session's repo relative to the caller's (lets-t5cfa): the same repo, a repo
// sharing the caller's resolved .lets/ (one LETS project), the repo the caller's
// checkout is nested in, a repo nested in the caller's, or none. Relations are between
// MAIN checkouts, never cwds: a nested repo's own worktrees are not "nested in" its
// parent, and two sibling repos nested in one parent are unrelated.
const (
	relSame       = "same"
	relSharedLets = "shared_lets"
	relParent     = "parent"
	relNested     = "nested"
	relNone       = "none"
)

// repoInfo is one main checkout: its symlink-resolved path, and its resolved .lets
// directory when it is a LETS project ("" otherwise). main "" = not in a repo.
type repoInfo struct{ main, lets string }

// mainCheckoutOf is gitutil.MainCheckoutOf, a seam for tests.
var mainCheckoutOf = gitutil.MainCheckoutOf

// repoInfoOf is the repoInfo of a main checkout path.
func repoInfoOf(main string) repoInfo {
	if r, err := filepath.EvalSymlinks(main); err == nil {
		main = r
	}
	ri := repoInfo{main: main}
	if l, err := filepath.EvalSymlinks(filepath.Join(main, ".lets")); err == nil {
		if fi, err := os.Stat(l); err == nil && fi.IsDir() {
			ri.lets = l
		}
	}
	return ri
}

// repoCache resolves each distinct cwd once per call (stat and read only, no fork).
type repoCache map[string]repoInfo

func (c repoCache) of(cwd string) repoInfo {
	if ri, ok := c[cwd]; ok {
		return ri
	}
	var ri repoInfo
	if main, ok := mainCheckoutOf(cwd); ok {
		ri = repoInfoOf(main)
	}
	c[cwd] = ri
	return ri
}

// under reports whether p lies strictly below root.
func under(p, root string) bool { return strings.HasPrefix(p, root+string(filepath.Separator)) }

// relationOf is row's relation to caller; the first match wins.
func relationOf(caller, row repoInfo) string {
	switch {
	case caller.main == "" || row.main == "":
		return relNone
	case row.main == caller.main:
		return relSame
	case caller.lets != "" && row.lets == caller.lets:
		return relSharedLets
	case under(caller.main, row.main):
		return relParent
	case under(row.main, caller.main):
		return relNested
	}
	return relNone
}

// tierOf is a relation's auto-pick tier: 1 this LETS project, 2 a parent or nested
// repo, 0 never auto-picked.
func tierOf(rel string) int {
	switch rel {
	case relSame, relSharedLets:
		return 1
	case relParent, relNested:
		return 2
	}
	return 0
}

// inRepo reports a row of this LETS project: the same repo, or one sharing its .lets.
func inRepo(rel string) bool { return tierOf(rel) == 1 }
