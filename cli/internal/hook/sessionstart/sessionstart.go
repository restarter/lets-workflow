// Package sessionstart implements the SessionStart hook output:
// it writes the LETS Config block (and an optional drift notice) to the
// provided writer. Workflow rules themselves live in the project's
// .claude/rules/lets-rules.md (uncapped Claude Code project-instructions
// channel) - they are NOT emitted by the hook (Phase 4b: lets-q9bx7 fix for
// the 10K hook output cap that silently truncated the 17KB rules-context.md).
//
// Per-key usage docs (the "Local Config" explainer) are embedded from
// local_config_explainer.md and emitted right after the values block, so
// the values arrive self-documenting and the explainer survives compaction
// the same way the values do (lets-q9bx7 scope extension 2026-05-10).
//
// This package owns no I/O policy: callers supply the (plugin) rules file
// path - used for drift comparison vs the installed rules - the project root,
// the user home dir (user-scope rules presence + ~/.lets/.env defaults; lets-wug9k),
// and the output writer. Detection helpers (DetectProjectRoot) are exposed
// for cobra wiring.
package sessionstart

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/drift"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/letsconfig"
	"github.com/restarter/lets-workflow/cli/internal/rulescache"
	"github.com/restarter/lets-workflow/cli/internal/rulesdrift"
)

//go:embed local_config_explainer.md
var localConfigExplainer string

// Run writes the SessionStart hook output to w:
//  1. Optional ## LETS Notice block (project rules drift, see rulesNotice,
//     followed by every non-empty extraNotices entry - the cli layer's self-heal
//     and global rules cache sync)
//  2. Blank line
//  3. ## LETS Config block (LETS_PROJECT_ROOT + whitelisted keys from the
//     merged project-over-user env, see mergedEnv)
//  4. Blank line
//  5. ### About these values explainer (embedded from local_config_explainer.md)
//  6. A closing response-language line for a plain non-English LETS_LANGUAGE (languageLine; lets-xtugk) - always the last line
//
// rulesPath is the plugin's rules/lets-rules.md (for version compare against
// the installed project copy).
//
// homeDir is the user's home directory for user-scope lookups
// (~/.claude/rules/lets-rules.md presence, ~/.lets/.env config defaults);
// empty string = "no user scope" (resolution failed or tests opting out) and
// degrades to the project-only behavior.
//
// projectRoot empty -> only a non-empty Notice (the global rules cache);
// nothing else.
//
// extraNotices are messages another layer needs surfaced in the same Notice block
// (the SessionStart self-heal's adopt outcome, the global rules cache sync);
// tests pass nil.
func Run(w io.Writer, rulesPath, projectRoot, homeDir string, extraNotices []string) error {
	if projectRoot == "" {
		return writeNotice(w, extraNotices)
	}

	// Compute the merged env BEFORE the notice so driftCheck can read the
	// resolved LETS_RULES_SCOPE. Output order is unchanged - the notice is still
	// emitted first, the Config block second.
	env := letsconfig.ResolvedEnv(projectRoot, homeDir, func(r string) string { return gitutil.DefaultBranch(r, time.Second) })

	notices := append(rulesNotice(rulesPath, projectRoot, homeDir, env), gatesNotice(letsconfig.MergedEnv(projectRoot, homeDir)["LETS_GATES"]))
	if err := writeNotice(w, append(notices, extraNotices...)); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(w, "## LETS Config"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "LETS_PROJECT_ROOT=%s\n", projectRoot); err != nil {
		return err
	}
	for _, key := range letsconfig.Names() {
		// An invalid LETS_LAUNCH_MODE is dropped like an unknown key: it is treated
		// as default and the model must never read a hand-edited value as a mode
		// (lets-gbfpd; `lets worktree info` names it, launch_mode.valid=false).
		if key == "LETS_LAUNCH_MODE" && !letsconfig.ValidLaunchMode(env[key]) {
			continue
		}
		if val := env[key]; val != "" {
			if _, err := fmt.Fprintf(w, "%s=%s\n", key, val); err != nil {
				return err
			}
		}
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	if _, err := fmt.Fprint(w, localConfigExplainer); err != nil {
		return err
	}
	if line := languageLine(env["LETS_LANGUAGE"]); line != "" {
		if _, err := fmt.Fprintf(w, "\n%s\n", line); err != nil {
			return err
		}
	}
	return nil
}

// languageNameMax caps the LETS_LANGUAGE name the closing line quotes.
const languageNameMax = 40

// languageLine returns the closing response-language line for a plain,
// non-English LETS_LANGUAGE, or "" (lets-xtugk). It is the LAST line of the
// body on every source: after a compaction the summary, the tool output and the
// explainer above are English, and recency decides the next reply's language.
// The wording keeps the rules' order - the user's own language wins. A value
// that is not a plain name gets no line: it is file text, and this line is an
// imperative.
func languageLine(lang string) string {
	lang = strings.TrimSpace(lang)
	if lang == "" || len(lang) > languageNameMax || strings.EqualFold(lang, "English") || !isPlainLanguageName(lang) {
		return ""
	}
	return fmt.Sprintf("Respond in %s (LETS_LANGUAGE) unless the user writes in another language - slash commands, tool output and a compaction summary are not the user's language.", lang)
}

// isPlainLanguageName reports whether s is ASCII letters, with spaces and
// hyphens allowed after the first character.
func isPlainLanguageName(s string) bool {
	for i, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		case (r == ' ' || r == '-') && i > 0:
		default:
			return false
		}
	}
	return true
}

// writeNotice writes the ## LETS Notice block for every non-empty msg; nothing
// when all are empty. The trailing surface-this line is hook-only (it tells the
// orchestrator to relay the notice even when a big slash command like
// /lets:start is running); it is NOT part of drift.Message, so `lets init
// --json` output stays clean.
func writeNotice(w io.Writer, msgs []string) error {
	var keep []string
	for _, m := range msgs {
		if m != "" {
			keep = append(keep, m)
		}
	}
	if len(keep) == 0 {
		return nil
	}
	notice := "## LETS Notice\n\n" + strings.Join(keep, "\n\n") + "\n\n→ Surface this to the user once, in one line at the start of your next response, then continue - do not skip it."
	if _, err := fmt.Fprintln(w, notice); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w)
	return err
}

// gatesNoticeMaxQuoted caps the raw LETS_GATES value quoted in the Notice: it
// is file text injected into model context.
const gatesNoticeMaxQuoted = 40

// gatesNotice returns the Notice for a LETS_GATES value that is not a level, or
// "" for an empty or valid one. raw is the MergedEnv value (ResolvedEnv has
// already normalized it to standard, which is what applies).
func gatesNotice(raw string) string {
	if raw == "" || letsconfig.ValidGates(raw) {
		return ""
	}
	if len(raw) > gatesNoticeMaxQuoted {
		raw = raw[:gatesNoticeMaxQuoted]
	}
	return fmt.Sprintf("LETS_GATES=%q is not a level (strict | standard | minimal) - standard applies. Fix .lets/.env (or ~/.lets/.env) or run /lets:init.", raw)
}

// rulesNotice is the rules-drift part of the Notice (lets-5whww). In a linked
// worktree ONE line covers lets-rules.md and the tracker adapter, naming the fix
// that works there - /lets:update does not write a worktree's rules. In the main
// checkout lets-rules.md keeps drift.Message (driftCheck) and a lagging shipped
// adapter gets its own line.
func rulesNotice(pluginRulesPath, projectRoot, homeDir string, env map[string]string) []string {
	o := rulesdrift.Options{
		CheckoutRoot: projectRoot,
		Scope:        env["LETS_RULES_SCOPE"],
		// The project layer only, as /lets:update reads it: a user-level
		// LETS_TRACKER names no adapter this project installs.
		Tracker: letsconfig.MergedEnv(projectRoot, "")["LETS_TRACKER"],
		HomeDir: homeDir,
	}
	if pluginRulesPath != "" { // an empty --rules must not read ./rules from the cwd
		o.PluginRoot = filepath.Dir(filepath.Dir(pluginRulesPath))
	}
	if main, ok := gitutil.LinkedWorktreeMain(projectRoot); ok {
		o.MainRoot = main
		return []string{rulesdrift.WorktreeMessage(rulesdrift.Check(o), env["LETS_MERGE_BRANCH"])}
	}
	out := []string{driftCheck(pluginRulesPath, projectRoot, homeDir, o.Scope)}
	for _, f := range rulesdrift.Check(o) {
		if f.IsAdapter() {
			out = append(out, rulesdrift.AdapterMessage(f))
		}
	}
	return out
}

// driftCheck returns the project rules drift message. The global
// ~/.claude/rules copy is not drift-checked here: rulescache owns it and
// reports through its own Notice (lets-tg008).
func driftCheck(pluginRulesPath, projectRoot, homeDir, rulesScope string) string {
	r := drift.Check(pluginRulesPath, filepath.Join(projectRoot, ".claude", "rules", "lets-rules.md"))
	if r.State == drift.StateMissing && homeDir != "" {
		if _, err := os.Stat(rulescache.DstPath(homeDir)); err == nil || rulesScope == "user" {
			return "" // user scope covers this project; the cache sync speaks for that file
		}
	}
	return drift.Message(r)
}

// DetectProjectRoot returns the git toplevel for the current working
// directory, or empty string if git is unavailable or cwd is not in a repo.
//
// Bash parity (matches old session-start.sh `git rev-parse --show-toplevel
// 2>/dev/null` semantics): no os.Getwd() fallback. Empty result triggers
// Run() to emit no Config (only a non-empty Notice), which is the correct
// behavior for "user opened Claude Code outside any project" - downstream
// commands assume the value is a real project root and would otherwise mutate
// the user's $HOME or cwd.
//
// 2-second timeout because the hook fires on every SessionStart and a
// hanging git would noticeably delay Claude Code startup.
func DetectProjectRoot() string {
	return gitutil.ProjectRoot("", 2*time.Second)
}
