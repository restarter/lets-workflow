//go:build unix

package peerscmd

import (
	"context"
	"os"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/letsconfig"
	"github.com/restarter/lets-workflow/cli/internal/orcacmd"
)

// OrcaView is what Orca's agent list added, or why it added nothing. It never
// enters degraded[]: Orca is informational, the registry stays the source of truth.
type OrcaView struct {
	Status     string   `json:"status"` // ok | verb_missing | timeout | <orcacmd failure reason>
	Detail     string   `json:"detail,omitempty"`
	OtherHosts []string `json:"other_hosts,omitempty"` // hostScope.omittedHostIds - list with `orca agent list --environment <id>`
}

// listOrcaAgents is orcacmd.ListAgents, a seam so tests supply Orca's agent list.
var listOrcaAgents = orcacmd.ListAgents

// orcaCap bounds the one Orca read - its own budget, never the resolution's.
const orcaCap = 1500 * time.Millisecond

// Remediation suffixes for an orchestrator with no process (K19: named constants,
// appended in one post-step, never a new reason / detail pair).
const (
	orcaChatHint     = " An Orca chat sleeps between turns and Orca's idle-chat timeout (about 30 min, an app setting) ends its process - raise or disable it, or run the orchestrator as an Orca terminal tab."
	orcaTerminalHint = " Its Orca terminal tab has no running agent - open the tab and start it."
)

// orcaMatch is what Orca says about one session name.
type orcaMatch struct{ Surface, State string }

// orcaEnabled is the gate: LETS_LAUNCHER=orca in the merged env of mainRoot (no git
// fork). Off -> Orca is never called and no `orca` key is emitted.
func orcaEnabled(mainRoot string) bool {
	home, _ := os.UserHomeDir()
	return letsconfig.MergedEnv(mainRoot, home)["LETS_LAUNCHER"] == "orca"
}

// orcaRead reads Orca's agent list once, on its own cap. NewClient's lookup takes no
// context (its PATH probe has its own 2 s), so the read runs in a goroutine and an
// expired cap returns {timeout} at once - the goroutine's buffered result is dropped.
// The map holds each title seen on exactly one claude row: a title seen twice names
// nobody, and Orca's own session id is never a Claude session id.
func orcaRead() (map[string]orcaMatch, *OrcaView) {
	ctx, cancel := context.WithTimeout(context.Background(), orcaCap)
	defer cancel()
	type result struct {
		info *orcacmd.AgentsInfo
		f    *orcacmd.Failure
	}
	ch := make(chan result, 1)
	list := listOrcaAgents // read the seam once, here: the goroutine may outlive the caller
	go func() {
		info, f := list(ctx)
		ch <- result{info, f}
	}()
	var r result
	select {
	case r = <-ch:
	case <-ctx.Done():
		return nil, &OrcaView{Status: "timeout", Detail: "orca agent list did not answer within 1.5 s"}
	}
	switch {
	case r.f != nil && r.f.Reason == orcacmd.ReasonVerbMissing:
		return nil, &OrcaView{Status: "verb_missing", Detail: r.f.Verb}
	case r.f != nil:
		return nil, &OrcaView{Status: r.f.Reason, Detail: r.f.Detail}
	case r.info == nil:
		return nil, &OrcaView{Status: orcacmd.ReasonOutputUnrecognized}
	case r.info.Truncated:
		// a row beyond the cut may carry the same title: no match is provably unique
		return nil, &OrcaView{Status: "truncated", Detail: "orca agent list was truncated - no rows marked"}
	}
	count := map[string]int{}
	first := map[string]orcaMatch{}
	for _, a := range r.info.Agents {
		if a.Agent != "claude" || a.Title == "" {
			continue
		}
		count[a.Title]++
		first[a.Title] = orcaMatch{Surface: a.Kind, State: a.State}
	}
	matches := map[string]orcaMatch{}
	for title, n := range count {
		if n == 1 {
			matches[title] = first[title]
		}
	}
	return matches, &OrcaView{Status: "ok", OtherHosts: r.info.OmittedHostIDs}
}

// orcaJoin reads Orca once, on its own cap, and marks the rows and not-running
// entries whose name is the title of exactly one claude agent row. A title that
// matches nothing is ignored.
func orcaJoin(rows []Peer, notRunning []NotRunning) *OrcaView {
	matches, view := orcaRead()
	markOrca(matches, rows, notRunning)
	return view
}

// markOrca annotates only a name carried by exactly one live row: a duplicate_name
// row, or a name two rows share, gets nothing - the title could be either session.
func markOrca(matches map[string]orcaMatch, rows []Peer, notRunning []NotRunning) {
	live := map[string]int{}
	for _, r := range rows {
		live[r.Name]++
	}
	for i := range rows {
		if rows[i].Name == "" || rows[i].Duplicate || live[rows[i].Name] != 1 {
			continue
		}
		if m, ok := matches[rows[i].Name]; ok {
			rows[i].Surface, rows[i].OrcaState = m.Surface, m.State
		}
	}
	for i := range notRunning {
		if m, ok := matches[notRunning[i].Name]; ok {
			notRunning[i].Surface, notRunning[i].OrcaState = m.Surface, m.State
		}
	}
}

// orcaHint is the remediation suffix for names with no process: the terminal hint
// only when every one of them matched an Orca terminal; else (a chat, or no match -
// the launcher is Orca, so a sleeping chat is the likely cause) the chat hint.
func orcaHint(surfaces []string) string {
	if len(surfaces) == 0 {
		return orcaChatHint
	}
	for _, s := range surfaces {
		if s != "terminal" {
			return orcaChatHint
		}
	}
	return orcaTerminalHint
}
