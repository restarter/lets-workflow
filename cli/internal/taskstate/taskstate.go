// Package taskstate is the ONE owner of the per-branch task-state file
// `.lets/sessions/.task-<branch-slug>` (fields `task:` / `start:` / `session:` /
// `origin:` / `orc:` / `park:` / `park_team:` / `session_proof:` - the last written
// only by Go - plus the repeatable `orchestrator:` lines of the merge-branch file).
// Every Go writer goes through MergeWrite and every markdown
// writer through `lets worktree task-state`, so a writer only ever changes the keys
// it owns and keeps every other line - including lines a newer LETS added.
//
// Leaf package: standard library plus the fsutil, gitutil, peername, taskid and
// teamfile leaves.
package taskstate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/peername"
	"github.com/restarter/lets-workflow/cli/internal/taskid"
	"github.com/restarter/lets-workflow/cli/internal/teamfile"
)

// Keys is the canonical order of the known single-valued keys; new keys are appended
// in it. The repeatable OrchestratorKey is not one of them.
var Keys = []string{"task", "start", "session", "origin", "orc", "park", "park_team", "session_proof"}

// OrchestratorKey is the one repeatable key: an `orchestrator:` line per recorded
// orchestrator name, written only on the merge-branch file.
const OrchestratorKey = "orchestrator"

var (
	// ErrInvalidValue: a value in WriteOpts.Set failed validation; nothing was written.
	ErrInvalidValue = errors.New("invalid task-state value")
	// ErrEmptySlug: detached HEAD (no branch) has no task-state file.
	ErrEmptySlug = errors.New("empty branch slug")
	// ErrLockBusy: the deadline passed while another writer held the lock.
	ErrLockBusy = fsutil.ErrLockBusy
)

var (
	shaRe     = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	sessionRe = regexp.MustCompile(`^[0-9a-f]{7,64} [0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// session_proof: <sid> <pid> <started-ms> - the registry pid and startedAt (Unix ms,
	// 13 digits) of the process that held sid when Go wrote the session: line.
	proofRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12} [1-9][0-9]{0,9} [1-9][0-9]{12}$`)
)

// Slug maps a branch to the file key. An empty (detached) branch has no file.
func Slug(branch string) (string, bool) {
	if branch == "" {
		return "", false
	}
	return strings.ReplaceAll(branch, "/", "-"), true
}

// State is the parsed file. Other holds unknown lines verbatim.
type State struct {
	Task, Start, Session, Origin, Orc string
	// Park is the sha of the `wip(<id>): park` commit `lets worktree switch --park`
	// made on this branch; ParkTeam is the standing team that parked it.
	Park, ParkTeam string
	// SessionProof is the raw session_proof: value (ParseProof / StoredProof read it).
	SessionProof string
	// OrchestratorLines are the values of the `orchestrator:` lines in file order,
	// raw - a line that does not parse is kept here (and on disk) and skipped by
	// Orchestrators.
	OrchestratorLines []string
	Other             []string
}

func (s *State) set(key, value string) {
	switch key {
	case "task":
		s.Task = value
	case "start":
		s.Start = value
	case "session":
		s.Session = value
	case "origin":
		s.Origin = value
	case "orc":
		s.Orc = value
	case "park":
		s.Park = value
	case "park_team":
		s.ParkTeam = value
	case "session_proof":
		s.SessionProof = value
	}
}

// Path returns the task-state file path for slug under letsDir (<root>/.lets).
func Path(letsDir, slug string) string {
	return filepath.Join(letsDir, "sessions", ".task-"+fileKey(letsDir, slug))
}

func lockPath(letsDir, slug string) string {
	return filepath.Join(letsDir, "locks", "task-"+fileKey(letsDir, slug)+".lock")
}

// fileKey is the task-state key of slug in letsDir (lets-pvqlo). A store owned by
// the caller's repository - letsDir a real directory, or a symlink into the caller's
// own main checkout (a linked worktree) - keeps the plain slug, so every
// single-repository file is unchanged. A store another repository owns (a symlinked
// .lets) prefixes the caller's repository key: `<repokey>~<slug>`; `~` is not legal
// in a git ref, so it never occurs in a slug. Fork-free.
func fileKey(letsDir, slug string) string {
	fi, err := os.Lstat(letsDir)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return slug
	}
	target, err := filepath.EvalSymlinks(letsDir)
	if err != nil {
		return slug
	}
	owner := filepath.Dir(target)
	caller, ok := gitutil.MainCheckoutOf(filepath.Dir(letsDir))
	if !ok || fsutil.SameDir(caller, owner) {
		return slug
	}
	return RepoKey(caller) + "~" + slug
}

// RepoKey names a repository in a shared store: its main checkout's basename
// ([a-z0-9-]) and 8 hex of the resolved path.
func RepoKey(main string) string {
	if r, err := filepath.EvalSymlinks(main); err == nil {
		main = r
	}
	sum := sha256.Sum256([]byte(main))
	var b strings.Builder
	for _, c := range strings.ToLower(filepath.Base(main)) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String() + "-" + hex.EncodeToString(sum[:4])
}

// splitLine returns the known key and value of a `key: value` line.
func splitLine(line string) (key, value string, known bool) {
	for _, k := range Keys {
		if v, ok := strings.CutPrefix(line, k+": "); ok {
			return k, strings.TrimSpace(v), true
		}
	}
	return "", "", false
}

// orchestratorLine returns the value of an `orchestrator: <value>` line.
func orchestratorLine(line string) (string, bool) {
	v, ok := strings.CutPrefix(line, OrchestratorKey+": ")
	return strings.TrimSpace(v), ok
}

func parse(content string) State {
	var s State
	seen := map[string]bool{}
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if v, ok := orchestratorLine(line); ok {
			s.OrchestratorLines = append(s.OrchestratorLines, v)
			continue
		}
		if k, v, ok := splitLine(line); ok {
			if !seen[k] {
				s.set(k, v)
				seen[k] = true
			}
			continue
		}
		s.Other = append(s.Other, line)
	}
	return s
}

// Read parses the file for slug. A missing file is os.ErrNotExist.
func Read(letsDir, slug string) (State, error) {
	if slug == "" {
		return State{}, ErrEmptySlug
	}
	data, err := os.ReadFile(Path(letsDir, slug))
	if err != nil {
		return State{}, err
	}
	return parse(string(data)), nil
}

// WriteOpts configures MergeWrite.
type WriteOpts struct {
	Set      map[string]string // only these keys change; an empty value deletes the key
	Create   bool              // false: a missing file is left missing (refresh-if-exists)
	Deadline time.Time         // zero: block; else TryLockFile until the deadline
	// Derive runs under the lock with the state MergeWrite just read (exists=false for
	// a missing file) and returns more keys to change, merged over Set. A writer whose
	// update depends on the current task - a conflict check, a start: kept for the same
	// task - decides here, on what it will overwrite, never on an earlier Read. A
	// non-nil error writes nothing and is returned as is.
	Derive func(cur State, exists bool) (map[string]string, error)
	// PatchOrchestrator creates the `orchestrator:` line of its name, or merges only
	// its non-nil fields into the recorded one, keeping every other line.
	PatchOrchestrator *OrchestratorPatch
	// ClearOrchestrator removes the `orchestrator:` line(s) of this name.
	ClearOrchestrator string
}

// Orchestrator is one `orchestrator:` line of the merge-branch task-state:
// "orchestrator: <name>[ scope=<part>][ standing=on|off]". Several lines, one per
// name; the merge-write replaces a line by name and keeps every other line.
type Orchestrator struct {
	Name     string // peername.Valid
	Scope    string // optional, peername-grammar words
	Standing string // "" (never granted or refused - treated as off), "on", "off"
}

// OrchestratorPatch updates ONE record: a nil field is left as recorded, so
// re-running --main or changing the scope never touches the grant, and a
// standing toggle never erases the scope (Codex r4). A non-nil empty Scope removes
// the scope.
type OrchestratorPatch struct {
	Name     string
	Scope    *string
	Standing *string // "on" | "off"
}

// validStanding reports whether v is a recordable standing value.
func validStanding(v string) bool { return v == "on" || v == "off" }

// parseOrchestrator parses the value of one `orchestrator:` line. A name and a scope
// are peername words (no `=`), so the name is every word before the first
// `key=value` word, and a scope runs until the next `key=value` word.
func parseOrchestrator(value string) (Orchestrator, bool) {
	words := strings.Split(value, " ")
	i := 0
	for i < len(words) && !strings.Contains(words[i], "=") {
		i++
	}
	o := Orchestrator{Name: strings.Join(words[:i], " ")}
	if !peername.Valid(o.Name) {
		return Orchestrator{}, false
	}
	seen := map[string]bool{}
	key := ""
	var scope []string
	for _, w := range words[i:] {
		k, v, isKV := strings.Cut(w, "=")
		if !isKV {
			if key != "scope" {
				return Orchestrator{}, false
			}
			scope = append(scope, w)
			continue
		}
		if seen[k] {
			return Orchestrator{}, false
		}
		seen[k], key = true, k
		switch k {
		case "scope":
			scope = []string{v}
		case "standing":
			if !validStanding(v) {
				return Orchestrator{}, false
			}
			o.Standing = v
		default:
			return Orchestrator{}, false
		}
	}
	if seen["scope"] {
		o.Scope = strings.Join(scope, " ")
		if !peername.Valid(o.Scope) {
			return Orchestrator{}, false
		}
	}
	return o, true
}

// format renders o as the value of its `orchestrator:` line.
func (o Orchestrator) format() string {
	v := o.Name
	if o.Scope != "" {
		v += " scope=" + o.Scope
	}
	if o.Standing != "" {
		v += " standing=" + o.Standing
	}
	return v
}

// apply merges the patch's non-nil fields into o.
func (p *OrchestratorPatch) apply(o Orchestrator) Orchestrator {
	o.Name = p.Name
	if p.Scope != nil {
		o.Scope = *p.Scope
	}
	if p.Standing != nil {
		o.Standing = *p.Standing
	}
	return o
}

// Orchestrators returns the recorded lines of st, in file order; a line that does
// not parse is skipped and named in the second return.
func Orchestrators(st State) ([]Orchestrator, []string) {
	var out []Orchestrator
	var bad []string
	for _, v := range st.OrchestratorLines {
		if o, ok := parseOrchestrator(v); ok {
			out = append(out, o)
		} else {
			bad = append(bad, v)
		}
	}
	return out, bad
}

// validateOrchestratorOps checks the orchestrator fields of o before any lock.
func validateOrchestratorOps(o WriteOpts) error {
	if p := o.PatchOrchestrator; p != nil {
		if !peername.Valid(p.Name) {
			return fmt.Errorf("%w: orchestrator %q", ErrInvalidValue, p.Name)
		}
		if p.Scope != nil && *p.Scope != "" && !peername.Valid(*p.Scope) {
			return fmt.Errorf("%w: orchestrator scope %q", ErrInvalidValue, *p.Scope)
		}
		if p.Standing != nil && !validStanding(*p.Standing) {
			return fmt.Errorf("%w: standing %q (on | off)", ErrInvalidValue, *p.Standing)
		}
	}
	if o.ClearOrchestrator != "" && !peername.Valid(o.ClearOrchestrator) {
		return fmt.Errorf("%w: orchestrator %q", ErrInvalidValue, o.ClearOrchestrator)
	}
	if p := o.PatchOrchestrator; p != nil && o.ClearOrchestrator != "" && p.Name == o.ClearOrchestrator {
		return fmt.Errorf("%w: orchestrator %q is both patched and cleared", ErrInvalidValue, p.Name)
	}
	return nil
}

// ErrFileAbsent: the file does not exist and WriteOpts.Create was false.
var ErrFileAbsent = errors.New("task-state file absent")

// Validate checks one key's value (an empty value is a delete and always valid).
func Validate(key, value string) error {
	if value == "" {
		return nil
	}
	if strings.ContainsAny(value, "\n\r") || strings.IndexFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return fmt.Errorf("%w: %s holds a control character", ErrInvalidValue, key)
	}
	ok := false
	switch key {
	case "task":
		ok = taskid.Valid(value)
	case "start":
		ok = shaRe.MatchString(value)
	case "session":
		ok = sessionRe.MatchString(value)
	case "origin":
		ok = value == "branch" || value == "dir"
	case "orc":
		ok = peername.Valid(value)
	case "park":
		ok = shaRe.MatchString(value)
	case "park_team":
		ok = teamfile.ValidName(value)
	case "session_proof":
		ok = proofRe.MatchString(value)
	default:
		return fmt.Errorf("%w: unknown key %q", ErrInvalidValue, key)
	}
	if !ok {
		return fmt.Errorf("%w: %s %q", ErrInvalidValue, key, value)
	}
	return nil
}

// lock opens and locks the slug's lock file. The returned func releases it.
func lock(letsDir, slug string, deadline time.Time) (func(), error) {
	if err := os.MkdirAll(filepath.Join(letsDir, "locks"), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath(letsDir, slug), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if deadline.IsZero() {
		err = fsutil.LockFile(f)
	} else {
		err = fsutil.TryLockFile(f, deadline)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = fsutil.UnlockFile(f); _ = f.Close() }, nil
}

// acquire is the lock MergeWrite takes (a seam: a test writes the file while a writer
// waits for it).
var acquire = lock

// MergeWrite takes .lets/locks/task-<slug>.lock, re-reads, runs Derive, validates
// every value to set, applies it, keeps every other line (in its original order), and
// writes atomically (tmp + rename in the same directory, 0600). It returns the new state.
func MergeWrite(letsDir, slug string, o WriteOpts) (State, error) {
	if slug == "" {
		return State{}, ErrEmptySlug
	}
	for k, v := range o.Set {
		if err := Validate(k, v); err != nil {
			return State{}, err
		}
	}
	if err := validateOrchestratorOps(o); err != nil {
		return State{}, err
	}
	path := Path(letsDir, slug)
	// Refresh-if-exists must not leave anything behind: without this check the lock
	// below creates .lets/locks in every repo a SessionStart refresh runs in, LETS or not.
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) && !o.Create {
		return State{}, ErrFileAbsent
	}
	unlock, err := acquire(letsDir, slug, o.Deadline)
	if err != nil {
		return State{}, err
	}
	defer unlock()

	data, err := os.ReadFile(path)
	exists := err == nil
	switch {
	case errors.Is(err, os.ErrNotExist) && !o.Create:
		return State{}, ErrFileAbsent
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return State{}, err
	}

	set := o.Set
	if o.Derive != nil {
		more, err := o.Derive(parse(string(data)), exists)
		if err != nil {
			return State{}, err
		}
		set = map[string]string{}
		for k, v := range o.Set {
			set[k] = v
		}
		for k, v := range more {
			if err := Validate(k, v); err != nil {
				return State{}, err
			}
			set[k] = v
		}
	}

	var out []string
	applied := map[string]bool{}
	patched := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if v, ok := orchestratorLine(line); ok {
			rec, parsed := parseOrchestrator(v)
			switch {
			case !parsed:
				out = append(out, line) // kept as written; Orchestrators skips it
			case rec.Name == o.ClearOrchestrator:
				// removed
			case o.PatchOrchestrator != nil && rec.Name == o.PatchOrchestrator.Name:
				if !patched { // a duplicate line of the patched name is dropped
					out = append(out, OrchestratorKey+": "+o.PatchOrchestrator.apply(rec).format())
					patched = true
				}
			default:
				out = append(out, line)
			}
			continue
		}
		k, _, known := splitLine(line)
		v, inSet := set[k]
		switch {
		case !known || !inSet:
			out = append(out, line)
		case applied[k] || v == "":
			// a duplicate of a key being set, or a delete: drop it
		default:
			out = append(out, k+": "+v)
		}
		if known && inSet {
			applied[k] = true
		}
	}
	for _, k := range Keys {
		if v, ok := set[k]; ok && v != "" && !applied[k] {
			out = append(out, k+": "+v)
		}
	}
	if p := o.PatchOrchestrator; p != nil && !patched {
		out = append(out, OrchestratorKey+": "+p.apply(Orchestrator{}).format())
	}
	content := strings.Join(out, "\n")
	if content != "" {
		content += "\n"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return State{}, err
	}
	if err := atomicWrite(path, content); err != nil {
		return State{}, err
	}
	return parse(content), nil
}

// Remove deletes the file and any stranded atomic-write temp siblings under the lock.
func Remove(letsDir, slug string, deadline time.Time) error {
	if slug == "" {
		return ErrEmptySlug
	}
	unlock, err := lock(letsDir, slug, deadline)
	if err != nil {
		return err
	}
	defer unlock()
	return removeLocked(letsDir, slug)
}

// ErrChanged: RemoveIfTask found a different task than the caller recorded.
var ErrChanged = errors.New("task-state file changed since it was read")

// RemoveIfTask deletes the file only if, under its lock, it still names task (""
// = still names no task). A file already gone is not an error. The comparison is on
// task: alone on purpose - a session: refresh for the same task (the SessionStart
// hook) does not change what the caller's marker covers.
func RemoveIfTask(letsDir, slug, task string, deadline time.Time) error {
	if slug == "" {
		return ErrEmptySlug
	}
	unlock, err := lock(letsDir, slug, deadline)
	if err != nil {
		return err
	}
	defer unlock()
	data, err := os.ReadFile(Path(letsDir, slug))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if parse(string(data)).Task != task {
		return ErrChanged
	}
	return removeLocked(letsDir, slug)
}

// removeLocked deletes the file and this slug's stranded temps; the caller holds the lock.
func removeLocked(letsDir, slug string) error {
	path := Path(letsDir, slug)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	prefix := tempPath(path) + "."
	if temps, _ := filepath.Glob(prefix + "*"); temps != nil {
		for _, m := range temps {
			// Only atomicWrite's `.tasktmp-<slug>.<digits>`: the prefix of a slug that
			// extends this one (`lets-abc` vs `lets-abc.1234`) leaves a non-digit remainder.
			// A legacy `.task-<slug>.<digits>.tmp` of an older binary is never deleted -
			// it is also the state file of a legal branch (`feature.12345.tmp`).
			if tempSuffixRe.MatchString(strings.TrimPrefix(m, prefix)) {
				_ = os.Remove(m)
			}
		}
	}
	return nil
}

var tempSuffixRe = regexp.MustCompile(`^[0-9]+$`)

// tempPath is the temp-file stem of a task-state path: `.tasktmp-<slug>` beside it.
// Temps live outside the `.task-` namespace, so no state file can be mistaken for one.
func tempPath(path string) string {
	return filepath.Join(filepath.Dir(path), ".tasktmp-"+strings.TrimPrefix(filepath.Base(path), ".task-"))
}

// Slugs lists the slugs of the task-state files under letsDir in the caller's
// namespace (fileKey): every plain `.task-*` entry for the store's owner, the
// `.task-<repokey>~*` entries (prefix stripped) for another repository sharing it.
// Temps live under `.tasktmp-*` and locks under .lets/locks/, so nothing is filtered
// by guessing. A missing sessions directory is an empty list; an unreadable one is an error.
func Slugs(letsDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(letsDir, "sessions"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Only the caller's namespace (lets-pvqlo): the owner's plain names, or a
	// non-owner's `<repokey>~` names with the prefix stripped.
	ns := fileKey(letsDir, "")
	var out []string
	for _, e := range entries {
		key, ok := strings.CutPrefix(e.Name(), ".task-")
		if !ok || key == "" || e.IsDir() {
			continue
		}
		var slug string
		if ns == "" {
			if strings.Contains(key, "~") {
				continue
			}
			slug = key
		} else if slug, ok = strings.CutPrefix(key, ns); !ok || slug == "" {
			continue
		}
		out = append(out, slug)
	}
	return out, nil
}

// atomicWrite writes content via a same-dir temp file + rename, so it survives the
// .lets symlink in worktrees (a cross-device rename would fail).
func atomicWrite(path, content string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(tempPath(path))+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

// Liveness is a session guard's verdict on one session id, never guessed.
type Liveness int

const (
	LiveUnknown Liveness = iota
	LiveAlive
	LiveDead
)

// SessionOp is what a session: write means to do.
type SessionOp int

const (
	// OpRefresh records THIS session's start (a new session, SessionStart startup).
	OpRefresh SessionOp = iota
	// OpCarry moves the recorded boundary to this session's re-minted id (/clear).
	OpCarry
)

// Proof names the exact process that held a session: its registry pid and startedAt.
type Proof struct {
	Session string
	Pid     int
	Started time.Time // the process's registry startedAt
}

// Value is the session_proof: line value of p (startedAt in Unix ms).
func (p Proof) Value() string {
	return fmt.Sprintf("%s %d %d", p.Session, p.Pid, p.Started.UnixMilli())
}

// ParseProof parses a session_proof: value; a malformed one is no proof.
func ParseProof(v string) (Proof, bool) {
	if !proofRe.MatchString(v) {
		return Proof{}, false
	}
	f := strings.Fields(v)
	pid, err1 := strconv.Atoi(f[1])
	ms, err2 := strconv.ParseInt(f[2], 10, 64)
	if err1 != nil || err2 != nil {
		return Proof{}, false
	}
	return Proof{Session: f[0], Pid: pid, Started: time.UnixMilli(ms)}, true
}

// StoredProof is cur's session_proof only when its sid is StoredSession(cur): a
// proof of another id (an older binary rewrote session: without it) proves nothing.
func StoredProof(s State) (Proof, bool) {
	p, ok := ParseProof(s.SessionProof)
	if !ok || p.Session == "" || p.Session != StoredSession(s) {
		return Proof{}, false
	}
	return p, true
}

// SessionValues is the MergeWrite set of a session: write naming own at sha; the
// proof line is written with p, deleted ("") when p is nil.
func SessionValues(sha, own string, p *Proof) map[string]string {
	proof := ""
	if p != nil {
		proof = p.Value()
	}
	return map[string]string{"session": sha + " " + own, "session_proof": proof}
}

// SessionGuard protects the session: line from a writer that does not own it - a
// second session in the same worktree runs the same SessionStart hook. Every
// callback is optional: a nil Liveness keeps the unguarded behaviour (no registry
// to judge by), a nil Rotated proves no rotation, a nil Self records no proof.
type SessionGuard struct {
	// Liveness judges a recorded session id.
	Liveness func(sid string) Liveness
	// Rotated names the session the recorded sid became - a same-process re-mint
	// proven by proof (zero when none binds), or the background job it was parked
	// into (ContinuedIn, caller-scoped).
	Rotated func(sid string, proof Proof) (string, bool)
	// Self is the proof a writer records beside its own session: line.
	Self func(own string) (Proof, bool)
}

// OwnProof is the proof own's writer records; nil when Self is nil or has none
// (registry lag: a later Go write fills it).
func (g SessionGuard) OwnProof(own string) *Proof {
	if g.Self == nil {
		return nil
	}
	p, ok := g.Self(own)
	if !ok {
		return nil
	}
	return &p
}

var (
	// ErrSessionHeld: the session: line belongs to another session (or its owner
	// cannot be judged); nothing is written.
	ErrSessionHeld = errors.New("session held by another session")
	// ErrSessionUnchanged: the line already names this session; nothing to write.
	ErrSessionUnchanged = errors.New("session unchanged")
)

// Held reasons.
const (
	HeldLive           = "live"            // the recorded session runs
	HeldUnknown        = "unknown"         // the registry cannot prove it dead
	HeldRotatedForeign = "rotated_foreign" // re-minted into another live session
	HeldNoProof        = "no_proof"        // a carry with no proof the recorded id became this one
)

// HeldError is ErrSessionHeld with who holds the line and why.
type HeldError struct {
	Holder string // a session id
	Reason string // Held*
}

func (e *HeldError) Error() string { return fmt.Sprintf("session held (%s) by %s", e.Reason, e.Holder) }
func (e *HeldError) Unwrap() error { return ErrSessionHeld }

// StoredSession is the session id of a `session: <sha> <sid>` line; "" when the
// line is absent or carries no well-formed id.
func StoredSession(s State) string {
	f := strings.Fields(s.Session)
	if len(f) != 2 || !sessionRe.MatchString(s.Session) {
		return ""
	}
	return f[1]
}

// MaySetSession decides whether own may write the session: line of cur. It returns
// nil (write), ErrSessionUnchanged, or a *HeldError (wraps ErrSessionHeld).
//
//   - Refresh: allowed when no well-formed session is recorded, or the recorded
//     session is dead and was not re-minted into another session, or it was
//     re-minted into own. Recorded == own is unchanged; live, unknown, or re-minted
//     into a foreign session is held.
//   - Carry: allowed only when Rotated proves the recorded id became own; recorded
//     == own (or nothing recorded) is unchanged; anything else is held (no_proof,
//     or live when a foreign holder still runs).
//
// Rotated receives cur's StoredProof (zero when none binds to the recorded id).
func MaySetSession(cur State, exists bool, own string, op SessionOp, g SessionGuard) error {
	stored := ""
	var proof Proof
	if exists {
		stored = StoredSession(cur)
		proof, _ = StoredProof(cur)
	}
	switch {
	case stored == own:
		return ErrSessionUnchanged
	case stored == "" && op == OpCarry:
		return ErrSessionUnchanged
	case stored == "":
		return nil
	}
	rotatedTo := ""
	if g.Rotated != nil {
		rotatedTo, _ = g.Rotated(stored, proof)
	}
	if op == OpCarry {
		if rotatedTo == own {
			return nil
		}
		if g.Liveness != nil && g.Liveness(stored) == LiveAlive {
			return &HeldError{Holder: stored, Reason: HeldLive}
		}
		return &HeldError{Holder: stored, Reason: HeldNoProof}
	}
	switch {
	case rotatedTo == own:
		return nil
	case rotatedTo != "":
		return &HeldError{Holder: rotatedTo, Reason: HeldRotatedForeign}
	case g.Liveness == nil:
		return nil // no registry to judge by: the unguarded behaviour
	}
	switch g.Liveness(stored) {
	case LiveDead:
		return nil
	case LiveAlive:
		return &HeldError{Holder: stored, Reason: HeldLive}
	}
	return &HeldError{Holder: stored, Reason: HeldUnknown}
}
