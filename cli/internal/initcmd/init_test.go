package initcmd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/drift"
)

func TestRun_FreshProject(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	giIsolate(t)
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)

	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	result, err := Run(context.Background(), prefs, tmp, pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !hasStep(result, StepOK, ".gitignore: added .lets/, .worktrees/, .mcp.json") {
		t.Errorf("no .gitignore added step; steps: %+v", result.Steps)
	}
	for _, s := range result.Steps {
		if s.Status == StepWarn && strings.Contains(s.Message, ".gitignore") {
			t.Errorf("fresh project got a .gitignore warn: %q", s.Message)
		}
	}

	wantPaths := []string{
		".lets/sessions",
		".lets/.env",
		".lets/.env.example",
		".gitignore",
		".claude/settings.json",
		".claude/rules/lets-rules.md",
	}
	for _, p := range wantPaths {
		if _, err := os.Stat(filepath.Join(tmp, p)); err != nil {
			t.Errorf("missing %s: %v", p, err)
		}
	}

	envData, _ := os.ReadFile(filepath.Join(tmp, ".lets", ".env"))
	if !strings.Contains(string(envData), "LETS_LANGUAGE=English") {
		t.Errorf(".env content wrong:\n%s", envData)
	}
	// Version marker must be present — guards against renderTemplate regressions
	// that would silently drop the LETS_ENV_VERSION block (which RegenerateEnv
	// uses for skip-vs-regen detection on subsequent runs).
	if !strings.Contains(string(envData), "LETS_ENV_VERSION=") {
		t.Errorf(".env missing LETS_ENV_VERSION marker:\n%s", envData)
	}

	// Tighten .env.example assertion: bytes-equal vs renderEnvExample() catches
	// regressions where Step 6 writes wrong path or empty/stale content.
	gotExample, err := os.ReadFile(filepath.Join(tmp, ".lets", ".env.example"))
	if err != nil {
		t.Fatalf("read .env.example: %v", err)
	}
	if !bytes.Equal(gotExample, renderEnvExample()) {
		t.Errorf(".env.example content != renderEnvExample() output\n--- got ---\n%s\n--- want ---\n%s", gotExample, renderEnvExample())
	}

	if len(result.Steps) < 5 {
		t.Errorf("steps = %d, want >=5", len(result.Steps))
	}
}

func TestRun_Idempotent(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	giIsolate(t)
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)
	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}

	if _, err := Run(context.Background(), prefs, tmp, pluginRoot); err != nil {
		t.Fatal(err)
	}
	result, err := Run(context.Background(), prefs, tmp, pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	skipCount := 0
	envSkipped := false
	for _, s := range result.Steps {
		if s.Status == StepSkip {
			skipCount++
			if strings.Contains(s.Message, ".lets/.env") {
				envSkipped = true
			}
		}
	}
	if skipCount < 2 {
		t.Errorf("second run had %d skips, want >=2", skipCount)
	}
	if !envSkipped {
		t.Error("second run did not skip .env step (regression: re-run rewrites .env unconditionally)")
	}
	if !hasStep(result, StepSkip, ".gitignore: entries already ignored by git") {
		t.Errorf("second run did not skip .gitignore; steps: %+v", result.Steps)
	}
}

// hasStep reports whether result holds a step with exactly this status and message.
func hasStep(result Result, status StepStatus, msg string) bool {
	for _, s := range result.Steps {
		if s.Status == status && s.Message == msg {
			return true
		}
	}
	return false
}

// A .mcp.json the project commits is left out of .gitignore, with a warn step.
func TestRun_TrackedMcpJsonWarns(t *testing.T) {
	tmp := giRepo(t)
	giWrite(t, filepath.Join(tmp, ".mcp.json"), "{}\n")
	giGit(t, tmp, "add", ".mcp.json")
	giGit(t, tmp, "commit", "-q", "-m", "base")
	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	result, err := Run(context.Background(), prefs, tmp, setupFakePluginRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if !hasStep(result, StepWarn, ".mcp.json is tracked by git - not added to .gitignore (it can hold a tracker token: keep secrets out of it)") {
		t.Errorf("no tracked .mcp.json warn; steps: %+v", result.Steps)
	}
	if !hasStep(result, StepOK, ".gitignore: added .lets/, .worktrees/") {
		t.Errorf("no .gitignore added step without .mcp.json; steps: %+v", result.Steps)
	}
	data, _ := os.ReadFile(filepath.Join(tmp, ".gitignore"))
	if strings.Contains(string(data), ".mcp.json") {
		t.Errorf(".gitignore got the tracked .mcp.json:\n%s", data)
	}
}

// Init that changes a .gitignore git tracks says so.
func TestRun_TrackedGitignoreWarns(t *testing.T) {
	tmp := giRepo(t)
	giWrite(t, filepath.Join(tmp, ".gitignore"), "node_modules/\n")
	giGit(t, tmp, "add", ".gitignore")
	giGit(t, tmp, "commit", "-q", "-m", "base")
	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	result, err := Run(context.Background(), prefs, tmp, setupFakePluginRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if !hasStep(result, StepWarn, ".gitignore changed (added .lets/, .worktrees/, .mcp.json) - git tracks it: commit it") {
		t.Errorf("no tracked .gitignore warn; steps: %+v", result.Steps)
	}
}

func TestRun_DriftRecomputedAfterInstall(t *testing.T) {
	// Regression: result.Drift used to carry the pre-install snapshot (e.g.
	// State=missing) even when the install step succeeded, producing JSON
	// output that contradicted the steps[] entries. Now it's recomputed
	// against the freshly-written file.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)

	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	res, err := Run(context.Background(), prefs, tmp, pluginRoot)
	if err != nil {
		t.Fatal(err)
	}

	if res.Drift.Detected {
		t.Errorf("Drift.Detected = true after successful install; want false. State=%s", res.Drift.State)
	}
	if res.Drift.State != drift.StateEqual {
		t.Errorf("Drift.State = %s after install; want %s", res.Drift.State, drift.StateEqual)
	}
	if res.Drift.Message != "" {
		t.Errorf("Drift.Message = %q after install; want empty", res.Drift.Message)
	}
	if res.Drift.InstalledVersion == "" {
		t.Error("Drift.InstalledVersion empty after install")
	}
}

func TestRun_RefusesHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	_, err := Run(context.Background(), prefs, home, "/tmp")
	if err == nil || !strings.Contains(err.Error(), "$HOME") {
		t.Errorf("expected $HOME refusal, got %v", err)
	}
}

func TestRun_RefusesRoot(t *testing.T) {
	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	_, err := Run(context.Background(), prefs, "/", "/tmp")
	if err == nil || !strings.Contains(err.Error(), "filesystem root") {
		t.Errorf("expected root refusal, got %v", err)
	}
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
}

// setupFakePluginRoot creates a minimal plugin structure with a rules file.
// Returns the path. Note: no config-template.env is created — `.env.example` is
// generated from letsconfig.Keys defaults at lets init time (post lets-8ilsl).
func setupFakePluginRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	rules := `---
name: lets-rules
version: 0.4.0
---
# Test rules
`
	if err := os.MkdirAll(filepath.Join(root, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "rules", "lets-rules.md"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// Regression pin (lets-wug9k): PROJECT-scope init keeps today's reset-on-ahead
// semantics. The user-scope path (RunUser) deliberately diverges (no-clobber);
// this guards against a future "harmonization" accidentally aligning the two.
func TestRun_ProjectRulesAhead_StillOverwrites(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)
	writeRulesFile(t, filepath.Join(tmp, ".claude", "rules", "lets-rules.md"), "9.9.9")

	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	if _, err := Run(context.Background(), prefs, tmp, pluginRoot); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(tmp, ".claude", "rules", "lets-rules.md"))
	if !strings.Contains(string(data), "version: 0.4.0") {
		t.Errorf("project ahead rules must be reset to plugin version:\n%s", data)
	}
}

func baseScopePrefs(scope string) Prefs {
	return Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true, RulesScope: scope}
}

func hasDelegatedSkip(steps []Step) bool {
	for _, s := range steps {
		if s.Status == StepSkip && strings.Contains(s.Message, "delegated - LETS_RULES_SCOPE=user") {
			return true
		}
	}
	return false
}

// scope=user: the project copy is DELIBERATELY not written, drift report is
// neutralized to the delegated pseudo-state with an empty message (init.md
// renders drift.message when detected - a nag here would contradict the choice).
func TestRun_RulesScopeUser_DelegatesProjectCopy(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)

	result, err := Run(context.Background(), baseScopePrefs("user"), tmp, pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".claude", "rules", "lets-rules.md")); err == nil {
		t.Error("scope=user must not write the project rules copy")
	}
	if result.Drift.Detected || result.Drift.State != DriftStateDelegated || result.Drift.Message != "" {
		t.Errorf("drift must be neutralized to delegated with empty message, got %+v", result.Drift)
	}
	if !hasDelegatedSkip(result.Steps) {
		t.Errorf("missing delegated skip step: %+v", result.Steps)
	}
	env, _ := os.ReadFile(filepath.Join(tmp, ".lets", ".env"))
	if !strings.Contains(string(env), "LETS_RULES_SCOPE=user") {
		t.Errorf(".env must persist LETS_RULES_SCOPE=user:\n%s", env)
	}
}

// The motivating bug, CI-pinned: a flag-less re-run after scope=user must NOT
// re-create the project copy. Exercises effectiveRulesScope's .env read (the
// flag-set test never reaches that path).
func TestRun_RulesScopePersists(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)

	if _, err := Run(context.Background(), baseScopePrefs("user"), tmp, pluginRoot); err != nil {
		t.Fatal(err)
	}
	// Flag-less re-run: RulesScope="" - the value must come from the persisted .env.
	result, err := Run(context.Background(), baseScopePrefs(""), tmp, pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".claude", "rules", "lets-rules.md")); err == nil {
		t.Error("flag-less re-run must NOT re-create the project copy (persistence)")
	}
	if !hasDelegatedSkip(result.Steps) {
		t.Errorf("re-run must stay delegated: %+v", result.Steps)
	}
}

// scope=user but a project copy EXISTS (outdated): it's loaded and wins, so it
// still syncs as today - delegated only suppresses the MISSING case.
func TestRun_RulesScopeUser_ExistingCopyStillSyncs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)
	writeRulesFile(t, filepath.Join(tmp, ".claude", "rules", "lets-rules.md"), "0.3.0")

	if _, err := Run(context.Background(), baseScopePrefs("user"), tmp, pluginRoot); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(tmp, ".claude", "rules", "lets-rules.md"))
	if !strings.Contains(string(data), "version: 0.4.0") {
		t.Errorf("present project copy must still sync to plugin version:\n%s", data)
	}
}

// Fail-safe: any .env scope value other than "user" degrades to project, so a
// typo can never suppress the project rules copy.
func TestRun_RulesScopeInvalidValue_TreatedAsProject(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	gitInit(t, tmp)
	pluginRoot := setupFakePluginRoot(t)

	// initcmd.Run does not validate the value (only the cobra flag does); a
	// hand-edited/typo'd value reaches effectiveRulesScope verbatim.
	if _, err := Run(context.Background(), baseScopePrefs("banana"), tmp, pluginRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".claude", "rules", "lets-rules.md")); err != nil {
		t.Errorf("invalid scope must behave as project (copy written): %v", err)
	}
}

// --- step 7: the statusLine target table (lets-xgsei) ---

const (
	slOKSettings = ".claude/settings.json statusLine -> 'lets statusline'"
	slOKLocal    = ".claude/settings.local.json statusLine -> 'lets statusline'"
	slNotIgnored = ".claude/settings.local.json is not ignored by git - add it to .gitignore so this personal file is never committed"
	slRow6       = `git tracks .claude/settings.local.json - add "statusLine": {"type": "command", "command": "lets statusline"} to it yourself`
	slWrapper    = `{"statusLine": {"type": "command", "command": "bash .lets/statusline.sh"}}`
)

// slInit runs init in dir and returns its result.
func slInit(t *testing.T, dir string) Result {
	t.Helper()
	prefs := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads", SkipBeads: true}
	res, err := Run(context.Background(), prefs, dir, setupFakePluginRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// slPorcelain is `git status --porcelain -- rel` in dir.
func slPorcelain(t *testing.T, dir, rel string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--", rel).Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	return strings.TrimRight(string(out), "\n")
}

// slCommand is the statusLine command in the settings file at path ("" when absent).
func slCommand(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	sl, _ := m["statusLine"].(map[string]any)
	cmd, _ := sl["command"].(string)
	return cmd
}

func slRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func slAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s exists (lstat err %v), want absent", path, err)
	}
}

// slSteps counts the steps with this status whose message contains sub.
func slSteps(res Result, status StepStatus, sub string) int {
	n := 0
	for _, s := range res.Steps {
		if s.Status == status && strings.Contains(s.Message, sub) {
			n++
		}
	}
	return n
}

// slCommit writes rel with body in dir and commits it.
func slCommit(t *testing.T, dir, rel, body string) {
	t.Helper()
	giWrite(t, filepath.Join(dir, filepath.FromSlash(rel)), body)
	giGit(t, dir, "add", "--", rel)
	giGit(t, dir, "commit", "-q", "-m", "add "+rel)
}

// slStubGit puts a /bin/sh "git" first and alone on PATH. script is its body.
func slStubGit(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRun_StatusLineTable(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	const S, L = ".claude/settings.json", ".claude/settings.local.json"
	path := func(dir, rel string) string { return filepath.Join(dir, filepath.FromSlash(rel)) }

	t.Run("row 1 foreign in settings.json - left alone", func(t *testing.T) {
		dir := giRepo(t)
		body := `{"statusLine": {"type": "command", "command": "my-line"}}`
		giWrite(t, path(dir, S), body)
		res := slInit(t, dir)
		if !hasStep(res, StepSkip, ".claude/settings.json statusLine is user-customized - left alone") {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, S)) != body {
			t.Error("settings.json changed")
		}
		slAbsent(t, path(dir, L))
	})

	t.Run("row 1 foreign in the local file wins over settings.json", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, S, slWrapper)
		lBody := `{"statusLine": {"type": "command", "command": "my-line"}}`
		giWrite(t, path(dir, L), lBody)
		sBefore := slPorcelain(t, dir, S)
		res := slInit(t, dir)
		if !hasStep(res, StepSkip, ".claude/settings.local.json statusLine is user-customized - left alone") {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, L)) != lBody || slRead(t, path(dir, S)) != slWrapper {
			t.Error("a settings file changed")
		}
		if got := slPorcelain(t, dir, S); got != sBefore {
			t.Errorf("settings.json status %q -> %q", sBefore, got)
		}
	})

	t.Run("row 2 canonical in the local file - left alone", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, S, slWrapper)
		lBody := `{"statusLine": {"type": "command", "command": "lets statusline"}}`
		giWrite(t, path(dir, L), lBody)
		res := slInit(t, dir)
		if !hasStep(res, StepSkip, ".claude/settings.local.json (statusLine canonical)") {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, L)) != lBody || slRead(t, path(dir, S)) != slWrapper {
			t.Error("a settings file changed")
		}
	})

	t.Run("row 2 canonical in settings.json - left alone", func(t *testing.T) {
		dir := giRepo(t)
		body := `{"statusLine": {"type": "command", "command": "lets statusline"}}`
		giWrite(t, path(dir, S), body)
		res := slInit(t, dir)
		if !hasStep(res, StepSkip, ".claude/settings.json (statusLine canonical)") {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, S)) != body {
			t.Error("settings.json changed")
		}
	})

	t.Run("row 3 untracked settings.json with a wrapper - written with .bak", func(t *testing.T) {
		dir := giRepo(t)
		giWrite(t, path(dir, S), slWrapper)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKSettings) || res.RestartHint != RestartHintText {
			t.Errorf("steps: %+v hint %q", res.Steps, res.RestartHint)
		}
		if slCommand(t, path(dir, S)) != "lets statusline" {
			t.Errorf("settings.json = %s", slRead(t, path(dir, S)))
		}
		if slRead(t, path(dir, S)+".bak") != slWrapper {
			t.Error("no .bak of settings.json")
		}
		slAbsent(t, path(dir, L))
	})

	t.Run("row 3 absent settings.json - created", func(t *testing.T) {
		dir := giRepo(t)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKSettings) {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slCommand(t, path(dir, S)) != "lets statusline" {
			t.Error("settings.json not written")
		}
		if got := slPorcelain(t, dir, S); got != "?? "+S {
			t.Errorf("settings.json status = %q, want a new untracked file", got)
		}
		slAbsent(t, path(dir, L))
	})

	t.Run("row 4 the local file holds a wrapper - local written, no .bak", func(t *testing.T) {
		dir := giRepo(t)
		giWrite(t, path(dir, L), slWrapper)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKLocal) || res.RestartHint != RestartHintText {
			t.Errorf("steps: %+v hint %q", res.Steps, res.RestartHint)
		}
		if slCommand(t, path(dir, L)) != "lets statusline" {
			t.Errorf("local = %s", slRead(t, path(dir, L)))
		}
		slAbsent(t, path(dir, L)+".bak")
		slAbsent(t, path(dir, S))
	})

	t.Run("row 5 tracked settings.json - local written, settings.json untouched", func(t *testing.T) {
		dir := giRepo(t)
		sBody := `{"permissions": {"allow": []}}`
		slCommit(t, dir, S, sBody)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKLocal) || res.RestartHint != RestartHintText {
			t.Errorf("steps: %+v hint %q", res.Steps, res.RestartHint)
		}
		if slRead(t, path(dir, S)) != sBody {
			t.Errorf("settings.json changed: %s", slRead(t, path(dir, S)))
		}
		if got := slPorcelain(t, dir, S); got != "" {
			t.Errorf("settings.json status = %q, want clean", got)
		}
		slAbsent(t, path(dir, S)+".bak")
		if slCommand(t, path(dir, L)) != "lets statusline" {
			t.Error("local not written")
		}
		slAbsent(t, path(dir, L)+".bak")
		if got := slPorcelain(t, dir, L); got != "?? "+L {
			t.Errorf("local status = %q, want a new untracked file", got)
		}
		if n := slSteps(res, StepWarn, "is not ignored by git"); n != 1 {
			t.Errorf("not-ignored warns = %d, want 1; steps %+v", n, res.Steps)
		}
		if !hasStep(res, StepWarn, slNotIgnored) {
			t.Errorf("not-ignored warn text; steps %+v", res.Steps)
		}
	})

	t.Run("row 5 the local file ignored - no warn", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, S, `{}`)
		giWrite(t, filepath.Join(dir, ".git", "info", "exclude"), L+"\n")
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKLocal) {
			t.Errorf("steps: %+v", res.Steps)
		}
		if n := slSteps(res, StepWarn, "is not ignored by git"); n != 0 {
			t.Errorf("not-ignored warns = %d, want 0", n)
		}
	})

	t.Run("row 5 a number in the local file is kept exactly", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, S, `{}`)
		giWrite(t, path(dir, L), `{"n": 12345678901234567890, "f": 1.10}`)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKLocal) {
			t.Errorf("steps: %+v", res.Steps)
		}
		got := slRead(t, path(dir, L))
		for _, want := range []string{"12345678901234567890", "1.10", "lets statusline"} {
			if !strings.Contains(got, want) {
				t.Errorf("local lost %s:\n%s", want, got)
			}
		}
	})

	t.Run("row 5 tracked settings.json deleted from disk - local written, settings.json not recreated", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, S, `{}`)
		if err := os.Remove(path(dir, S)); err != nil {
			t.Fatal(err)
		}
		before := slPorcelain(t, dir, S)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKLocal) {
			t.Errorf("steps: %+v", res.Steps)
		}
		slAbsent(t, path(dir, S))
		if got := slPorcelain(t, dir, S); got != before || got != " D "+S {
			t.Errorf("settings.json status %q -> %q, want the deletion kept", before, got)
		}
		if slCommand(t, path(dir, L)) != "lets statusline" {
			t.Error("local not written")
		}
	})

	t.Run("row 6 both tracked - warn, nothing written", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, S, `{}`)
		lBody := `{"permissions": {}}`
		slCommit(t, dir, L, lBody)
		res := slInit(t, dir)
		if !hasStep(res, StepWarn, slRow6) {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, L)) != lBody || slRead(t, path(dir, S)) != `{}` {
			t.Error("a tracked file changed")
		}
		for _, rel := range []string{S, L} {
			if got := slPorcelain(t, dir, rel); got != "" {
				t.Errorf("%s status = %q, want clean", rel, got)
			}
		}
	})

	t.Run("row 6 untracked settings.json, tracked local holding a wrapper - warn, nothing written", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, L, slWrapper)
		res := slInit(t, dir)
		if !hasStep(res, StepWarn, slRow6) {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, L)) != slWrapper {
			t.Error("tracked local changed")
		}
		if got := slPorcelain(t, dir, L); got != "" {
			t.Errorf("local status = %q, want clean", got)
		}
		slAbsent(t, path(dir, S))
	})

	t.Run("symlinked local file - warn, link intact", func(t *testing.T) {
		dir := giRepo(t)
		slCommit(t, dir, S, `{}`)
		target := filepath.Join(t.TempDir(), "elsewhere.json")
		giWrite(t, target, `{}`)
		if err := os.Symlink(target, path(dir, L)); err != nil {
			t.Fatal(err)
		}
		res := slInit(t, dir)
		if !hasStep(res, StepWarn, path(dir, L)+" is a symlink - LETS never writes through one; add the statusLine there yourself") {
			t.Errorf("steps: %+v", res.Steps)
		}
		if got, _ := os.Readlink(path(dir, L)); got != target {
			t.Errorf("link now points at %q", got)
		}
		if slRead(t, target) != `{}` {
			t.Error("written through the link")
		}
	})

	t.Run("symlinked .claude - warn, nothing written", func(t *testing.T) {
		dir := giRepo(t)
		real := t.TempDir()
		giWrite(t, filepath.Join(real, "settings.local.json"), slWrapper)
		if err := os.Symlink(real, filepath.Join(dir, ".claude")); err != nil {
			t.Fatal(err)
		}
		res := slInit(t, dir)
		if !hasStep(res, StepWarn, filepath.Join(dir, ".claude")+" is a symlink - LETS never writes through one; add the statusLine there yourself") {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, filepath.Join(real, "settings.local.json")) != slWrapper {
			t.Error("written through the link")
		}
	})

	t.Run("symlinked .claude holding a committed settings.json - warn, nothing written", func(t *testing.T) {
		dir := giRepo(t)
		real := filepath.Join(dir, "shared-claude")
		sBody := `{"permissions": {}}`
		slCommit(t, dir, "shared-claude/settings.json", sBody)
		if err := os.Symlink(real, filepath.Join(dir, ".claude")); err != nil {
			t.Fatal(err)
		}
		before := slPorcelain(t, dir, "shared-claude/settings.json")
		res := slInit(t, dir)
		if !hasStep(res, StepWarn, filepath.Join(dir, ".claude")+" is a symlink - LETS never writes through one; add the statusLine there yourself") {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, filepath.Join(real, "settings.json")) != sBody {
			t.Error("written through the symlinked .claude")
		}
		slAbsent(t, filepath.Join(real, "settings.json.bak"))
		slAbsent(t, filepath.Join(real, "settings.local.json"))
		if got := slPorcelain(t, dir, "shared-claude/settings.json"); got != before {
			t.Errorf("settings.json status %q -> %q", before, got)
		}
	})

	t.Run("malformed local file - warn, nothing written", func(t *testing.T) {
		dir := giRepo(t)
		giWrite(t, path(dir, L), `{nope`)
		res := slInit(t, dir)
		if slSteps(res, StepWarn, ".claude/settings.local.json malformed - skipped: ") != 1 {
			t.Errorf("steps: %+v", res.Steps)
		}
		slAbsent(t, path(dir, S))
	})

	t.Run("malformed settings.json - warn, nothing written", func(t *testing.T) {
		dir := giRepo(t)
		giWrite(t, path(dir, S), `{nope`)
		res := slInit(t, dir)
		if slSteps(res, StepWarn, ".claude/settings.json malformed - skipped: ") != 1 {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, S)) != `{nope` {
			t.Error("settings.json changed")
		}
		slAbsent(t, path(dir, L))
	})

	t.Run("no repository - settings.json written as before", func(t *testing.T) {
		giIsolate(t)
		dir := t.TempDir()
		giWrite(t, path(dir, L), `{}`)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKSettings) {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slCommand(t, path(dir, S)) != "lets statusline" || slRead(t, path(dir, L)) != `{}` {
			t.Error("wrong file written")
		}
	})

	t.Run("unborn repository - probed like any repo", func(t *testing.T) {
		dir := giRepo(t)
		giWrite(t, path(dir, S), `{}`)
		giGit(t, dir, "add", "--", S)
		res := slInit(t, dir)
		if !hasStep(res, StepOK, slOKLocal) {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slRead(t, path(dir, S)) != `{}` {
			t.Error("staged settings.json changed")
		}
		if got := slPorcelain(t, dir, S); got != "A  "+S {
			t.Errorf("settings.json status = %q, want staged add kept", got)
		}
	})

	t.Run("git fails - fail-closed warn, nothing written", func(t *testing.T) {
		giIsolate(t)
		dir := t.TempDir()
		slStubGit(t, "exit 2")
		res := slInit(t, dir)
		if slSteps(res, StepWarn, "could not tell whether git tracks .claude/settings.json (") != 1 {
			t.Errorf("steps: %+v", res.Steps)
		}
		if slSteps(res, StepWarn, ") - statusLine left alone") != 1 {
			t.Errorf("steps: %+v", res.Steps)
		}
		slAbsent(t, path(dir, S))
		slAbsent(t, path(dir, L))
	})

	t.Run("git cannot tell inside a repo - skip, nothing written", func(t *testing.T) {
		dir := t.TempDir()
		// rev-parse answers; every other git call fails.
		slStubGit(t, `if [ "$3" = rev-parse ]; then echo "$2"; exit 0; fi; exit 2`)
		res := slInit(t, dir)
		if slSteps(res, StepWarn, "could not tell whether git tracks .claude/settings.json (") != 1 {
			t.Errorf("steps: %+v", res.Steps)
		}
		slAbsent(t, path(dir, S))
		slAbsent(t, path(dir, L))
	})

	t.Run("git cannot tell whether the local file is tracked - skip, nothing written", func(t *testing.T) {
		dir := t.TempDir()
		// settings.json is tracked; the probe of the local file fails.
		slStubGit(t, `case "$3 $6" in
"rev-parse "*) echo "$2"; exit 0;;
"ls-files .claude/settings.json") echo .claude/settings.json; exit 0;;
esac
exit 2`)
		res := slInit(t, dir)
		if slSteps(res, StepWarn, "could not tell whether git tracks .claude/settings.local.json (") != 1 {
			t.Errorf("steps: %+v", res.Steps)
		}
		slAbsent(t, path(dir, S))
		slAbsent(t, path(dir, L))
	})
}
