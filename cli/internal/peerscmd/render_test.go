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
