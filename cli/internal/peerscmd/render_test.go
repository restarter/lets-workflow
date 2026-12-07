//go:build unix

package peerscmd

import (
	"bytes"
	"strings"
	"testing"
)

// A recorded orchestrator with no process gets its own line after the rows, saying
// how to bring it back - never a row.
func TestRenderWho_NotRunning(t *testing.T) {
	var buf bytes.Buffer
	RenderWho(&buf, &WhoResult{
		Envelope:   newEnvelope("who"),
		Peers:      []Peer{{Name: "MAIN-LETS", Session6: "aaaaaa", Alive: "alive", Orchestrator: true}},
		NotRunning: []NotRunning{{Name: "MAIN-GONE"}},
	})
	out := buf.String()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "orchestrator") || lines[1] != "not running  MAIN-GONE  open its session and write one line in it" {
		t.Errorf("render: %q", out)
	}
}

// Orca's view rides as marks on a row and its not-running line, and its status as
// one line of its own - never a degraded line.
func TestRenderWho_OrcaMarks(t *testing.T) {
	var buf bytes.Buffer
	RenderWho(&buf, &WhoResult{
		Envelope:   newEnvelope("who"),
		Peers:      []Peer{{Name: "MAIN-LETS", Session6: "aaaaaa", Alive: "alive", Orchestrator: true, Surface: "terminal", OrcaState: "working"}},
		NotRunning: []NotRunning{{Name: "MAIN-GONE", Surface: "chat", OrcaState: "done"}},
		Orca:       &OrcaView{Status: "verb_missing", Detail: "agent list"},
	})
	out := buf.String()
	for _, want := range []string{"surface=terminal orca=working", "not running  MAIN-GONE  open its session and write one line in it  surface=chat  orca=done", "\norca: verb_missing agent list\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("render misses %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "degraded") {
		t.Errorf("Orca is never a degraded line:\n%s", out)
	}
}
