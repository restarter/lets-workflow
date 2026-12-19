package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/restarter/lets-workflow/cli/internal/cli"
)

// TestHookPreCompact_SilentNoOp pins the deprecated stub (lets-v59n8): an older
// plugin's hooks.json still runs `lets hook precompact --rules=<path>`, and it
// must exit 0 and print nothing - with the flag, without it, and with the
// PreCompact payload on stdin.
func TestHookPreCompact_SilentNoOp(t *testing.T) {
	for _, args := range [][]string{
		{"hook", "precompact", "--rules=/nonexistent/lets-rules.md"},
		{"hook", "precompact"},
	} {
		root := cli.NewRootCmd()
		root.SetArgs(args)
		root.SetIn(strings.NewReader(`{"hook_event_name":"PreCompact","trigger":"manual","custom_instructions":null}`))
		var out, errOut bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&errOut)
		if err := root.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if out.Len() != 0 || errOut.Len() != 0 {
			t.Errorf("%v: want no output, got stdout %q stderr %q", args, out.String(), errOut.String())
		}
	}
}

// hooksConfig is the shape of plugins/lets/hooks/hooks.json the tests read.
type hooksConfig struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

func loadHooksJSON(t *testing.T) hooksConfig {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "plugins", "lets", "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg hooksConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func sessionStartCommand(t *testing.T) string {
	t.Helper()
	cfg := loadHooksJSON(t)
	if len(cfg.Hooks["SessionStart"]) != 1 || len(cfg.Hooks["SessionStart"][0].Hooks) != 1 {
		t.Fatalf("hooks.json must wire one SessionStart command, got %v", cfg.Hooks)
	}
	return cfg.Hooks["SessionStart"][0].Hooks[0].Command
}

// TestHooksJSON_SessionStartOnly pins the plugin side of lets-v59n8: the plugin
// wires SessionStart (every source, compact included) and no PreCompact hook.
func TestHooksJSON_SessionStartOnly(t *testing.T) {
	cfg := loadHooksJSON(t)
	if len(cfg.Hooks) != 1 || len(cfg.Hooks["SessionStart"]) != 1 {
		t.Fatalf("hooks.json must wire SessionStart only, got events %v", cfg.Hooks)
	}
	ss := cfg.Hooks["SessionStart"][0]
	if ss.Matcher != "startup|resume|clear|compact" {
		t.Errorf("SessionStart matcher = %q, want startup|resume|clear|compact", ss.Matcher)
	}
	const want = `lets hook session-start --rules="${CLAUDE_PLUGIN_ROOT}/rules/lets-rules.md"`
	if len(ss.Hooks) != 1 || ss.Hooks[0].Type != "command" || ss.Hooks[0].Command != want {
		t.Errorf("SessionStart must run one command hook %q, got %+v", want, ss.Hooks)
	}
}

// TestHooksJSON_PluginRootWithSpace runs the real SessionStart command through
// sh with a plugin root that contains a space (Orca profiles live under
// "~/Library/Application Support/..."), under both ways Claude Code may hand
// the placeholder to the shell: as the exported CLAUDE_PLUGIN_ROOT variable,
// and as literal text substituted into the string. Either way `lets` must get
// exactly one --rules= argument that keeps the space (lets-08bul).
// Residual, out of scope: under literal substitution a root containing `"` or
// `$` would still break the quoting.
func TestHooksJSON_PluginRootWithSpace(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not found")
	}
	cmdStr := sessionStartCommand(t)
	root := filepath.Join(t.TempDir(), "Application Support", "lets")
	bin := t.TempDir()
	stub := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done\n"
	if err := os.WriteFile(filepath.Join(bin, "lets"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	wantArgs := []string{"hook", "session-start", "--rules=" + root + "/rules/lets-rules.md"}

	run := func(command string, env []string) []string {
		t.Helper()
		c := exec.Command("sh", "-c", command)
		c.Env = env
		out, err := c.Output()
		if err != nil {
			t.Fatalf("sh -c %q: %v", command, err)
		}
		return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	}
	base := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")}

	env := run(cmdStr, append(base, "CLAUDE_PLUGIN_ROOT="+root))
	if !reflect.DeepEqual(env, wantArgs) {
		t.Errorf("env reading: lets got %q, want %q", env, wantArgs)
	}
	lit := run(strings.ReplaceAll(cmdStr, "${CLAUDE_PLUGIN_ROOT}", root), base)
	if !reflect.DeepEqual(lit, wantArgs) {
		t.Errorf("literal reading: lets got %q, want %q", lit, wantArgs)
	}
	// Control: the old unquoted command splits, so this test fails on the bug.
	old := "lets hook session-start --rules=${CLAUDE_PLUGIN_ROOT}/rules/lets-rules.md"
	if got := run(old, append(base, "CLAUDE_PLUGIN_ROOT="+root)); len(got) == len(wantArgs) {
		t.Errorf("control: the unquoted command no longer splits (%q) - the test proves nothing", got)
	}
}
