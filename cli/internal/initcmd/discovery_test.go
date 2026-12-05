package initcmd

import (
	"strings"
	"testing"
)

// discoveryProblems returns every way the lesson-logging text breaks the
// owner's rule (lets-x2z9a, owner 2026-12-01): a rule-shaped lesson - how the
// owner works included - is proposed as wording for the file that owns it and
// never written silently; memory keeps no process rule. It reads only its
// argument, so TestDiscoveryLogging can feed it in-memory mutants.
func discoveryProblems(f map[string]string) []string {
	var p []string
	core := sectionSpan(f["core"], "## Discovery Logging")
	for _, need := range []string{
		"propose the verified lesson's wording for the file that owns it",
		"never write it yourself",
		"`Proposed for <file>: <lesson>`",
		"A process rule - how the owner works too - never goes to memory",
		"`Remembered: <fact>`",
	} {
		if !strings.Contains(core, need) {
			p = append(p, "core ## Discovery Logging lacks: "+need)
		}
	}
	for _, cmd := range []string{"done", "end"} {
		if strings.Contains(f[cmd], "Recorded in") {
			p = append(p, cmd+".md writes a rule-shaped lesson itself (Recorded in) - it must propose it")
		}
		if !strings.Contains(f[cmd], "is proposed, never written: ") || !strings.Contains(f[cmd], "the team file, or the tracker board file") {
			p = append(p, cmd+".md must propose every rule-shaped lesson, the team file included")
		}
	}
	return p
}

func TestDiscoveryLogging(t *testing.T) {
	f := map[string]string{
		"core": readPlugin(t, "rules/lets-rules.md"),
		"done": readPlugin(t, "commands/done.md"),
		"end":  readPlugin(t, "commands/end.md"),
	}
	for _, problem := range discoveryProblems(f) {
		t.Error(problem)
	}

	mutants := []struct{ name, key, old, new string }{
		{"core writes the lesson itself", "core", "never write it yourself", "write it"},
		{"process rules back in memory", "core", "A process rule - how the owner works too - never goes to memory", "Rules go to memory"},
		{"team file written silently", "done", "is proposed, never written: ", "goes to its file: "},
		{"end records into the team file", "end", "`Proposed for <file>: <lesson>`", "`Recorded in <file>: <lesson>`"},
	}
	for _, m := range mutants {
		if !strings.Contains(f[m.key], m.old) {
			t.Fatalf("mutant %q: anchor %q is gone from %s", m.name, m.old, m.key)
		}
		g := map[string]string{}
		for k, v := range f {
			g[k] = v
		}
		g[m.key] = strings.Replace(f[m.key], m.old, m.new, 1)
		if len(discoveryProblems(g)) == 0 {
			t.Errorf("mutant %q passed the check", m.name)
		}
	}
}
