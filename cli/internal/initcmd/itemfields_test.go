package initcmd

import (
	"strings"
	"testing"
)

// TestItemFieldsContract pins lets-3ii73: the per-item hand-off contract lives
// once in protocol/roles.md, the review brief asks for it under a standing
// ITEM FIELDS marker, a deferred review-round item points at it, and core
// states the general id rule instead of the task-only one.
func TestItemFieldsContract(t *testing.T) {
	const heading = "## Items handed over"
	roles := readPlugin(t, "protocol/roles.md")
	if n := strings.Count(roles, "\n"+heading+"\n"); n != 1 {
		t.Fatalf("protocol/roles.md: %q appears %d times, want 1", heading, n)
	}
	section := region(t, roles, "roles.md items", heading, "\n## ")
	for _, field := range []string{"mechanism", "evidence", "consequence", "`file:line`", "the fix", "how to prove it"} {
		if !strings.Contains(section, field) {
			t.Errorf("protocol/roles.md %s: missing field %q", heading, field)
		}
	}
	for file, body := range map[string]string{
		"commands/handoff.md":         readPlugin(t, "commands/handoff.md"),
		"commands/review-round.md":    readPlugin(t, "commands/review-round.md"),
		"skills/create-task/SKILL.md": readPlugin(t, "skills/create-task/SKILL.md"),
	} {
		if !strings.Contains(body, "`protocol/roles.md` `"+heading+"`") {
			t.Errorf("%s does not point at protocol/roles.md %s", file, heading)
		}
	}
	brief := region(t, readPlugin(t, "commands/handoff.md"), "handoff review brief", "## What we want from the review", "## How to verify locally")
	var line string
	for _, l := range strings.Split(brief, "\n") {
		if strings.Contains(l, "ITEM FIELDS:") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("commands/handoff.md review brief: no ITEM FIELDS: line")
	}
	for _, field := range []string{"mechanism", "evidence", "consequence", "file:line", "the fix", "how to prove it"} {
		if !strings.Contains(line, field) {
			t.Errorf("commands/handoff.md ITEM FIELDS line: missing field %q", field)
		}
	}
	core := readPlugin(t, "rules/lets-rules.md")
	if strings.Contains(core, "**Task mentions**") {
		t.Error("rules/lets-rules.md: the task-only mention rule must be replaced, not kept beside the id rule")
	}
	if n := strings.Count(core, "**An id never goes alone:**"); n != 1 {
		t.Errorf("rules/lets-rules.md: id rule appears %d times, want 1", n)
	}
}
