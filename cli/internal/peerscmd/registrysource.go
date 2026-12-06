//go:build unix

package peerscmd

import (
	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
)

// registryPeers reads the session registry machine-wide - every live entry, as
// ListAgents lists them - and resolves the repo each entry runs in (repos, keyed by
// the entry's pid; repo main "" for a session outside any git checkout). caller is
// the caller's own repo. Resolution is file-only and cached per distinct cwd
// (gitutil.MainCheckoutOf), so a machine-wide read costs no git fork. A degraded
// registry still contributes its readable rows, named in degraded[].
func registryPeers(mainRoot string) (entries []ccregistry.Entry, repos map[int]repoInfo, caller repoInfo, snap ccregistry.Snapshot, degraded []Degraded) {
	snap, degraded = registrySnapshot()
	caller = repoInfoOf(mainRoot)
	cache := repoCache{}
	repos = map[int]repoInfo{}
	for _, e := range snap.Entries {
		entries = append(entries, e)
		repos[e.Pid] = cache.of(e.Cwd)
	}
	return entries, repos, caller, snap, degraded
}

// registrySnapshot reads the machine's Claude session registry and names a registry
// it could not read in full as one degraded[] entry (source claude). Every view
// reads the registry through it.
func registrySnapshot() (ccregistry.Snapshot, []Degraded) {
	snap := ccregistry.Read(ccregistry.HomeDir())
	if snap.Degraded != nil {
		return snap, []Degraded{{Source: "claude", Reason: snap.Degraded.Reason, Detail: snap.Degraded.Detail}}
	}
	return snap, nil
}

// sameRepo keeps the entries of the caller's own repo (main checkout and every
// worktree): tail's carve-out, and the hub's per-repo view.
func sameRepo(entries []ccregistry.Entry, repos map[int]repoInfo, caller repoInfo) []ccregistry.Entry {
	var kept []ccregistry.Entry
	for _, e := range entries {
		if relationOf(caller, repos[e.Pid]) == relSame {
			kept = append(kept, e)
		}
	}
	return kept
}
