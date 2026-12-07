package initcmd

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
)

// MigrateStatuslineSh deletes .lets/statusline.sh if it's our shim or legacy
// bash. Leaves foreign scripts alone with a notice. Returns human-readable
// action description ("" if nothing done).
func MigrateStatuslineSh(projectRoot string) (string, error) {
	path := filepath.Join(projectRoot, ".lets", "statusline.sh")
	state := detectStatuslineSh(path)
	switch state {
	case StatuslineAbsent:
		return "", nil
	case StatuslineCurrentShim, StatuslineLegacyBash:
		if err := os.Remove(path); err != nil {
			return "", err
		}
		return ".lets/statusline.sh removed (managed by lets binary now)", nil
	case StatuslineForeign:
		return ".lets/statusline.sh appears customized - left alone, please review", nil
	}
	return "", nil
}

// MigrateYamlToEnv reads legacy .lets/config.yaml, writes .lets/.env, deletes
// the yaml. Also handles the orphan case where both .env and yaml coexist
// (mixed-state cleanup): yaml deleted, .env left as-is.
//
// Return contract:
//   - msg!="", did=true, err=nil → migration ran (StepMigrate by caller)
//   - msg!="", did=false, err=nil → soft warning surfaced to caller (e.g. yaml
//     present but unreadable due to permissions); rendered as StepWarn
//   - msg=="", did=false, err=nil → no-op (yaml absent)
//   - err!=nil → hard failure (parse/write/remove error); caller aborts
func MigrateYamlToEnv(projectRoot string) (string, bool, error) {
	yamlPath := filepath.Join(projectRoot, ".lets", "config.yaml")
	envPath := filepath.Join(projectRoot, ".lets", ".env")

	if _, err := os.Stat(yamlPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}

	if _, err := os.Stat(envPath); err == nil {
		// Orphan yaml lying alongside fresh .env - remove it. .env is
		// authoritative; yaml is a leftover from a partial earlier state.
		if err := os.Remove(yamlPath); err != nil {
			return "", false, err
		}
		// did=true so the caller renders this as StepMigrate (a migration-
		// related action, even if not a strict yaml→env conversion).
		return "removed legacy .lets/config.yaml (superseded by existing .env)", true, nil
	}

	yamlData, err := os.ReadFile(yamlPath)
	if err != nil {
		// File exists but unreadable (permissions, IO). Surface as warn so
		// the user knows their legacy config wasn't migrated silently.
		return fmt.Sprintf(".lets/config.yaml present but unreadable (%v) - migration skipped", err), false, nil
	}
	prefs, err := parseLegacyYaml(yamlData)
	if err != nil {
		return "", false, fmt.Errorf("legacy yaml parse: %w", err)
	}
	envBytes := renderEnv(prefs)
	if err := os.MkdirAll(filepath.Dir(envPath), 0o755); err != nil {
		return "", false, err
	}
	if err := AtomicWriteBytes(envPath, envBytes, 0o644); err != nil {
		return "", false, err
	}
	if err := os.Remove(yamlPath); err != nil {
		return "", false, err
	}
	return ".lets/config.yaml -> .lets/.env (yaml deleted)", true, nil
}

var (
	yamlLanguageRe    = regexp.MustCompile(`(?m)^language:\s*(\S+?)\s*(?:#.*)?$`)
	yamlMergeBranchRe = regexp.MustCompile(`(?m)^merge-branch:\s*(\S+?)\s*(?:#.*)?$`)
	yamlGithubRe      = regexp.MustCompile(`(?m)^github:\s*(\S+?)\s*(?:#.*)?$`)
)

// parseLegacyYaml parses the 3-key legacy yaml format. Returns Prefs with
// defaults applied for missing keys. Refuses block scalars (`|` literal,
// `>` folded) on any tracked key - they're not in the legacy format and
// would let attacker-controlled content sneak in newlines that break the
// per-line regex contract.
//
// Tolerates:
//   - UTF-8 BOM at file start
//   - CRLF line endings (normalized to LF before regex)
//   - Inline `# comment` after the value (stripped, then trimmed)
//   - Surrounding single/double quotes around the value
func parseLegacyYaml(data []byte) (Prefs, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	body := string(data)

	for _, key := range []string{"language", "merge-branch", "github"} {
		if strings.Contains(body, key+": |") || strings.Contains(body, key+": >") {
			return Prefs{}, fmt.Errorf("block scalar (|/>) not supported in legacy yaml key %q", key)
		}
	}

	p := Prefs{Language: "English", MergeBranch: "main", PRFlow: "local", Tracker: "beads"}

	// Sanitize: each captured value must be safe.
	allowedRe := regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

	if m := yamlLanguageRe.FindStringSubmatch(body); m != nil {
		v := strings.Trim(m[1], `"'`)
		if allowedRe.MatchString(v) {
			p.Language = v
		}
	}
	if m := yamlMergeBranchRe.FindStringSubmatch(body); m != nil {
		v := strings.Trim(m[1], `"'`)
		if allowedRe.MatchString(v) {
			p.MergeBranch = v
		}
	}
	if m := yamlGithubRe.FindStringSubmatch(body); m != nil {
		v := strings.ToLower(strings.Trim(m[1], `"'`))
		switch v {
		case "true", "yes", "1", "github":
			p.PRFlow = "github"
		case "bitbucket":
			p.PRFlow = "bitbucket"
		case "false", "no", "0", "local":
			p.PRFlow = "local"
		}
	}
	return p, nil
}

// GitignoreResult is what EnsureGitignore did.
type GitignoreResult struct {
	Added            []string // lines appended, in request order
	Tracked          []string // requested entries git tracks: never added
	GitignoreTracked bool     // .gitignore itself is tracked (asked only when Added is non-empty)
}

// Summary is the one-line step text for r: what was added, or that git
// already ignores every entry.
func (r GitignoreResult) Summary() string {
	if len(r.Added) == 0 {
		return ".gitignore: entries already ignored by git"
	}
	return ".gitignore: added " + strings.Join(r.Added, ", ")
}

// Warnings are r's warn-step texts: one per tracked entry (never added), and one
// when lines were added to a .gitignore that git tracks.
func (r GitignoreResult) Warnings() []string {
	var w []string
	for _, e := range r.Tracked {
		msg := e + " is tracked by git - not added to .gitignore"
		if e == ".mcp.json" {
			msg += " (it can hold a tracker token: keep secrets out of it)"
		}
		w = append(w, msg)
	}
	if len(r.Added) > 0 && r.GitignoreTracked {
		w = append(w, ".gitignore changed (added "+strings.Join(r.Added, ", ")+") - git tracks it: commit it")
	}
	return w
}

// gitProbeTimeout bounds each git call EnsureGitignore makes.
const gitProbeTimeout = 2 * time.Second

// EnsureGitignore appends to .gitignore the entries git does not already ignore.
// An entry is present when git ignores its path (gitutil.Ignored); an entry whose
// path git tracks (gitutil.Tracked) is never added. Git is authoritative when it
// answers: an exact line negated later (`x` then `!x`) is not "present". When git
// cannot answer (not a repo, git missing, timeout) the old line check decides for
// that entry - a non-comment line equal to it is present - and nothing is
// reported tracked: never a failed init. Ensures a trailing newline before append.
// Idempotent.
//
// Concurrency-safe: takes an exclusive flock on .lets/locks/gitignore.lock for
// the duration of read-modify-write. After write, re-reads the file and
// verifies every added line is present — protects against silent corruption
// on NFS/SMB-mounted .git where flock may degrade to no-op.
//
// The line check skips blank lines and `#` comment lines so we don't
// accidentally treat a line like "# .lets/" (commented out) as a real entry
// that satisfies the requirement.
//
// NOTE: any future writer of root .gitignore MUST go through this helper
// to avoid concurrent-write corruption.
func EnsureGitignore(ctx context.Context, projectRoot string, entries []string) (GitignoreResult, error) {
	var r GitignoreResult
	// 1. Acquire exclusive flock (no-op on Windows; see flock_windows.go).
	lockDir := filepath.Join(projectRoot, ".lets", "locks")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		return r, fmt.Errorf("create lock dir: %w", err)
	}
	lockPath := filepath.Join(lockDir, "gitignore.lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return r, fmt.Errorf("open lock: %w", err)
	}
	defer func() { _ = lock.Close() }()
	if err := fsutil.LockFile(lock); err != nil {
		return r, fmt.Errorf("flock: %w", err)
	}
	defer func() { _ = fsutil.UnlockFile(lock) }()

	// 2. Read-modify-write.
	path := filepath.Join(projectRoot, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return r, err
	}
	existing := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		existing[line] = true
	}
	for _, entry := range entries {
		tracked, ignored, gitOK := gitignoreProbe(ctx, projectRoot, entry)
		switch {
		case !gitOK:
			if !existing[entry] {
				r.Added = append(r.Added, entry)
			}
		case tracked:
			r.Tracked = append(r.Tracked, entry)
		case !ignored:
			r.Added = append(r.Added, entry)
		}
	}
	if len(r.Added) == 0 {
		return r, nil
	}
	var buf []byte
	buf = append(buf, data...)
	if len(buf) > 0 && buf[len(buf)-1] != '\n' {
		buf = append(buf, '\n')
	}
	for _, e := range r.Added {
		buf = append(buf, []byte(e+"\n")...)
	}
	if err := AtomicWriteBytes(path, buf, 0o644); err != nil {
		return r, err
	}
	tctx, cancel := context.WithTimeout(ctx, gitProbeTimeout)
	r.GitignoreTracked, _ = gitutil.Tracked(tctx, projectRoot, ".gitignore") // an error only loses the nudge
	cancel()

	// 3. Read-after-write integrity check. Detects NFS/SMB flock degradation
	// or concurrent overwrite by an external (non-EnsureGitignore) writer.
	after, err := os.ReadFile(path)
	if err != nil {
		return r, fmt.Errorf("read-after-write: %w", err)
	}
	afterSet := map[string]bool{}
	s2 := bufio.NewScanner(strings.NewReader(string(after)))
	for s2.Scan() {
		line := strings.TrimSpace(s2.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		afterSet[line] = true
	}
	for _, e := range r.Added {
		if !afterSet[e] {
			return r, fmt.Errorf("gitignore concurrent-modification: entry %q missing after write; manually inspect .gitignore", e)
		}
	}
	return r, nil
}

// gitignoreProbe asks git whether it tracks entry's path and, if not, whether it
// ignores it. "Tracked" applies to a FILE entry only: a directory entry (`x/`)
// skips the tracked check, and an entry without a trailing slash is tracked only
// when git's index holds exactly that path - a directory `x` that merely contains
// a tracked file is not (lets-ga2s4 F1). A directory entry is probed through a
// child path, so a dir-only pattern matches even before the directory exists.
// gitOK is false when a git call fails - the caller then falls back to the line
// check.
func gitignoreProbe(ctx context.Context, root, entry string) (tracked, ignored, gitOK bool) {
	dirEntry := strings.HasSuffix(entry, "/")
	if !dirEntry {
		tctx, cancel := context.WithTimeout(ctx, gitProbeTimeout)
		exact, err := trackedExactly(tctx, root, entry)
		cancel()
		if err != nil {
			return false, false, false
		}
		if exact {
			return true, false, true
		}
	}
	probe := entry
	if dirEntry {
		probe = strings.TrimSuffix(entry, "/") + "/.lets-ignore-probe"
	}
	ictx, cancel := context.WithTimeout(ctx, gitProbeTimeout)
	ignored, err := gitutil.Ignored(ictx, root, probe)
	cancel()
	if err != nil {
		return false, false, false
	}
	return false, ignored, true
}

// trackedExactly reports whether git's index holds exactly the file rel (not
// merely a file under a directory rel). Any git failure is an error.
func trackedExactly(ctx context.Context, root, rel string) (bool, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", root, "-c", "core.quotePath=false", "ls-files", "--cached", "--", rel).Output()
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if line == rel {
			return true, nil
		}
	}
	return false, nil
}
