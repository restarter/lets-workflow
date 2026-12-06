//go:build unix

package peerscmd

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
	"github.com/restarter/lets-workflow/cli/internal/taskstate"
)

// ResolveOptions configures ResolveOrchestrator.
type ResolveOptions struct {
	Session string // the caller
	Cwd     string // the caller's checkout (its branch carries the binding)
	// Branch: the caller's checked-out branch, read OUTSIDE the resolution budget;
	// empty means resolve it here (branchOf(ctx, Cwd), inside whatever budget ctx
	// carries). A caller under its own timeout (Orchestrator's 2500ms) must read the
	// branch before that timeout starts - git exec fails instantly on an expired
	// context, and an unreadable branch is unbound, which re-routes to a DIFFERENT
	// orchestrator than the one this branch is actually bound to.
	Branch string
}

// Candidate is one orchestrator an unbound caller could mean.
type Candidate struct {
	Name     string `json:"name"`
	Scope    string `json:"scope,omitempty"`
	Alive    string `json:"alive"`
	Session  string `json:"session"`
	RepoRoot string `json:"repo_root"`
	Relation string `json:"relation,omitempty"`
}

// Resolution is which orchestrator a caller's /lets:orc talks to. It never writes.
// SelfRecord is the caller's own recorded `orchestrator:` line (nil when none).
type Resolution struct {
	SelfRecord  *SelfRecord  `json:"self_record"`
	Source      string       `json:"source"` // self | bound | single | ambiguous | none
	Scope       string       `json:"scope"`  // branch: the binding belongs to the branch
	Target      *Peer        `json:"target,omitempty"`
	Candidates  []Candidate  `json:"candidates"`
	Elsewhere   []Candidate  `json:"elsewhere"`   // live orchestrators outside the deciding tier, unrelated ones included - informational, never picked
	NotRunning  []NotRunning `json:"not_running"` // recorded here, no live process - never a candidate, never addressable
	Reason      string       `json:"reason,omitempty"`
	Remediation string       `json:"remediation,omitempty"` // the exact line to show the user; set with every Reason
	Refused     []Refused    `json:"refused,omitempty"`
	Degraded    []Degraded   `json:"degraded"`
	detail      string       // the remediation's detail (no_orchestrator: "", not_running, ...); never in the JSON
}

// refusalDetails is every reason a resolution can end on, with the details each
// can carry ("" = none). remedy must answer every pair; remedy_test.go iterates this
// table and scans the package source so it cannot fall behind.
var refusalDetails = map[string][]string{
	"target_not_alive":  {""},
	"no_orchestrator":   {"", "not_running", "liveness_unknown", "records_unreadable"},
	"target_unsendable": {"name_not_unique", "liveness_unknown"},
	"branch_unreadable": {""},
	"budget_exhausted":  {""},
}

// remedy is the one line a user acts on for a resolution dead end; the orc skill
// prints it verbatim. Every command named here must be able to act on that refusal
// (remedy_test.go).
func remedy(reason, detail, name string) string {
	switch reason + "/" + detail {
	case "target_not_alive/":
		return "Orchestrator " + name + " has no running process - open its session and write one line in it to bring it back, or bind this branch to a live one: /lets:start <id> --orc=\"<name>\""
	case "no_orchestrator/":
		return "No orchestrator is recorded or running for this repo - start one with /lets:start --main in the main checkout, then bind this branch: /lets:start <id> --orc=\"<name>\""
	case "no_orchestrator/not_running":
		return "Orchestrator " + name + " is recorded here but has no running process - open its session and write one line in it to bring it back, or bind this branch to a live one: /lets:start <id> --orc=\"<name>\""
	case "no_orchestrator/liveness_unknown":
		return "The Claude session registry could not be read in full - retry"
	case "no_orchestrator/records_unreadable":
		return "This repo's orchestrator records could not be read - fix the task-state line degraded[] names, then retry"
	case "target_unsendable/name_not_unique":
		return "Two live sessions are named " + name + " - /rename one of them"
	case "target_unsendable/liveness_unknown":
		return "The Claude session registry could not be read in full - retry"
	case "branch_unreadable/":
		return "This checkout's branch could not be read - retry"
	case "budget_exhausted/":
		return "Resolution ran out of time - retry"
	}
	return ""
}

// Refused is an orchestrator this caller cannot address, with the reason a human
// can act on. It never carries a session id a sender could try anyway.
type Refused struct {
	Name     string `json:"name"`
	Scope    string `json:"scope,omitempty"`
	Session6 string `json:"session6,omitempty"`
	Reason   string `json:"reason"` // target_not_alive | target_unsendable
	Detail   string `json:"detail,omitempty"`
}

// branchOf is the checked-out branch of cwd ("" when detached or unreadable).
var branchOf = func(ctx context.Context, cwd string) string {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", cwd, "branch", "--show-current").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// prevBranchOf is the branch cwd had checked out before the current one (git's
// @{-1}); "" when there is none or git fails. A var: tests supply it.
var prevBranchOf = func(ctx context.Context, cwd string) string {
	out, err := exec.CommandContext(ctx, "git", "-C", cwd, "rev-parse", "--abbrev-ref", "@{-1}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// prevBranchHint names the binding a worktree's previous branch had, for a branch
// made outside `lets worktree switch` (which carries orc: itself). --create: such a
// branch usually has no task-state file yet.
const prevBranchHint = " This branch has no orc: binding; the worktree's previous branch %s was bound to %s - bind this one: lets worktree task-state set --create --orc '%s' --json"

// prevBranchBinding is the hint for an unbound caller whose worktree's previous
// branch carried an orc: binding ("" when it did not, or anything could not be read).
func prevBranchBinding(ctx context.Context, v *nameView, cwd, branch string) string {
	if branch == "" || branch == v.merge {
		return ""
	}
	prev := prevBranchOf(ctx, cwd)
	if prev == "" || prev == branch || prev == v.merge {
		return ""
	}
	orc, ok := boundName(v.mainRoot, v.merge, prev)
	if !ok {
		return ""
	}
	return fmt.Sprintf(prevBranchHint, prev, orc, orc)
}

// nameView is what the name resolution reads: every live session of the machine (as
// `who` builds them, each with its relation), the machine-wide registry snapshot, the
// caller repo's merge-branch `orchestrator:` records, and the merge-branch name.
// caller is the caller's repo; repos maps each registry pid to its repo.
type nameView struct {
	mainRoot, merge string
	caller          repoInfo
	repos           map[int]repoInfo
	rows            []Peer
	snap            ccregistry.Snapshot
	recs            []taskstate.Orchestrator
	degraded        []Degraded
}

// viewOpts selects what a view reads.
type viewOpts struct {
	enrich   bool // read related rows' branch, branch task-state and transcript mtime
	sameOnly bool // keep only the caller repo's sessions (the hub: one Orca repo at a time)
}

// loadNameView is the machine-wide view of the caller whose main checkout is
// mainRoot: every live session, each with its relation to this repo.
func loadNameView(ctx context.Context, mainRoot string) *nameView {
	return loadView(ctx, mainRoot, viewOpts{enrich: true})
}

func loadView(ctx context.Context, mainRoot string, o viewOpts) *nameView {
	entries, repos, caller, snap, degraded := registryPeers(mainRoot)
	if o.sameOnly {
		entries = sameRepo(entries, repos, caller)
	}
	v := &nameView{mainRoot: mainRoot, caller: caller, repos: repos, snap: snap, degraded: append([]Degraded{}, degraded...)}
	src, sdeg := repoSources(ctx, mainRoot, caller, entries, repos)
	v.degraded = append(v.degraded, sdeg...)
	v.merge, v.recs = src[caller.main].merge, src[caller.main].recs
	v.rows = whoRows(ctx, caller, entries, repos, snap, src, o.enrich)
	return v
}

// callerEntry is the caller's own registry entry: among the live entries with session
// sid, the one running in the caller's repo. None there -> no entry (fail closed):
// another process carrying the same session id - an unrelated repo's, or one whose
// cwd does not resolve - is never the caller's identity, its record or its self row
// (lets-t5cfa; Codex plan review r3). Every self lookup goes through it.
func callerEntry(v *nameView, sid string) (ccregistry.Entry, bool) {
	for _, e := range v.snap.Entries {
		if e.SessionID == sid && relationOf(v.caller, v.repos[e.Pid]) == relSame {
			return e, true
		}
	}
	return ccregistry.Entry{}, false
}

// callerRow is the caller's own row (nil when it has none).
func callerRow(v *nameView, sid string) *Peer {
	if e, ok := callerEntry(v, sid); ok {
		return rowOf(v, e)
	}
	return nil
}

// boundName is the `orc:` binding of branch in mainRoot's task-state; the
// merge-branch, a detached HEAD or an invalid name is unbound.
func boundName(mainRoot, merge, branch string) (string, bool) {
	slug, ok := taskstate.Slug(branch)
	if !ok || branch == merge {
		return "", false
	}
	st, err := taskstate.Read(filepath.Join(mainRoot, ".lets"), slug)
	if err != nil || !ccregistry.ValidName(st.Orc) {
		return "", false
	}
	return st.Orc, true
}

// ResolveOrchestrator decides, by session NAME, whom the caller's /lets:orc talks
// to; first match wins:
//
//   - bound: the branch's `orc:<name>` - first, also for a recorded orchestrator.
//     The target is the one live registry entry with that name anywhere on the
//     machine; none is refused target_not_alive, several target_unsendable.
//   - self: the caller's own row is an orchestrator row of this repo.
//   - single / ambiguous: one / several orchestrator rows of the first non-empty
//     tier - this LETS project (same repo or shared .lets), then a parent or nested
//     repo; an unrelated project's orchestrator is never picked and is listed in
//     elsewhere[].
//   - none.
//
// An orchestrator row is a name recorded in ITS OWN repo's merge-branch task-state,
// or (only when none of that repo's recorded names is live) that repo's
// <repo>-orc[-scope] name. SelfRecord is always
// the caller's own record, whatever the source - and only while the caller's name is
// carried by one live session machine-wide (else nil, and degraded[] names
// self_name_not_unique). It never writes.
func ResolveOrchestrator(ctx context.Context, v *nameView, o ResolveOptions) *Resolution {
	res := &Resolution{Scope: "branch", Candidates: []Candidate{}, Elsewhere: []Candidate{}, NotRunning: notRunningOrchestrators(v), Refused: []Refused{}, Degraded: append([]Degraded{}, v.degraded...)}
	// remName / remDetail feed the remediation of a reason that refuses nobody
	// (no_orchestrator): refused[] keeps meaning "an orchestrator this caller cannot
	// address", so it stays empty for none.
	var remName, remDetail string
	// branch is read below; the post-step reads it only on the unbound none path.
	var branch string
	defer func() {
		if res.Reason != "" && res.Remediation == "" {
			name, detail := remName, remDetail
			if len(res.Refused) > 0 {
				name, detail = res.Refused[0].Name, res.Refused[0].Detail
			}
			if len(res.Refused) > 1 { // name_not_unique: one refusal per session carrying the name
				ids := make([]string, len(res.Refused))
				for i, r := range res.Refused {
					ids[i] = r.Session6
				}
				name += " (" + strings.Join(ids, ", ") + ")"
			}
			res.Remediation, res.detail = remedy(res.Reason, detail, name), detail
			// One post-step: a branch made outside `lets worktree switch` lost the
			// binding its worktree's previous branch had - name it (never on ambiguous).
			if res.Reason == "no_orchestrator" && (detail == "" || detail == "not_running") {
				res.Remediation += prevBranchBinding(ctx, v, o.Cwd, branch)
			}
		}
	}()
	self := callerRow(v, o.Session)
	if e, ok := callerEntry(v, o.Session); ok && e.NameOK {
		for _, r := range v.recs {
			if r.Name != e.Name {
				continue
			}
			// A record belongs to a name, not a session: a second live session under
			// the same name (a reused MAIN-LETS) never inherits the record or its grant.
			if len(v.snap.Named(e.Name)) == 1 {
				res.SelfRecord = &SelfRecord{Name: r.Name, Scope: r.Scope, Standing: r.Standing}
			} else {
				res.Degraded = append(res.Degraded, Degraded{Source: "claude", Reason: "self_name_not_unique", Detail: e.Name})
			}
			break
		}
	}
	branch = o.Branch
	if branch == "" {
		branch = branchOf(ctx, o.Cwd)
	}
	if name, ok := boundName(v.mainRoot, v.merge, branch); ok {
		res.Source = "bound"
		var hits []ccregistry.Entry
		seen := map[string]bool{}
		for _, e := range v.snap.Named(name) { // a parked session and its continuation are one
			if !seen[e.SessionID] {
				seen[e.SessionID] = true
				hits = append(hits, e)
			}
		}
		switch {
		case len(hits) == 1:
			res.Target = boundTarget(v, hits[0])
		case len(hits) > 1:
			res.Reason = "target_unsendable"
			for _, h := range hits {
				res.Refused = append(res.Refused, Refused{Name: name, Session6: session6(h.SessionID), Reason: "target_unsendable", Detail: "name_not_unique"})
			}
		case v.snap.Degraded != nil:
			// a live session the registry could not read may carry the name
			res.Reason = "target_unsendable"
			res.Refused = append(res.Refused, Refused{Name: name, Reason: "target_unsendable", Detail: "liveness_unknown"})
		default:
			res.Reason = "target_not_alive"
			res.Refused = append(res.Refused, Refused{Name: name, Reason: "target_not_alive"})
		}
		return res
	}
	if self != nil && self.Orchestrator {
		t := *self
		res.Source, res.Target = "self", &t
		return res
	}
	// An exhausted budget degrades loudly, never falls through to a DIFFERENT live
	// orchestrator: an unreadable branch may be a bound one (lets-cbmg7).
	if ctx.Err() != nil {
		res.Source = "none"
		if branch == "" {
			res.Reason = "branch_unreadable"
			res.Degraded = append(res.Degraded, Degraded{Source: "git", Reason: "branch_unreadable"})
		} else {
			res.Reason = "budget_exhausted"
			res.Degraded = append(res.Degraded, Degraded{Source: "context", Reason: "deadline_exceeded"})
		}
		return res
	}
	// Unbound: the first non-empty tier decides - this LETS project, then a parent or
	// nested repo (lets-t5cfa). An unrelated project's orchestrator is never picked: it
	// lands in elsewhere[] with every other orchestrator outside the deciding tier.
	// Only the caller's own row is excluded; a foreign process under the same session
	// id stays a (tier 0) orchestrator.
	byTier := map[int][]Peer{}
	for _, p := range v.rows {
		if p.Orchestrator && (self == nil || p.Session != self.Session || p.Name != self.Name || p.RepoRoot != self.RepoRoot) {
			byTier[tierOf(p.Relation)] = append(byTier[tierOf(p.Relation)], p)
		}
	}
	decide := 0
	for _, t := range []int{1, 2} {
		if len(byTier[t]) > 0 {
			decide = t
			break
		}
	}
	for _, t := range []int{1, 2, 0} {
		for _, p := range byTier[t] {
			c := Candidate{Name: p.Name, Scope: p.Scope, Alive: p.Alive, Session: p.Session, RepoRoot: p.RepoRoot, Relation: p.Relation}
			if decide != 0 && t == decide {
				res.Candidates = append(res.Candidates, c)
			} else {
				res.Elsewhere = append(res.Elsewhere, c)
			}
		}
	}
	switch orchs := byTier[decide]; {
	case decide == 0:
		res.Source = "none"
		res.Reason = "no_orchestrator" // its own statement: remedy_test.go reads the first literal after `=`
		switch {
		case v.snap.Degraded != nil:
			remDetail = "liveness_unknown"
		case hasDegradedSource(res.Degraded, "taskstate"):
			// a record that could not be read may name a live orchestrator: never "start one"
			remDetail = "records_unreadable"
		case len(res.NotRunning) > 0:
			names := make([]string, len(res.NotRunning))
			for i, n := range res.NotRunning {
				names[i] = n.Name
			}
			remName, remDetail = strings.Join(names, ", "), "not_running"
		}
	case len(orchs) == 1 && v.snap.Degraded == nil:
		t := orchs[0]
		res.Source, res.Target = "single", &t
	default:
		// several in the deciding tier, or one beside a live registry entry that could
		// not be read (it may be another orchestrator): never let one outrank the unknown
		res.Source = "ambiguous"
	}
	return res
}

// hasDegradedSource reports whether any degraded[] entry comes from source.
func hasDegradedSource(ds []Degraded, source string) bool {
	for _, d := range ds {
		if d.Source == source {
			return true
		}
	}
	return false
}

// boundTarget is the Peer a bound name resolves to: the row built from that very
// registry entry (rowOf: session, name AND pid) - related rows enriched and standing-
// capable, an unrelated row bare and never standing - else a bare row with its cwd.
// Two live processes can share a session id, and machine-wide also a name, across
// repos, so anything short of the pid would hand back another process's row.
func boundTarget(v *nameView, e ccregistry.Entry) *Peer {
	if p := rowOf(v, e); p != nil {
		t := *p
		return &t
	}
	return &Peer{Name: e.Name, Session: e.SessionID, Session6: session6(e.SessionID), Cwd: e.Cwd, State: e.Status, Alive: "alive"}
}
