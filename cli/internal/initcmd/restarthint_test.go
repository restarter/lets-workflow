package initcmd

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/cchint"
)

// restartRun runs init once in a fresh repo (statusLine, rules and - when the plugin
// ships one - the beads adapter all installed), lets prep change the project, runs
// init again and returns that second result's emitted envelope.
func restartRun(t *testing.T, withTracker bool, prep func(project string)) (Result, map[string]any) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	project := t.TempDir()
	gitInit(t, project)
	pluginRoot := setupFakePluginRoot(t)
	if withTracker {
		body := "---\nname: tracker-beads\nversion: 0.4.0\n---\n# Tracker\n"
		if err := os.WriteFile(filepath.Join(pluginRoot, "rules", "tracker-beads.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	if _, err := Run(context.Background(), prefs, project, pluginRoot); err != nil {
		t.Fatal(err)
	}
	prep(project)
	res, err := Run(context.Background(), prefs, project, pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res)
	var env map[string]any
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatal(err)
	}
	return res, env
}

func TestRestartHintText_UsesTheOneWording(t *testing.T) {
	if !strings.HasPrefix(RestartHintText, cchint.Restart) {
		t.Errorf("RestartHintText = %q", RestartHintText)
	}
}

// restart_hint is always in the envelope: "" when nothing that loads at session
// start changed, RestartHintText for each producer.
func TestRun_RestartHint(t *testing.T) {
	for _, c := range []struct {
		name        string
		withTracker bool
		prep        func(project string)
		want        string
	}{
		{"nothing changed", true, func(string) {}, ""},
		{"statusLine written", false, func(p string) { _ = os.Remove(filepath.Join(p, ".claude", "settings.json")) }, RestartHintText},
		{"statusLine written to the local file", false, func(p string) {
			_ = os.WriteFile(filepath.Join(p, ".claude", "settings.json"), []byte("{}\n"), 0o644)
			_ = exec.Command("git", "-C", p, "add", "--", ".claude/settings.json").Run() // tracked -> settings.local.json is the target
		}, RestartHintText},
		{"rules installed", false, func(p string) { _ = os.Remove(filepath.Join(p, ".claude", "rules", "lets-rules.md")) }, RestartHintText},
		{"rules refreshed", false, func(p string) {
			_ = os.WriteFile(filepath.Join(p, ".claude", "rules", "lets-rules.md"), []byte("no frontmatter\n"), 0o644)
		}, RestartHintText},
		{"rules updated", false, func(p string) { writeRulesFile(t, filepath.Join(p, ".claude", "rules", "lets-rules.md"), "0.3.0") }, RestartHintText},
		{"tracker adapter updated", true, func(p string) {
			body := "---\nname: tracker-beads\nversion: 0.3.0\n---\n# Tracker\n"
			_ = os.WriteFile(filepath.Join(p, ".claude", "rules", "tracker-beads.md"), []byte(body), 0o644)
		}, RestartHintText},
		{"tracker adapter installed", true, func(p string) { _ = os.Remove(filepath.Join(p, ".claude", "rules", "tracker-beads.md")) }, RestartHintText},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, env := restartRun(t, c.withTracker, c.prep)
			got, present := env["restart_hint"].(string)
			if !present || got != c.want || res.RestartHint != c.want {
				t.Errorf("restart_hint = %q (present=%v), want %q; steps %+v", env["restart_hint"], present, c.want, res.Steps)
			}
			if c.name == "statusLine written to the local file" && !hasStep(res, StepOK, ".claude/settings.local.json statusLine -> 'lets statusline'") {
				t.Errorf("the local file was not the target; steps %+v", res.Steps)
			}
		})
	}
}

// An error envelope built by NewResult carries the key too, empty.
func TestNewResult_RestartHintPresent(t *testing.T) {
	b, _ := json.Marshal(NewResult("", ""))
	if !strings.Contains(string(b), `"restart_hint":""`) {
		t.Errorf("envelope: %s", b)
	}
}
