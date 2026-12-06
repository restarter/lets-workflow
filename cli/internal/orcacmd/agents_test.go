//go:build unix

package orcacmd

import (
	"context"
	"testing"
)

// agentListJSON is `orca agent list --json` as Orca 1.4.282 printed it (2026-12-07),
// anonymised: every observed row was a terminal; the title of a Claude row is its
// session name. A codex row carries a title too and must never count.
const agentListJSON = `{"ok":true,"result":{"agents":[` +
	`{"orcaSessionId":"65036cc1-0000-4000-8000-000000000001","kind":"terminal","agent":"claude","state":"working","worktreeId":"repo-1::/w/main","workspace":"main","repo":"repo","hostId":"local","paneKey":"tab-1:leaf-1","title":"MAIN-LETS","lastAssistantMessage":"...","updatedAt":"2026-12-07T10:00:00Z"},` +
	`{"orcaSessionId":"65036cc1-0000-4000-8000-000000000002","kind":"terminal","agent":"claude","state":"done","worktreeId":"repo-1::/w/team_a","workspace":"team_a","repo":"repo","hostId":"local","paneKey":"tab-2:leaf-1","title":"a-lead","lastAssistantMessage":"","updatedAt":"2026-12-07T09:00:00Z"},` +
	`{"orcaSessionId":"65036cc1-0000-4000-8000-000000000003","kind":"terminal","agent":"codex","state":"waiting","worktreeId":"repo-1::/w/team_a","workspace":"team_a","repo":"repo","hostId":"local","paneKey":"tab-3:leaf-1","title":"MAIN-LETS"}` +
	`],"truncated":false,"hostScope":{"hostIds":["local"],"omittedHostIds":["env-7"]}}}`

func TestListAgents_Observed(t *testing.T) {
	calls := useFakeOrca(t, func(args []string) (string, string, bool) {
		if joined(args) != "agent list --json" {
			t.Errorf("argv: %q", joined(args))
		}
		return agentListJSON, "", false
	})
	info, f := ListAgents(context.Background())
	if f != nil || len(*calls) != 1 {
		t.Fatalf("%v calls=%d", f, len(*calls))
	}
	if len(info.Agents) != 3 || info.Truncated || len(info.OmittedHostIDs) != 1 || info.OmittedHostIDs[0] != "env-7" {
		t.Fatalf("info: %+v", info)
	}
	a := info.Agents[0]
	if a.Kind != "terminal" || a.Agent != "claude" || a.State != "working" || a.Title != "MAIN-LETS" || a.HostID != "local" || a.OrcaSessionID == "" {
		t.Errorf("row: %+v", a)
	}
}

func TestListAgents_VerbMissing(t *testing.T) {
	for name, h := range map[string]func([]string) (string, string, bool){
		"stderr, exit 1": func([]string) (string, string, bool) { return "", "Unknown command: agent list", true },
		"stdout, exit 1": func([]string) (string, string, bool) { return "Unknown command: agent list", "", true },
		"usage, exit 0": func([]string) (string, string, bool) {
			return "Unknown command: agent list\nUsage: orca <command>", "", false
		},
	} {
		useFakeOrca(t, h)
		if _, f := ListAgents(context.Background()); f == nil || f.Reason != ReasonVerbMissing || f.Verb != "agent list" {
			t.Errorf("%s: %+v", name, f)
		}
	}
}

func TestListAgents_Garbage(t *testing.T) {
	useFakeOrca(t, func([]string) (string, string, bool) { return "not json at all", "", false })
	if _, f := ListAgents(context.Background()); f == nil || f.Reason != ReasonOutputUnrecognized {
		t.Errorf("garbage: %+v", f)
	}
	useFakeOrca(t, func([]string) (string, string, bool) { return `{"ok":true}`, "", false })
	if _, f := ListAgents(context.Background()); f == nil || f.Reason != ReasonOutputUnrecognized {
		t.Errorf("no result: %+v", f)
	}
}

func TestListAgents_NotFound(t *testing.T) {
	old := lookOrca
	lookOrca = func() (string, bool) { return "", false }
	t.Cleanup(func() { lookOrca = old })
	if _, f := ListAgents(context.Background()); f == nil || f.Reason != ReasonNotFound {
		t.Errorf("no binary: %+v", f)
	}
}
