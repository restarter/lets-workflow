//go:build unix

package peerscmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/letsconfig"
	"github.com/restarter/lets-workflow/cli/internal/orcacmd"
	"github.com/restarter/lets-workflow/cli/internal/peername"
	"github.com/restarter/lets-workflow/cli/internal/peertail"
	"github.com/restarter/lets-workflow/cli/internal/redact"
	"github.com/restarter/lets-workflow/cli/internal/taskid"
	"github.com/restarter/lets-workflow/cli/internal/taskstate"
)

// WhoOptions configures Who.
type WhoOptions struct {
	Cwd            string
	Orc            string // filter: sessions whose branch is bound to this orchestrator name
	ExcludeSession string
	Session        string        // self lookup
	OrcaRepos      bool          // every repo Orca knows, validated in Go; orchestrator rows carry repo_index
	Timeout        time.Duration // total budget (default 2500ms)
	// Probe (with Orc = this session's own name) asks whether a message this
	// orchestrator received may be answered under its standing grant: standing_ok /
	// standing_reason (standingFromWorker). Caller is the session asking when Session
	// is empty (the cli layer's $CLAUDE_CODE_SESSION_ID).
	Probe  StandingProbe
	Caller string
}

// listOrcaRepos is orcacmd.ListRepos, a seam so tests supply Orca's repo list.
var listOrcaRepos = orcacmd.ListRepos

// repoByIndex resolves an index through the same seam `who --orca-repos` numbered with.
func repoByIndex(ctx context.Context, idx int) (string, *orcacmd.Failure) {
	info, f := listOrcaRepos(ctx)
	if f != nil {
		return "", f
	}
	for _, r := range info.Repos {
		if r.Index == idx {
			return r.Path, nil
		}
	}
	return "", &orcacmd.Failure{Reason: "repo_index_unknown", Verb: "repo list"}
}

// projectRootOf is gitutil.ProjectRootErr, a seam so tests supply git's failure.
var projectRootOf = gitutil.ProjectRootErr

// mainRootOf is the main checkout of cwd (the current directory when empty), or an
// error whose kind names why (exit 10 for each): not_in_repo (git said so),
// git_timeout, git_failed (git missing, or any other git failure with git's
// diagnostic - a removed or unreadable cwd, a safe.directory refusal). The repository check is git's (ProjectRoot); the main checkout
// comes from gitutil.MainCheckoutOf - the SAME resolver every registry row goes
// through - so the caller and its rows always agree: a caller inside a submodule is
// the superproject's, as its peers there are, not `<super>/.git/modules` (lets-t5cfa,
// Codex branch review r1). Only when that resolver finds nothing does it fall back
// to DetectInsideWorktreeAt's main root.
func mainRootOf(cwd string) (string, *Error) {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	notInRepo := &Error{Code: ExitNotInRepo, Kind: "not_in_repo", Message: "not inside a git repository"}
	if _, err := projectRootOf(cwd, 2*time.Second); err != nil {
		switch {
		case errors.Is(err, gitutil.ErrNotARepo):
			return "", notInRepo
		case errors.Is(err, gitutil.ErrGitTimeout):
			return "", &Error{Code: ExitNotInRepo, Kind: "git_timeout", Message: "git did not answer", Remediation: "git did not answer within 2 s - retry", Cause: err}
		case errors.Is(err, exec.ErrNotFound):
			return "", &Error{Code: ExitNotInRepo, Kind: "git_failed", Message: "git could not run here", Remediation: "git is not installed or not on PATH - install it", Cause: err}
		default:
			return "", &Error{Code: ExitNotInRepo, Kind: "git_failed", Message: "git could not run here", Remediation: "git could not read this directory (" + err.Error() + ") - check that it exists, is readable and is a repository git trusts (safe.directory)", Cause: err}
		}
	}
	if main, ok := gitutil.MainCheckoutOf(cwd); ok {
		return main, nil
	}
	if _, mainRoot := gitutil.DetectInsideWorktreeAt(cwd); mainRoot != "" {
		return mainRoot, nil
	}
	return "", notInRepo
}

func nonEmpty(s, def string) string {
	if s != "" {
		return s
	}
	return def
}

func lastOrch(name, scope, sid, pid, source string) LastOrchestrator {
	lo := LastOrchestrator{Name: name, Scope: redact.Control(scope), Source: source}
	var notes []string
	if ccregistry.ValidSession(sid) {
		lo.Session, lo.Session6 = sid, session6(sid)
	} else {
		notes = append(notes, "session invalid")
	}
	if n, err := strconv.Atoi(pid); err == nil && n >= 0 {
		lo.Pid = &n
	} else {
		notes = append(notes, "pid invalid")
	}
	lo.Note = strings.Join(notes, "; ")
	return lo
}

// Who lists the live Claude sessions of the machine from the session registry, each
// with its repo and relation to this repo: one row per session with its name, and
// for a related row its branch, the branch's task-state task and orc binding,
// and whether it is an orchestrator - a name recorded in its own repo's merge-branch
// task-state, or (only when none of that repo's recorded names is live) the
// <repo>-orc[-scope] convention. No roles, no Orca. Every call refreshes the
// last-seen file of each orchestrator row of this LETS project. With a Probe it also
// answers standing_ok for one inbound message (standingFromWorker).
func Who(ctx context.Context, o WhoOptions) (*WhoResult, error) {
	if o.Timeout <= 0 {
		o.Timeout = 2500 * time.Millisecond
	}
	res := &WhoResult{Envelope: newEnvelope("who"), Peers: []Peer{}}
	if o.Probe.given() {
		// every return carries the answer once the probe was passed: an error is false
		defer func() { standingOnError(&res.Standing, res.Error) }()
		e := o.Probe.usage()
		if e == nil && (o.Orc == "" || o.OrcaRepos) {
			e = &Error{Code: ExitUsage, Kind: "usage", Message: "--from-name / --from-addr answer for this repo's orchestrator: pass --orc <own name>, without --orca-repos"}
		}
		if e != nil {
			res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message}
			return res, e
		}
	}
	if o.OrcaRepos {
		return whoOrcaRepos(ctx, o)
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	mainRoot, e := mainRootOf(o.Cwd)
	if e != nil {
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message, Remediation: e.Remediation}
		return res, e
	}
	res.RepoSlug = peername.RepoSlug(mainRoot)
	v := loadNameView(ctx, mainRoot)
	res.Degraded = append(res.Degraded, v.degraded...)
	if o.Session != "" {
		if self := callerRow(v, o.Session); self != nil {
			cp := *self
			res.Self = &cp
		}
	}
	for _, p := range v.rows {
		if (o.ExcludeSession != "" && p.Session == o.ExcludeSession) || (o.Orc != "" && p.Orc != o.Orc) {
			continue
		}
		res.Peers = append(res.Peers, p)
	}
	res.NotRunning = notRunningOrchestrators(v)
	// after the rows: Orca only annotates them, on its own cap; a provenance probe
	// renders no marks, so it never reads Orca
	if !o.Probe.given() && orcaEnabled(mainRoot) {
		res.Orca = orcaJoin(res.Peers, res.NotRunning)
	}
	if o.Probe.given() {
		caller := nonEmpty(o.Session, o.Caller)
		res.Standing = standingOf(standingFromWorker(v, caller, o.Orc, o.Probe))
	}
	refreshLastSeen(mainRoot, ownRows(v.rows))
	res.OK = true
	return res, nil
}

// NotRunning is an orchestrator recorded in this repo's merge-branch task-state
// with no live process. It is never a candidate and never addressable: opening its
// session brings it back.
type NotRunning struct {
	Name      string `json:"name"`
	Scope     string `json:"scope,omitempty"`
	Surface   string `json:"surface,omitempty"`    // Orca's view, as on Peer
	OrcaState string `json:"orca_state,omitempty"` // Orca's view, as on Peer
}

// notRunningOrchestrators lists the caller repo's recorded orchestrator names with
// no live registry entry. Empty when the registry was not read in full: a live
// entry it could not read may carry the name.
func notRunningOrchestrators(v *nameView) []NotRunning {
	out := []NotRunning{}
	if v.snap.Degraded != nil {
		return out
	}
	for _, r := range v.recs {
		if len(v.snap.Named(r.Name)) == 0 {
			out = append(out, NotRunning{Name: r.Name, Scope: r.Scope})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// mergeBranchOf is the repo's merge-branch, resolved the way the task-state writer
// resolves it (LETS_MERGE_BRANCH, else the origin default branch, else main). The
// git fallback (`symbolic-ref`, one fork) is bounded by what is left of ctx's
// deadline, never more than 2 s: a foreign repo's fork must not overrun the caller's
// budget (sender sits on every inbound message). ok=false only when that fallback
// ran and came back empty because the deadline cut it - the `main` the resolver
// would then fall back to is a guess, never trusted for a foreign repo. The caller's
// own repo passes context.Background() (a fixed 2 s, as before lets-t5cfa). A var:
// tests count which repos are read.
var mergeBranchOf = func(ctx context.Context, root string) (string, bool) {
	timeout := 2 * time.Second
	d, hasDeadline := ctx.Deadline()
	if hasDeadline {
		if left := time.Until(d); left < timeout {
			timeout = max(left, time.Millisecond) // DefaultBranch treats <= 0 as "no timeout"
		}
	}
	cut := false
	home, _ := os.UserHomeDir()
	merge := letsconfig.ResolvedEnv(root, home, func(r string) string {
		b := gitutil.DefaultBranch(r, timeout)
		if b == "" && (ctx.Err() != nil || (hasDeadline && !time.Now().Before(d))) {
			cut = true
		}
		return b
	})["LETS_MERGE_BRANCH"]
	return merge, !cut
}

// repoSource is what one repo contributes to classification: its merge-branch and the
// `orchestrator:` records of that branch's task-state. read=false: not read (a
// non-LETS repo, or the budget ran out before it).
type repoSource struct {
	merge string
	recs  []taskstate.Orchestrator
	read  bool
}

// repoSources reads the caller repo's merge-branch records (always, as before) and
// those of every other LETS repo an entry runs in - related repos first, then
// unrelated ones, each repo once. A repo the budget no longer reaches is skipped and
// named in degraded[] (repo / budget_exhausted): it can never be auto-picked anyway.
// So is a repo whose merge-branch fallback the deadline cut (mergeBranchOf ok=false).
// The caller's own merge-branch is resolved outside the budget.
// Orca's repo list is never read here (only `who --orca-repos`).
func repoSources(ctx context.Context, mainRoot string, caller repoInfo, entries []ccregistry.Entry, repos map[int]repoInfo) (map[string]repoSource, []Degraded) {
	out := map[string]repoSource{}
	merge, _ := mergeBranchOf(context.Background(), mainRoot) // the caller's own: never cut short
	recs, degraded := orchestratorRecords(mainRoot, merge)
	out[caller.main] = repoSource{merge: merge, recs: recs, read: true}
	var related, others []repoInfo
	seen := map[string]bool{caller.main: true}
	for _, e := range entries {
		ri := repos[e.Pid]
		if ri.main == "" || ri.lets == "" || seen[ri.main] {
			continue
		}
		seen[ri.main] = true
		if tierOf(relationOf(caller, ri)) > 0 {
			related = append(related, ri)
		} else {
			others = append(others, ri)
		}
	}
	for _, ri := range append(related, others...) {
		slug := peername.RepoSlug(ri.main)
		if ctx.Err() != nil {
			degraded = append(degraded, Degraded{Source: "repo", Reason: "budget_exhausted", Detail: slug})
			continue
		}
		m, ok := mergeBranchOf(ctx, ri.main)
		if !ok { // the fallback was cut by the deadline: its `main` would be a guess
			degraded = append(degraded, Degraded{Source: "repo", Reason: "budget_exhausted", Detail: slug})
			continue
		}
		r, d := orchestratorRecords(ri.main, m)
		for _, x := range d {
			x.Detail = strings.TrimSpace(slug + " " + x.Detail)
			degraded = append(degraded, x)
		}
		out[ri.main] = repoSource{merge: m, recs: r, read: true}
	}
	return out, degraded
}

// ownRows are the rows of this LETS project (in_repo): the only orchestrators whose
// last-seen files a call may write - never into another project's .lets.
func ownRows(rows []Peer) []Peer {
	var out []Peer
	for _, p := range rows {
		if p.InRepo {
			out = append(out, p)
		}
	}
	return out
}

// orchestratorRecords reads the `orchestrator:` lines of the merge-branch task-state
// of mainRoot. A line that does not parse is named in degraded[]; a missing file is
// no records.
func orchestratorRecords(mainRoot, merge string) ([]taskstate.Orchestrator, []Degraded) {
	slug, ok := taskstate.Slug(merge)
	if !ok {
		return nil, nil
	}
	st, err := taskstate.Read(filepath.Join(mainRoot, ".lets"), slug)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, []Degraded{{Source: "taskstate", Reason: "task_state_unreadable", Detail: err.Error()}}
	}
	recs, bad := taskstate.Orchestrators(st)
	var degraded []Degraded
	for _, b := range bad {
		degraded = append(degraded, Degraded{Source: "taskstate", Reason: "orchestrator_line_invalid", Detail: redact.Cap(redact.Control(b), 120)})
	}
	return recs, degraded
}

// whoRows builds one row per session of entries (the first registry row stands for
// it), each with its repo and its relation to caller. Duplicate is judged over the
// machine-wide snapshot: SendMessage names are machine-wide.
//
// A repo's `orchestrator:` records classify only that repo's own rows (lets-t5cfa): a
// session of another project that carries a name recorded here is not our
// orchestrator. standing is set only on a related row. The <repo>-orc convention
// counts per repo, only when none of that repo's recorded names is live, and only in
// the caller's repo or a LETS repo that was read.
//
// enrich adds what only a related repo may have read: each related session's branch,
// its branch task-state (task, orc) from ITS OWN repo's .lets, and its transcript
// mtime. Unrelated rows are never enriched. The hub (whoOrcaRepos) passes false.
func whoRows(ctx context.Context, caller repoInfo, entries []ccregistry.Entry, repos map[int]repoInfo, snap ccregistry.Snapshot, src map[string]repoSource, enrich bool) []Peer {
	sessionsOf := map[string]map[string]bool{}
	address := map[int]bool{} // pids Named keeps
	for _, e := range snap.Entries {
		if !e.NameOK || sessionsOf[e.Name] != nil {
			continue
		}
		sessionsOf[e.Name] = map[string]bool{}
		for _, n := range snap.Named(e.Name) {
			sessionsOf[e.Name][n.SessionID] = true
			address[n.Pid] = true
		}
	}
	record := map[string]map[string]taskstate.Orchestrator{} // repo main -> name -> its record
	for main, s := range src {
		record[main] = map[string]taskstate.Orchestrator{}
		for _, r := range s.recs {
			if _, dup := record[main][r.Name]; !dup {
				record[main][r.Name] = r
			}
		}
	}
	seen := map[string]bool{} // session + name + repo: one row per addressable process (lets-t5cfa)
	rows := []Peer{}
	recordedLive := map[string]bool{} // repo main -> one of its recorded names is live there
	for _, e := range entries {
		ri := repos[e.Pid]
		// Machine-wide, two live processes can share a session id under different names
		// and repos (`claude -r` beside a running original): the key keeps both, so an
		// unrelated entry listed first never hides a related one. Same session, name and
		// repo is still one row; a parked row collapsed into its continuation has none.
		key := e.SessionID + "\x00" + e.Name + "\x00" + ri.main
		if seen[key] || (e.NameOK && !address[e.Pid]) {
			continue
		}
		seen[key] = true
		rel := relationOf(caller, ri)
		p := Peer{Session: e.SessionID, Session6: session6(e.SessionID), Cwd: e.Cwd, State: e.Status, Alive: "alive", RepoRoot: ri.main, Relation: rel, InRepo: inRepo(rel), pid: e.Pid}
		if e.NameOK {
			p.Name = e.Name
			p.Duplicate = len(sessionsOf[e.Name]) > 1
			if r, ok := record[ri.main][e.Name]; ok && ri.main != "" {
				p.Orchestrator, p.Scope = true, r.Scope
				p.Standing = r.Standing == "on" && rel != relNone
				recordedLive[ri.main] = true
			}
		}
		if !enrich || rel == relNone {
			rows = append(rows, p)
			continue
		}
		p.Branch = branchOf(ctx, e.Cwd)
		if slug, ok := taskstate.Slug(p.Branch); ok && ri.lets != "" && p.Branch != src[ri.main].merge {
			// The UNRESOLVED <main>/.lets, so taskstate keys a shared store by this
			// row's repository (lets-pvqlo): ri.lets is the resolved store, where
			// another repository's file of the same branch would answer.
			if st, err := taskstate.Read(filepath.Join(ri.main, ".lets"), slug); err == nil {
				if taskid.Valid(st.Task) {
					p.Task = st.Task
				}
				if ccregistry.ValidName(st.Orc) {
					p.Orc = st.Orc
				}
			}
		}
		if path, d := peertail.LocateTranscript(ccregistry.HomeDir(), e.Cwd, e.SessionID); d == nil {
			if fi, err := os.Stat(path); err == nil {
				p.LastActivity = fi.ModTime().UTC().Format(time.RFC3339)
			}
		}
		rows = append(rows, p)
	}
	for i := range rows {
		main := rows[i].RepoRoot
		if main == "" || rows[i].Name == "" || rows[i].Orchestrator || recordedLive[main] {
			continue
		}
		if main != caller.main && !src[main].read {
			continue // the convention is a LETS naming: never in a repo LETS did not read
		}
		if scope, ok := peername.ParseOrchestrator(peername.RepoSlug(main), rows[i].Name); ok {
			rows[i].Orchestrator, rows[i].Scope = true, scope
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		ui, uj := rows[i].Relation == relNone, rows[j].Relation == relNone
		if ui != uj {
			return !ui // related rows first
		}
		if rows[i].Orchestrator != rows[j].Orchestrator {
			return rows[i].Orchestrator
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

// whoOrcaRepos is the hub's view: for every repo Orca knows (validated in Go), its
// live orchestrator rows tagged with repo_index, and the stopped ones from its
// last-seen files (the recorded names, or every file when none is recorded),
// minus the live ones. Read-only in every repo: no last-seen write there.
func whoOrcaRepos(ctx context.Context, o WhoOptions) (*WhoResult, error) {
	res := &WhoResult{Envelope: newEnvelope("who"), Peers: []Peer{}, LastOrchestrators: []LastOrchestrator{}}
	res.OK = true
	info, f := listOrcaRepos(ctx)
	if f != nil {
		res.Degraded = append(res.Degraded, Degraded{Source: "orca", Reason: nonEmpty(info.Reason, f.Reason), Detail: f.Detail})
		return res, nil
	}
	for _, name := range info.Dropped {
		res.Degraded = append(res.Degraded, Degraded{Source: "orca", Reason: "repo_not_a_checkout", Detail: name})
	}
	res.Repos = info.Repos
	for _, r := range info.Repos {
		idx, name := r.Index, r.Name
		if fi, err := os.Stat(r.Path); err != nil || !fi.IsDir() {
			res.Degraded = append(res.Degraded, Degraded{Source: "repo", Reason: "repo_invalid", Detail: name})
			continue
		}
		if inWt, main := gitutil.DetectInsideWorktreeAt(r.Path); inWt || main == "" || !fsutil.SameDir(main, r.Path) {
			res.Degraded = append(res.Degraded, Degraded{Source: "repo", Reason: "repo_invalid", Detail: name})
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, o.Timeout)
		v := loadView(rctx, r.Path, viewOpts{sameOnly: true}) // classification only: no branch task-state, no transcript
		cancel()
		rows, recs, degraded := v.rows, v.recs, v.degraded
		for _, d := range degraded {
			d.Detail = strings.TrimSpace(name + " " + d.Detail)
			res.Degraded = append(res.Degraded, d)
		}
		live := map[string]bool{}
		for _, p := range rows {
			if !p.Orchestrator {
				continue
			}
			p.RepoIndex = &idx
			res.Peers = append(res.Peers, p)
			live[p.Name] = true
		}
		recorded := map[string]bool{}
		for _, rec := range recs {
			recorded[rec.Name] = true
		}
		for _, lo := range readLastSeen(peersDir(r.Path)) {
			// A repo with records lists its recorded names; one with none (an
			// orchestrator from before names were recorded) lists every last-seen file.
			ours := recorded[lo.Name] || len(recs) == 0
			if live[lo.Name] || !ours {
				continue
			}
			lo.RepoIndex = &idx
			res.LastOrchestrators = append(res.LastOrchestrators, lo)
		}
	}
	return res, nil
}
