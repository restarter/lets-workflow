//go:build unix

package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/cli"
)

// TestWorktreePushedStub: the v0.11 call shape (execute.md's autosquash) gets
// unverified, never not_pushed, so an older plugin never rewrites history.
func TestWorktreePushedStub(t *testing.T) {
	root := cli.NewRootCmd()
	root.SetArgs([]string{"worktree", "pushed", "--branch", "b", "--commit", "abc1234", "--json"})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	if err := root.Execute(); err != nil {
		t.Fatalf("pushed stub failed: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "not_pushed") {
		t.Fatalf("the stub must never answer not_pushed: %s", out.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if got["state"] != "unverified" || got["reason"] != "deprecated" || got["deprecated"] == "" || got["ok"] != true {
		t.Errorf("unexpected envelope: %v", got)
	}
}
