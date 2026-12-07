//go:build unix

package peerscmd

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/orcacmd"
)

// withOrcaAgents stubs Orca's agent list and counts the calls.
func withOrcaAgents(t *testing.T, fn func() (*orcacmd.AgentsInfo, *orcacmd.Failure)) *int {
	t.Helper()
	calls := 0
	old := listOrcaAgents
	listOrcaAgents = func(context.Context) (*orcacmd.AgentsInfo, *orcacmd.Failure) { calls++; return fn() }
	t.Cleanup(func() { listOrcaAgents = old })
	return &calls
}

func agents(rows ...orcacmd.AgentRow) func() (*orcacmd.AgentsInfo, *orcacmd.Failure) {
	return func() (*orcacmd.AgentsInfo, *orcacmd.Failure) { return &orcacmd.AgentsInfo{Agents: rows}, nil }
}

func claudeAgent(title, kind, state string) orcacmd.AgentRow {
	return orcacmd.AgentRow{OrcaSessionID: "65036cc1-orca-own-id", Kind: kind, Agent: "claude", State: state, Title: title, HostID: "local"}
}

// sleepPastCap is an Orca that does not answer within orcaCap.
func sleepPastCap() (*orcacmd.AgentsInfo, *orcacmd.Failure) {
	time.Sleep(orcaCap + time.Second)
	return &orcacmd.AgentsInfo{}, nil
}

// ---- who ----

func TestWho_OrcaOffNeverCalled(t *testing.T) {
	repo := repoWithLets(t, "terminal")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}})
	calls := withOrcaAgents(t, agents(claudeAgent("MAIN-LETS", "terminal", "working")))
	res := who(t, WhoOptions{Cwd: repo})
	b, _ := json.Marshal(res)
	if *calls != 0 || res.Orca != nil || strings.Contains(string(b), `"orca"`) || strings.Contains(string(b), `"surface"`) {
		t.Errorf("launcher terminal: calls=%d %s", *calls, b)
	}
}

func TestWho_OrcaMarksRowsAndNotRunning(t *testing.T) {
	repo := repoWithLets(t, "orca")
	taskState(t, repo, "main", "orchestrator: MAIN-LETS\norchestrator: MAIN-GONE\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}, {103, sidWork, "W1", repo}})
	withOrcaAgents(t, agents(
		claudeAgent("MAIN-LETS", "terminal", "working"),
		claudeAgent("MAIN-GONE", "chat", "done"),
		orcacmd.AgentRow{Kind: "terminal", Agent: "codex", State: "waiting", Title: "W1"}, // never a claude title
		claudeAgent("SOMEONE-ELSE", "terminal", "done"),                                   // matches nothing: ignored
	))
	res := who(t, WhoOptions{Cwd: repo})
	m, w := peerBySession(res.Peers, sidMain), peerBySession(res.Peers, sidWork)
	if m == nil || m.Surface != "terminal" || m.OrcaState != "working" {
		t.Errorf("live row: %+v", m)
	}
	if w == nil || w.Surface != "" || w.OrcaState != "" {
		t.Errorf("a codex row's title marks nobody: %+v", w)
	}
	if len(res.NotRunning) != 1 || res.NotRunning[0].Surface != "chat" || res.NotRunning[0].OrcaState != "done" {
		t.Errorf("not_running: %+v", res.NotRunning)
	}
	if res.Orca == nil || res.Orca.Status != "ok" {
		t.Errorf("orca: %+v", res.Orca)
	}
}

func TestWho_OrcaDuplicateTitleMarksNobody(t *testing.T) {
	repo := repoWithLets(t, "orca")
	taskState(t, repo, "main", "orchestrator: MAIN-LETS\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}})
	withOrcaAgents(t, agents(claudeAgent("MAIN-LETS", "terminal", "working"), claudeAgent("MAIN-LETS", "chat", "done")))
	res := who(t, WhoOptions{Cwd: repo})
	if m := peerBySession(res.Peers, sidMain); m == nil || m.Surface != "" || m.OrcaState != "" {
		t.Errorf("two claude rows titled MAIN-LETS: %+v", m)
	}
}

// Two live sessions named X and one Orca title X: the title could be either, so
// neither row is annotated.
func TestWho_OrcaDuplicateLiveNameMarksNobody(t *testing.T) {
	repo := repoWithLets(t, "orca")
	claudeHome(t, []regRow{{101, sidMain, "X", repo}, {102, sidFable, "X", repo}})
	withOrcaAgents(t, agents(claudeAgent("X", "terminal", "working")))
	res := who(t, WhoOptions{Cwd: repo})
	for _, sid := range []string{sidMain, sidFable} {
		if p := peerBySession(res.Peers, sid); p == nil || !p.Duplicate || p.Surface != "" || p.OrcaState != "" {
			t.Errorf("duplicate live name X: %+v", p)
		}
	}
}

// A truncated agent list proves no title unique: nothing is marked, and the view
// says why (never degraded[]).
func TestWho_OrcaTruncatedMarksNobody(t *testing.T) {
	repo := repoWithLets(t, "orca")
	taskState(t, repo, "main", "orchestrator: MAIN-LETS\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}})
	withOrcaAgents(t, func() (*orcacmd.AgentsInfo, *orcacmd.Failure) {
		return &orcacmd.AgentsInfo{Agents: []orcacmd.AgentRow{claudeAgent("MAIN-LETS", "terminal", "working")}, Truncated: true}, nil
	})
	res := who(t, WhoOptions{Cwd: repo})
	if m := peerBySession(res.Peers, sidMain); m == nil || m.Surface != "" || m.OrcaState != "" {
		t.Errorf("truncated list marked a row: %+v", m)
	}
	if res.Orca == nil || res.Orca.Status != "truncated" {
		t.Errorf("orca: %+v", res.Orca)
	}
	for _, d := range res.Degraded {
		if d.Source == "orca" {
			t.Errorf("Orca entered degraded[]: %+v", d)
		}
	}
}

// Orca's problems stay in the orca object: rows and degraded[] are what they are
// without Orca.
func TestWho_OrcaFailuresNeverDegrade(t *testing.T) {
	repo := repoWithLets(t, "orca")
	taskState(t, repo, "main", "orchestrator: MAIN-LETS\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}})
	withOrcaAgents(t, agents())
	base := who(t, WhoOptions{Cwd: repo})

	withOrcaAgents(t, func() (*orcacmd.AgentsInfo, *orcacmd.Failure) {
		return nil, &orcacmd.Failure{Reason: orcacmd.ReasonVerbMissing, Verb: "agent list"}
	})
	res := who(t, WhoOptions{Cwd: repo})
	if res.Orca == nil || res.Orca.Status != "verb_missing" || !reflect.DeepEqual(res.Peers, base.Peers) || !reflect.DeepEqual(res.Degraded, base.Degraded) {
		t.Errorf("verb missing: orca=%+v peers=%+v degraded=%+v", res.Orca, res.Peers, res.Degraded)
	}

	withOrcaAgents(t, func() (*orcacmd.AgentsInfo, *orcacmd.Failure) {
		return &orcacmd.AgentsInfo{OmittedHostIDs: []string{"env-7"}}, nil
	})
	if res = who(t, WhoOptions{Cwd: repo}); res.Orca == nil || res.Orca.Status != "ok" || !reflect.DeepEqual(res.Orca.OtherHosts, []string{"env-7"}) {
		t.Errorf("omitted host: %+v", res.Orca)
	}

	withOrcaAgents(t, sleepPastCap)
	start := time.Now()
	res = who(t, WhoOptions{Cwd: repo})
	if took := time.Since(start); took > orcaCap+time.Second {
		t.Errorf("who waited %v for Orca", took)
	}
	if res.Orca == nil || res.Orca.Status != "timeout" || !reflect.DeepEqual(res.Peers, base.Peers) || !reflect.DeepEqual(res.Degraded, base.Degraded) {
		t.Errorf("timeout: orca=%+v peers=%+v degraded=%+v", res.Orca, res.Peers, res.Degraded)
	}
}

// ---- orchestrator ----

// A resolved orchestrator never reads Orca.
func TestOrchestrator_OrcaNotReadWhenResolved(t *testing.T) {
	root := repoWithLets(t, "orca")
	withBranch(t, "feature/x")
	recordOrchestrators(t, root, "orchestrator: MAIN-LETS\n")
	claudeHome(t, []regRow{{1, sidM, "MAIN-LETS", root}, {3, sidW, "W", root}})
	calls := withOrcaAgents(t, agents(claudeAgent("MAIN-LETS", "terminal", "working")))
	res, env := orcEnv(t, root, sidW)
	if res.Source != "single" || *calls != 0 || env["orca"] != nil {
		t.Errorf("single: calls=%d %+v", *calls, res)
	}
}

func TestOrchestrator_OrcaTargetNotAlive(t *testing.T) {
	root := repoWithLets(t, "orca")
	withBranch(t, "feature/x")
	bindBranch(t, root, "feature/x", "GONE")
	claudeHome(t, []regRow{{3, sidW, "W", root}})
	base := remedy("target_not_alive", "", "GONE")

	withOrcaAgents(t, sleepPastCap)
	start := time.Now()
	res, _ := orcEnv(t, root, sidW)
	if took := time.Since(start); took > orcaCap+time.Second {
		t.Errorf("orchestrator waited %v for Orca", took)
	}
	if res.Source != "bound" || res.Reason != "target_not_alive" || len(res.Refused) != 1 || res.Refused[0].Name != "GONE" ||
		res.Orca == nil || res.Orca.Status != "timeout" || res.Remediation != base+orcaChatHint {
		t.Errorf("timeout: orca=%+v remediation=%q res=%+v", res.Orca, res.Remediation, res)
	}

	for kind, hint := range map[string]string{"chat": orcaChatHint, "terminal": orcaTerminalHint} {
		withOrcaAgents(t, agents(claudeAgent("GONE", kind, "done")))
		res, _ = orcEnv(t, root, sidW)
		if res.Orca == nil || res.Orca.Status != "ok" || res.Remediation != base+hint {
			t.Errorf("%s match: %q", kind, res.Remediation)
		}
	}
}

// no_orchestrator/not_running: the not-running names are marked and the suffix
// follows their surface; plain no_orchestrator gets no suffix.
func TestOrchestrator_OrcaNotRunning(t *testing.T) {
	root := repoWithLets(t, "orca")
	withBranch(t, "feature/x")
	recordOrchestrators(t, root, "orchestrator: MAIN-GONE\n")
	claudeHome(t, []regRow{{3, sidW, "W", root}})
	withOrcaAgents(t, agents(claudeAgent("MAIN-GONE", "terminal", "done")))
	res, _ := orcEnv(t, root, sidW)
	if res.Reason != "no_orchestrator" || len(res.NotRunning) != 1 || res.NotRunning[0].Surface != "terminal" ||
		res.Remediation != remedy("no_orchestrator", "not_running", "MAIN-GONE")+orcaTerminalHint {
		t.Errorf("not running in a terminal: %q %+v", res.Remediation, res.NotRunning)
	}

	// nothing recorded: no name to annotate - Orca is never read, no suffix
	recordOrchestrators(t, root, "")
	calls := withOrcaAgents(t, agents(claudeAgent("MAIN-GONE", "terminal", "done")))
	res, env := orcEnv(t, root, sidW)
	if res.Reason != "no_orchestrator" || len(res.NotRunning) != 0 || *calls != 0 || env["orca"] != nil || res.Remediation != remedy("no_orchestrator", "", "") {
		t.Errorf("nothing recorded: calls=%d orca=%v remediation=%q", *calls, env["orca"], res.Remediation)
	}
}

// A provenance probe renders no marks: who with --from-name / --from-addr never
// reads Orca.
func TestWho_ProbeNeverReadsOrca(t *testing.T) {
	repo := repoWithLets(t, "orca")
	taskState(t, repo, "main", "orchestrator: MAIN-LETS\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}, {103, sidWork, "W1", repo}})
	calls := withOrcaAgents(t, agents(claudeAgent("MAIN-LETS", "terminal", "working")))
	res, err := Who(context.Background(), WhoOptions{Cwd: repo, Orc: "MAIN-LETS", Session: sidMain, Probe: StandingProbe{FromName: "W1", FromAddr: "uds:/tmp/cc-socks/103.sock"}})
	if err != nil || !res.OK || *calls != 0 || res.Orca != nil {
		t.Errorf("who with a probe: calls=%d orca=%+v err=%v", *calls, res.Orca, err)
	}
}
