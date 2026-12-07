//go:build unix

package peerscmd

import (
	"context"
	"os"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
)

func rootOf(cwd string) (string, *Error) {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	root := gitutil.ProjectRoot(cwd, 2*time.Second)
	if root == "" {
		return "", &Error{Code: ExitNotInRepo, Kind: "not_in_repo", Message: "not inside a git repository"}
	}
	return root, nil
}

// RoleOptions configures RoleSet: a v0.10.0 caller's flags, accepted and ignored -
// nothing resolves roles or records a proof any more.
type RoleOptions struct {
	Session  string
	Role     string
	Task     string
	Scope    string
	Cwd      string
	Takeover bool
}

// RoleSet is the deprecated `lets peers role set`: a v0.10.0 caller's call that
// records nothing (the /clear proof is the task-state session_proof key, lets-gbfpd)
// and takes no lock. Every flag still parses; a valid --session answers ok=true
// granted=true with deprecated, so a v0.10.0 plugin's gates pass.
func RoleSet(_ context.Context, _ string, o RoleOptions) (*RoleResult, error) {
	res := &RoleResult{Envelope: newEnvelope("role")}
	res.Deprecated = deprecatedText
	if !ccregistry.ValidSession(o.Session) {
		e := &Error{Code: ExitUsage, Kind: "usage", Message: "role set needs a valid --session"}
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message}
		return res, e
	}
	res.OK, res.Role = true, &RoleInfo{Role: o.Role, Granted: true}
	return res, nil
}

// RoleClear is the deprecated `lets peers role clear`: records nothing, removes
// nothing (a legacy .role file is never read or written), answers ok=true.
func RoleClear(_ context.Context, _ string, session string) (*RoleResult, error) {
	res := &RoleResult{Envelope: newEnvelope("role")}
	res.Deprecated = deprecatedText
	if !ccregistry.ValidSession(session) {
		e := &Error{Code: ExitUsage, Kind: "usage", Message: "role clear needs a valid --session"}
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message}
		return res, e
	}
	res.OK = true
	return res, nil
}

// Orchestrator is `lets peers orchestrator`: ResolveOrchestrator over the machine's
// registry rows (related repos first) and merge-branch records (no roles, no Orca),
// on the hot path of every session start, done, end and Orchestrator offer. It
// refreshes the last-seen file of each live orchestrator row of this LETS project.
func Orchestrator(ctx context.Context, cwd, session string) (*OrchestratorResult, error) {
	return OrchestratorWith(ctx, cwd, session, StandingProbe{})
}

// orcaAfterResolution reads Orca for a resolution with no live orchestrator: it marks
// not_running[], joins the bound name of a target_not_alive directly, and appends the
// Orca remediation suffix on target_not_alive and no_orchestrator/not_running.
func orcaAfterResolution(r *Resolution, res *OrchestratorResult) *OrcaView {
	matches, view := orcaRead()
	markOrca(matches, nil, res.NotRunning)
	var names []string
	switch {
	case r.Reason == "target_not_alive" && len(r.Refused) > 0:
		names = []string{r.Refused[0].Name}
	case r.Reason == "no_orchestrator" && r.detail == "not_running":
		for _, n := range res.NotRunning {
			names = append(names, n.Name)
		}
	default:
		return view
	}
	var surfaces []string
	for _, n := range names {
		if m, ok := matches[n]; ok {
			surfaces = append(surfaces, m.Surface)
		}
	}
	if len(surfaces) < len(names) { // a name nothing matched: the chat hint
		surfaces = append(surfaces, "")
	}
	res.Remediation += orcaHint(surfaces)
	return view
}

// OrchestratorWith is Orchestrator answering, for a probe (the harness envelope of a
// message this worker or lead received), whether its bound orchestrator sent it under
// a standing grant: standing_ok / standing_reason (standingFromOrchestrator).
func OrchestratorWith(ctx context.Context, cwd, session string, probe StandingProbe) (*OrchestratorResult, error) {
	res := &OrchestratorResult{Envelope: newEnvelope("orchestrator"), Candidates: []Candidate{}, Elsewhere: []Candidate{}, NotRunning: []NotRunning{}}
	if probe.given() {
		// every return carries the answer once the probe was passed: an error is false
		defer func() { standingOnError(&res.Standing, res.Error) }()
	}
	if e := probe.usage(); e != nil {
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message}
		return res, e
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	// Read the branch on the INCOMING, unbounded ctx, before the budget below starts.
	// exec.CommandContext fails instantly on an expired context, and an unreadable
	// branch looks unbound - which would re-route to a DIFFERENT live orchestrator
	// instead of the one this branch is bound to (lets-cbmg7).
	branch := branchOf(ctx, cwd)
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	mainRoot, e := mainRootOf(cwd)
	if e != nil {
		res.Error = &ErrorInfo{Kind: e.Kind, Message: e.Message, Remediation: e.Remediation}
		return res, e
	}
	v := loadNameView(ctx, mainRoot)
	r := ResolveOrchestrator(ctx, v, ResolveOptions{Session: session, Cwd: cwd, Branch: branch})
	refreshLastSeen(mainRoot, ownRows(v.rows))
	res.OK = true
	res.Source, res.Scope, res.Target, res.Candidates, res.Reason, res.Refused, res.Degraded = r.Source, r.Scope, r.Target, r.Candidates, r.Reason, r.Refused, r.Degraded
	res.Remediation, res.SelfRecord = r.Remediation, r.SelfRecord
	res.Elsewhere, res.NotRunning = r.Elsewhere, r.NotRunning
	// Orca annotates a dead end only, after the resolution, on its own cap (K9) - and
	// only when there is a name to annotate: the bound name, or not_running[].
	if (r.Reason == "target_not_alive" || (r.Source == "none" && len(r.NotRunning) > 0)) && orcaEnabled(mainRoot) {
		res.Orca = orcaAfterResolution(r, res)
	}
	if probe.given() {
		res.Standing = standingOf(standingFromOrchestrator(v, r, probe))
	}
	return res, nil
}
