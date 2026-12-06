package initcmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// init.md relays restart_hint verbatim in its three envelopes: present and non-empty
// (print), present and "" (nothing), absent (an older binary - the legacy scan and
// its own wording, kept for that case only). The Go side of the first two is
// TestRun_RestartHint.
func TestInitMD_RestartHintRelay(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "plugins", "lets", "commands", "init.md"))
	if err != nil {
		t.Fatal(err)
	}
	md := string(data)
	i := strings.Index(md, "**Restart hint**")
	j := strings.Index(md, "If `ok: false`")
	if i < 0 || j < i {
		t.Fatalf("init.md: no Restart hint section before the ok:false line")
	}
	sec := md[i:j]
	for _, want := range []string{
		"top-level `restart_hint`",
		"present and non-empty → print it verbatim",
		"present and `\"\"` → no hint",
		"absent (an older binary under this plugin) → the legacy scan, kept only for this case",
		"`statusLine ->`, `.claude/rules/lets-rules.md installed`, `.claude/rules/lets-rules.md updated`",
		"⚠️  Restart Claude Code to apply statusline + rules changes — run `/exit`, then reopen Claude Code in this directory.",
	} {
		if !strings.Contains(sec, want) {
			t.Errorf("init.md Restart hint misses %q", want)
		}
	}
}
