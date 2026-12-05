//go:build unix

package agentrun

import (
	"reflect"
	"testing"
)

func TestCodexModeArgs(t *testing.T) {
	for mode, want := range map[string][]string{
		"":        {"--sandbox", "read-only"},
		"default": {"--sandbox", "read-only"},
		"auto":    {"--sandbox", "workspace-write"},
		"all-in":  {"--dangerously-bypass-approvals-and-sandbox"},
	} {
		got, err := CodexModeArgs(mode)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("CodexModeArgs(%q) = %v, %v; want %v", mode, got, err, want)
		}
	}
	for _, bad := range []string{"yolo", "All-in"} {
		if got, err := CodexModeArgs(bad); err == nil {
			t.Errorf("CodexModeArgs(%q) = %v, want an error", bad, got)
		}
	}
}
