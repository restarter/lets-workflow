//go:build unix

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
	"github.com/restarter/lets-workflow/cli/internal/fsutil"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/wtcreator"
)

func healGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func healWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// healRepo makes a main checkout (initialized as a LETS project when initialized)
// and a linked worktree at <tmp>/wt on feature/x, with no .lets link.
func healRepo(t *testing.T, initialized bool) (repo, wt string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(base, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	healGit(t, repo, "init", "-q", "-b", "main")
	healGit(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	if initialized {
		healWrite(t, filepath.Join(repo, ".lets", ".env"), "LETS_TRACKER=none\n")
	}
	wt = filepath.Join(base, "wt")
	healGit(t, repo, "worktree", "add", "-q", "-b", "feature/x", wt)
	return repo, wt
}

func runSessionStart(t *testing.T, cwd, payload string) string {
	t.Helper()
	t.Chdir(cwd)
	root := NewRootCmd()
	root.SetArgs([]string{"hook", "session-start", "--rules=" + filepath.Join(t.TempDir(), "rules", "lets-rules.md")})
	root.SetIn(strings.NewReader(payload))
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	if err := root.Execute(); err != nil {
		t.Fatalf("session-start: %v\n%s", err, out.String())
	}
	return out.String()
}

func TestSelfHeal_AdoptsBeforeConfig(t *testing.T) {
	repo, wt := healRepo(t, true)
	healWrite(t, filepath.Join(wt, ".lets", "cache", "usage"), "x") // the statusline raced adopt

	out := runSessionStart(t, wt, `{"session_id":"0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d","source":"startup"}`)

	fi, err := os.Lstat(filepath.Join(wt, ".lets"))
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(".lets is not a symlink after self-heal (err=%v)\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(wt, ".lets.pre-adopt", "cache", "usage")); err != nil {
		t.Errorf("cache-only .lets was not moved aside: %v", err)
	}
	if !strings.Contains(out, "LETS_TRACKER=none") {
		t.Errorf("LETS Config must come from the main checkout's .lets/.env:\n%s", out)
	}
	if strings.Contains(out, "adopt failed") || strings.Contains(out, "adopt skipped") {
		t.Errorf("a successful adopt must emit no Notice:\n%s", out)
	}
	// lets-t5nom: the self-heal runs in every worktree, whoever created it - it
	// never records a creator.
	if v, err := wtcreator.Of(wt); v != wtcreator.Unknown || err != nil {
		t.Errorf("self-heal recorded a creator: %q, %v", v, err)
	}
	_ = repo
}

// lets-t5nom (K4): the self-heal's AdoptOptions never carry CreatedBy - pinned in
// the source, as the other source pins.
func TestSelfHeal_AdoptNeverSetsCreatedBy(t *testing.T) {
	src, err := os.ReadFile("hook_selfheal_unix.go")
	if err != nil {
		t.Fatal(err)
	}
	lits := regexp.MustCompile(`AdoptOptions\{[^}]*\}`).FindAllString(string(src), -1)
	if len(lits) == 0 {
		t.Fatal("no AdoptOptions literal found in hook_selfheal_unix.go - update this pin")
	}
	for _, l := range lits {
		if strings.Contains(l, "CreatedBy") {
			t.Errorf("the self-heal adopt must not record a creator: %s", l)
		}
	}
	if strings.Contains(string(src), "CreatedBy") {
		t.Error("hook_selfheal_unix.go must not mention CreatedBy")
	}
}

func TestSelfHeal_SkipsUninitializedRepo(t *testing.T) {
	repo, wt := healRepo(t, false)
	// a main .lets holding only a statusline cache is not an initialized project
	healWrite(t, filepath.Join(repo, ".lets", "cache", "usage"), "x")
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	before, _ := os.ReadFile(exclude)

	runSessionStart(t, wt, `{"source":"startup"}`)

	if _, err := os.Lstat(filepath.Join(wt, ".lets")); !os.IsNotExist(err) {
		t.Errorf("uninitialized repo: worktree .lets must not exist (err=%v)", err)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".lets", "locks")); !os.IsNotExist(err) {
		t.Errorf("uninitialized repo: no lock file may be created in main (err=%v)", err)
	}
	if after, _ := os.ReadFile(exclude); !bytes.Equal(before, after) {
		t.Errorf("info/exclude changed:\n%s", after)
	}
}

func TestSelfHeal_SkipsAgentWorktree(t *testing.T) {
	repo, _ := healRepo(t, true)
	agent := filepath.Join(repo, ".claude", "worktrees", "agent-1")
	healGit(t, repo, "worktree", "add", "-q", "-b", "agent-1", agent)
	if got := selfHeal(agent, "", ""); got != "" {
		t.Errorf("agent worktree: notice %q", got)
	}
	if _, err := os.Lstat(filepath.Join(agent, ".lets")); !os.IsNotExist(err) {
		t.Errorf("agent worktree must be left alone (err=%v)", err)
	}
}

func TestSelfHeal_OnlyOnStartResumeClear(t *testing.T) {
	_, wt := healRepo(t, true)
	calls := 0
	old := selfHealFn
	selfHealFn = func(string, string, string) string { calls++; return "" }
	t.Cleanup(func() { selfHealFn = old })

	runSessionStart(t, wt, `{"source":"compact"}`)
	t.Chdir(wt)
	pre := NewRootCmd()
	pre.SetArgs([]string{"hook", "precompact", "--rules=" + filepath.Join(t.TempDir(), "lets-rules.md")})
	pre.SetIn(strings.NewReader(`{"source":"startup"}`))
	pre.SetOut(&bytes.Buffer{})
	if err := pre.Execute(); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("compact / precompact must never self-heal, got %d calls", calls)
	}
	for _, src := range []string{"startup", "resume", "clear"} {
		runSessionStart(t, wt, `{"source":"`+src+`"}`)
	}
	if calls != 3 {
		t.Errorf("startup/resume/clear must each self-heal once, got %d calls", calls)
	}
}

func TestSelfHeal_LockBusyTimesOut(t *testing.T) {
	repo, wt := healRepo(t, true)
	lockDir := filepath.Join(repo, ".lets", "locks")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(lockDir, "adopt.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := fsutil.LockFile(f); err != nil {
		t.Fatal(err)
	}
	old := selfHealLockDeadline
	selfHealLockDeadline = 200 * time.Millisecond
	t.Cleanup(func() { selfHealLockDeadline = old })

	start := time.Now()
	got := selfHeal(wt, "", "")
	if !strings.Contains(got, "adopt skipped") || !strings.Contains(got, "adopt.lock") {
		t.Errorf("notice = %q, want the adopt-skipped timeout naming the lock", got)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("self-heal waited %s, want about the deadline", d)
	}
	if fi, err := os.Lstat(filepath.Join(wt, ".lets")); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		t.Error("nothing may be linked while another adopt holds the lock")
	}
}

// The hook never reads or writes .lets/sessions/peers: the /clear proof is the
// task-state session_proof key. Startup, resume and /clear leave a missing peers dir
// missing, and an existing legacy .role file byte-identical - even one the registry
// shows under another pid (the old carry rewrote that one).
func TestHookSessionStart_NeverTouchesPeersDir(t *testing.T) {
	for _, src := range []string{"startup", "resume", "clear"} {
		w := newGuardWorld(t)
		repo, _, _ := guardRepo(t, "task: lets-abc\nsession: 1111111 "+gSidLead+"\n"+proofLine(gSidLead, 100, gStartedMs))
		w.putRow(100, interactiveRow(100, gSidLead, repo, gStartedMs))
		w.callerIs(100)
		payload := `{"session_id":"` + gSidLead + `","source":"` + src + `"}`
		runSessionStart(t, repo, payload)
		peers := filepath.Join(repo, ".lets", "sessions", "peers")
		if _, err := os.Stat(peers); !os.IsNotExist(err) {
			t.Errorf("%s: the hook created the peers dir: %v", src, err)
		}
		legacy := "session: " + gSidLead + "\npid: 999\nset: 2026-10-12T17:00:00Z\n"
		healWrite(t, filepath.Join(peers, gSidLead+".role"), legacy)
		runSessionStart(t, repo, payload)
		if got := readString(t, filepath.Join(peers, gSidLead+".role")); got != legacy {
			t.Errorf("%s: a legacy .role file was rewritten:\n%s", src, got)
		}
		if ents, _ := os.ReadDir(peers); len(ents) != 1 {
			t.Errorf("%s: the peers dir gained files: %v", src, ents)
		}
	}
}

const (
	gSidLead = "aaaaaaaa-0000-4000-8000-000000000001"
	gSidPane = "bbbbbbbb-0000-4000-8000-000000000002"
	gSidNew  = "cccccccc-0000-4000-8000-000000000003"
	gSidNext = "dddddddd-0000-4000-8000-000000000004"
)

// guardWorld is a fake Claude Code session registry for the session-owner guard.
type guardWorld struct {
	t     *testing.T
	dir   string
	alive map[int]bool
}

func newGuardWorld(t *testing.T) *guardWorld {
	t.Helper()
	w := &guardWorld{t: t, dir: t.TempDir(), alive: map[int]bool{}}
	if err := os.MkdirAll(filepath.Join(w.dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	oldHome, oldAlive := ccregistry.HomeDir, ccregistry.ProcAlive
	ccregistry.HomeDir = func() string { return w.dir }
	ccregistry.ProcAlive = func(pid int) bool { return w.alive[pid] }
	t.Cleanup(func() { ccregistry.HomeDir, ccregistry.ProcAlive = oldHome, oldAlive })
	return w
}

// callerIs makes pid the Claude Code process that runs this test's commands: the
// ancestry walk (ccregistry.CallerSession) goes os.Getppid() -> pid -> init.
func (w *guardWorld) callerIs(pid int) {
	w.parentsAre(map[int]int{os.Getppid(): pid, pid: 1})
}

// parentsAre makes ccregistry.ParentOf answer from parents; a pid outside it is an
// unreadable hop.
func (w *guardWorld) parentsAre(parents map[int]int) {
	old := ccregistry.ParentOf
	ccregistry.ParentOf = func(pid int) (int, error) {
		if p, ok := parents[pid]; ok {
			return p, nil
		}
		return 0, fmt.Errorf("no such process %d", pid)
	}
	w.t.Cleanup(func() { ccregistry.ParentOf = old })
}

func (w *guardWorld) put(pid int, sid, name, cwd string, started time.Time) {
	w.t.Helper()
	b, _ := json.Marshal(map[string]any{"sessionId": sid, "name": name, "cwd": cwd, "peerProtocol": 1, "status": "idle", "startedAt": started.UnixMilli()})
	if err := os.WriteFile(filepath.Join(w.dir, "sessions", fmt.Sprintf("%d.json", pid)), b, 0o600); err != nil {
		w.t.Fatal(err)
	}
	w.alive[pid] = true
}

// putRow writes a registry row of the observed shape verbatim (kind, jobId,
// parkedJobId, procStart, a missing nameSource ...) and marks pid alive.
func (w *guardWorld) putRow(pid int, row map[string]any) {
	w.t.Helper()
	b, _ := json.Marshal(row)
	if err := os.WriteFile(filepath.Join(w.dir, "sessions", fmt.Sprintf("%d.json", pid)), b, 0o600); err != nil {
		w.t.Fatal(err)
	}
	w.alive[pid] = true
}

// interactiveRow is an interactive session's row as Claude Code writes it.
func interactiveRow(pid int, sid, cwd string, startedMs int64) map[string]any {
	return map[string]any{
		"pid": pid, "sessionId": sid, "cwd": cwd, "startedAt": startedMs, "procStart": "Mon Oct 12 17:00:00 2026",
		"kind": "interactive", "status": "idle", "name": "snake-lead", "nameSource": "user", "peerProtocol": 1,
	}
}

// bgRow is a background job's row: the shared name, no nameSource; jobID "" omits jobId.
func bgRow(pid int, sid, cwd string, startedMs int64, jobID string) map[string]any {
	m := map[string]any{
		"pid": pid, "sessionId": sid, "cwd": cwd, "startedAt": startedMs, "procStart": "Mon Oct 12 17:01:40 2026",
		"kind": "bg", "status": "idle", "name": "snake-lead", "peerProtocol": 1,
	}
	if jobID != "" {
		m["jobId"] = jobID
	}
	return m
}

func (w *guardWorld) kill(pid int) {
	_ = os.Remove(filepath.Join(w.dir, "sessions", fmt.Sprintf("%d.json", pid)))
	delete(w.alive, pid)
}

// guardRepo is a checkout on feature/x whose task-state file records body; it
// returns the repo, HEAD and the task-state path.
func guardRepo(t *testing.T, body string) (repo, head, taskFile string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	healGit(t, repo, "init", "-q", "-b", "feature/x")
	healGit(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	out, _ := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	head = strings.TrimSpace(string(out))
	taskFile = filepath.Join(repo, ".lets", "sessions", ".task-feature-x")
	healWrite(t, taskFile, body)
	return repo, head, taskFile
}

func readString(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A second session in the same worktree runs the same hook: the live holder's
// boundary is not overwritten and the newcomer is told so; once the holder has
// ended, a new session takes the boundary as before.
func TestHookSessionStart_HeldNotice(t *testing.T) {
	w := newGuardWorld(t)
	body := "task: lets-abc\nsession: 1111111 " + gSidLead + "\n"
	repo, head, taskFile := guardRepo(t, body)
	w.put(100, gSidLead, "lead", repo, time.Now().Add(-time.Hour))
	w.put(200, gSidPane, "snake-architect", repo, time.Now())

	out := runSessionStart(t, repo, `{"session_id":"`+gSidPane+`","source":"startup"}`)
	if got := readString(t, taskFile); got != body {
		t.Fatalf("a live foreign boundary was overwritten:\n%s", got)
	}
	if !strings.Contains(out, "held by live session aaaaaaaa") {
		t.Errorf("no held Notice:\n%s", out)
	}
	w.kill(100)
	runSessionStart(t, repo, `{"session_id":"`+gSidPane+`","source":"startup"}`)
	if got := readString(t, taskFile); !strings.Contains(got, "session: "+head+" "+gSidPane) {
		t.Errorf("a dead holder must be replaced:\n%s", got)
	}
}

const gStartedMs = int64(1790797661911)

func proofLine(sid string, pid int, ms int64) string {
	return fmt.Sprintf("session_proof: %s %d %d\n", sid, pid, ms)
}

// /clear re-mints the id in the same process: the session_proof recorded beside the
// line proves it (no peers dir at all), the boundary is carried with its sha and the
// new proof binds the new id. Without the proof nothing is written and the gap is
// named - with or without a peers dir.
func TestHookSessionStart_ClearCarriesWithSessionProof(t *testing.T) {
	w := newGuardWorld(t)
	body := "task: lets-abc\nsession: 1111111 " + gSidLead + "\n"
	repo, _, taskFile := guardRepo(t, body)
	w.putRow(100, interactiveRow(100, gSidNew, repo, gStartedMs)) // same pid, re-minted id
	// the Claude Code process that runs the hook
	w.callerIs(100)

	out := runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"clear"}`)
	if got := readString(t, taskFile); got != body {
		t.Fatalf("no proof: the boundary must stay:\n%s", got)
	}
	if !strings.Contains(out, "no session_proof recorded its process") {
		t.Errorf("no proof: the gap must be named even without a peers dir:\n%s", out)
	}

	healWrite(t, taskFile, body+proofLine(gSidLead, 100, gStartedMs))
	out = runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"clear"}`)
	want := "task: lets-abc\nsession: 1111111 " + gSidNew + "\n" + proofLine(gSidNew, 100, gStartedMs)
	if got := readString(t, taskFile); got != want {
		t.Fatalf("proven: the boundary must be carried with its sha and a new proof:\n%s\n%s", got, out)
	}
	if !strings.Contains(out, "carried to this session's new id") {
		t.Errorf("a carry is never silent:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(repo, ".lets", "sessions", "peers")); !os.IsNotExist(err) {
		t.Errorf("the carry must not need or create a peers dir: %v", err)
	}
}

// An older binary rewrote session: and left the proof of the previous id beside it:
// that proof names another session and proves nothing about the stored one.
func TestHookSessionStart_ProofOfOldIdProvesNothing(t *testing.T) {
	w := newGuardWorld(t)
	body := "task: lets-abc\nsession: 1111111 " + gSidPane + "\n" + proofLine(gSidLead, 100, gStartedMs)
	repo, _, taskFile := guardRepo(t, body)
	w.putRow(100, interactiveRow(100, gSidNew, repo, gStartedMs))
	out := runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"clear"}`)
	if got := readString(t, taskFile); got != body {
		t.Fatalf("a proof of another id carried:\n%s", got)
	}
	if !strings.Contains(out, "no session_proof recorded its process") {
		t.Errorf("want the no-proof Notice:\n%s", out)
	}
}

// Two /clear in a row in the same process: each carry writes the proof the next
// one needs.
func TestHookSessionStart_ClearTwiceCarries(t *testing.T) {
	w := newGuardWorld(t)
	repo, _, taskFile := guardRepo(t, "task: lets-abc\nsession: 1111111 "+gSidLead+"\n"+proofLine(gSidLead, 100, gStartedMs))
	w.putRow(100, interactiveRow(100, gSidNew, repo, gStartedMs))
	// the Claude Code process that runs the hook
	w.callerIs(100)
	runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"clear"}`)
	w.putRow(100, interactiveRow(100, gSidNext, repo, gStartedMs))
	out := runSessionStart(t, repo, `{"session_id":"`+gSidNext+`","source":"clear"}`)
	want := "task: lets-abc\nsession: 1111111 " + gSidNext + "\n" + proofLine(gSidNext, 100, gStartedMs)
	if got := readString(t, taskFile); got != want {
		t.Errorf("second carry:\n%s\n%s", got, out)
	}
}

// `claude -r` resumes the same id in a new process: the resume re-records only the
// proof, so a /clear in that new process still carries.
func TestHookSessionStart_ResumeThenClearCarries(t *testing.T) {
	w := newGuardWorld(t)
	repo, _, taskFile := guardRepo(t, "task: lets-abc\nsession: 1111111 "+gSidLead+"\n"+proofLine(gSidLead, 100, gStartedMs))
	const p2Ms = gStartedMs + 3_600_000
	w.putRow(300, interactiveRow(300, gSidLead, repo, p2Ms)) // P1 (pid 100) is gone
	// the Claude Code process that runs the hook
	w.callerIs(300)
	runSessionStart(t, repo, `{"session_id":"`+gSidLead+`","source":"resume"}`)
	if got, want := readString(t, taskFile), "task: lets-abc\nsession: 1111111 "+gSidLead+"\n"+proofLine(gSidLead, 300, p2Ms); got != want {
		t.Fatalf("resume must rewrite only the proof:\n%s", got)
	}
	w.putRow(300, interactiveRow(300, gSidNew, repo, p2Ms))
	out := runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"clear"}`)
	if got := readString(t, taskFile); !strings.Contains(got, "session: 1111111 "+gSidNew+"\n") {
		t.Errorf("resume then /clear must carry:\n%s\n%s", got, out)
	}
}

// The proof names an exact process: the recorded pid now listing a startedAt 800 ms
// off is another process (Rotated's one-second slack alone would accept it).
func TestHookSessionStart_ProofStartedMismatchNoProof(t *testing.T) {
	w := newGuardWorld(t)
	body := "task: lets-abc\nsession: 1111111 " + gSidLead + "\n" + proofLine(gSidLead, 100, gStartedMs)
	repo, _, taskFile := guardRepo(t, body)
	w.putRow(100, interactiveRow(100, gSidNew, repo, gStartedMs+800))
	out := runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"clear"}`)
	if got := readString(t, taskFile); got != body {
		t.Fatalf("a pid with another startedAt carried:\n%s", got)
	}
	if !strings.Contains(out, "no session_proof recorded its process") {
		t.Errorf("want the no-proof Notice:\n%s", out)
	}
}

// A session parked into a background job (lets-56ymc): the job that continues it
// takes the boundary on startup, though the parked row is still listed.
func TestHookSessionStart_ParkedContinuationRefreshes(t *testing.T) {
	w := newGuardWorld(t)
	repo, head, taskFile := guardRepo(t, "task: lets-abc\nsession: 1111111 "+gSidLead+"\n")
	parked := interactiveRow(100, gSidLead, repo, gStartedMs)
	parked["parkedJobId"] = "deadbeef"
	w.putRow(100, parked)
	w.putRow(200, bgRow(200, gSidNew, repo, gStartedMs+60_000, "deadbeef"))
	// the Claude Code process that runs the hook
	w.callerIs(200)
	out := runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"startup"}`)
	want := "task: lets-abc\nsession: " + head + " " + gSidNew + "\n" + proofLine(gSidNew, 200, gStartedMs+60_000)
	if got := readString(t, taskFile); got != want {
		t.Errorf("the continuing job must take the boundary:\n%s\n%s", got, out)
	}
}

// The same parked session is not continued in a caller whose job id differs or is
// missing: the live parked holder keeps the line.
func TestHookSessionStart_UnrelatedParkedHeld(t *testing.T) {
	for _, jobID := range []string{"feedface", ""} {
		w := newGuardWorld(t)
		body := "task: lets-abc\nsession: 1111111 " + gSidLead + "\n"
		repo, _, taskFile := guardRepo(t, body)
		parked := interactiveRow(100, gSidLead, repo, gStartedMs)
		parked["parkedJobId"] = "deadbeef"
		w.putRow(100, parked)
		w.putRow(200, bgRow(200, gSidNew, repo, gStartedMs+60_000, jobID))
		out := runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"startup"}`)
		if got := readString(t, taskFile); got != body {
			t.Errorf("jobId %q: an unrelated job took the boundary:\n%s", jobID, got)
		}
		if !strings.Contains(out, "held by live session aaaaaaaa") {
			t.Errorf("jobId %q: want the HeldLive Notice:\n%s", jobID, out)
		}
	}
}

// The guard never stalls a start: a held task lock times out at its deadline into
// a held Notice, the file untouched.
func TestHookSessionStart_GuardBounded(t *testing.T) {
	newGuardWorld(t)
	body := "task: lets-abc\n"
	repo, _, taskFile := guardRepo(t, body)
	lockPath := filepath.Join(repo, ".lets", "locks", "task-feature-x.lock")
	healWrite(t, lockPath, "")
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := fsutil.LockFile(f); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	out := runSessionStart(t, repo, `{"session_id":"`+gSidPane+`","source":"startup"}`)
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("the hook waited %s", d)
	}
	if got := readString(t, taskFile); got != body {
		t.Errorf("file changed under a held lock:\n%s", got)
	}
	if !strings.Contains(out, "lock stayed busy") {
		t.Errorf("no held Notice for the lock timeout:\n%s", out)
	}
}

// A team worktree has no lead check any more: a recorded lead (a THIRD live
// session in the old members registry) decides nothing. A dead holder's line is
// refreshed and no Notice names the lead; a live foreign holder is HeldLive.
func TestHookSessionStart_TeamWorktreeLiveHolderHeld(t *testing.T) {
	w := newGuardWorld(t)
	body := "task: lets-abc\nsession: 1111111 " + gSidNew + "\n" // a dead holder
	repo, head, taskFile := guardRepo(t, body)
	healWrite(t, filepath.Join(repo, ".lets", "teams", "snake.md"), "---\nteam: \"snake\"\nworktree: \""+repo+"\"\n---\n")
	healWrite(t, filepath.Join(repo, ".lets", "execution", "members-snake.json"), `{"schema":1,"scope":"snake","lead":{"session":"`+gSidLead+`","name":"snake-lead","pid":101,"set":"2026-09-26T10:00:00Z"},"members":[]}`)
	w.put(101, gSidLead, "snake-lead", repo, time.Now().Add(-time.Hour)) // the recorded lead, live
	w.put(200, gSidPane, "snake-architect", repo, time.Now())

	out := runSessionStart(t, repo, `{"session_id":"`+gSidPane+`","source":"startup"}`)
	if got := readString(t, taskFile); !strings.Contains(got, "session: "+head+" "+gSidPane+"\n") {
		t.Fatalf("a dead holder's line must be refreshed:\n%s\n%s", got, out)
	}
	if strings.Contains(out, "snake-lead") || strings.Contains(out, "team worktree") {
		t.Errorf("no Notice may name the lead:\n%s", out)
	}
	out = runSessionStart(t, repo, `{"session_id":"`+gSidNew+`","source":"startup"}`)
	if got := readString(t, taskFile); !strings.Contains(got, "session: "+head+" "+gSidPane+"\n") {
		t.Errorf("a live foreign holder was overwritten:\n%s", got)
	}
	if !strings.Contains(out, "held by live session bbbbbbbb") {
		t.Errorf("want the HeldLive Notice:\n%s", out)
	}
}

// healSettingsDirs returns permissions.additionalDirectories of wt's settings.local.json.
func healSettingsDirs(t *testing.T, wt string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(wt, ".claude", "settings.local.json"))
	if err != nil {
		t.Fatalf("read settings.local.json: %v", err)
	}
	var s struct {
		Permissions struct {
			AdditionalDirectories []string `json:"additionalDirectories"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("settings.local.json is not JSON: %v\n%s", err, data)
	}
	return s.Permissions.AdditionalDirectories
}

const healStartup = `{"session_id":"0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d","source":"startup"}`

func healLink(t *testing.T, repo, wt string) {
	t.Helper()
	if err := os.Symlink(filepath.Join(repo, ".lets"), filepath.Join(wt, ".lets")); err != nil {
		t.Fatal(err)
	}
}

func TestSelfHeal_BackfillsLinkedWorktree(t *testing.T) {
	repo, wt := healRepo(t, true)
	healLink(t, repo, wt)
	out := runSessionStart(t, wt, healStartup)
	if got := healSettingsDirs(t, wt); len(got) != 1 || got[0] != filepath.Join(repo, ".lets") {
		t.Errorf("additionalDirectories = %v\n%s", got, out)
	}
	if strings.Contains(out, "settings_local_") {
		t.Errorf("a successful backfill must emit no Notice:\n%s", out)
	}
}

func TestSelfHeal_BackfillNoticeOnMalformedSettings(t *testing.T) {
	repo, wt := healRepo(t, true)
	healLink(t, repo, wt)
	healWrite(t, filepath.Join(wt, ".claude", "settings.local.json"), "{not json")
	out := runSessionStart(t, wt, healStartup)
	if !strings.Contains(out, "settings_local_unreadable") {
		t.Errorf("no Notice for an unreadable settings.local.json:\n%s", out)
	}
	if data, _ := os.ReadFile(filepath.Join(wt, ".claude", "settings.local.json")); string(data) != "{not json" {
		t.Errorf("malformed settings.local.json was rewritten: %s", data)
	}
}

// S1 (architect) / Codex #5: an unlinked worktree gets the Notice on its FIRST start.
func TestSelfHeal_AdoptPathNoticeOnFirstStart(t *testing.T) {
	_, wt := healRepo(t, true)
	healWrite(t, filepath.Join(wt, ".claude", "settings.local.json"), "{not json")
	out := runSessionStart(t, wt, healStartup)
	if fi, err := os.Lstat(filepath.Join(wt, ".lets")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(".lets is not linked after the first start (err=%v)\n%s", err, out)
	}
	if !strings.Contains(out, "settings_local_unreadable") {
		t.Errorf("the first start must surface the settings warning:\n%s", out)
	}
}

func TestSelfHeal_TrackedSettingsNoNotice(t *testing.T) {
	repo, wt := healRepo(t, true)
	healLink(t, repo, wt)
	healWrite(t, filepath.Join(wt, ".claude", "settings.local.json"), "{}\n")
	healGit(t, wt, "add", "-f", ".claude/settings.local.json")
	healGit(t, wt, "commit", "-q", "-m", "track it")
	out := runSessionStart(t, wt, healStartup)
	if strings.Contains(out, "settings_local_") {
		t.Errorf("a tracked settings file must not raise a Notice:\n%s", out)
	}
	if data, _ := os.ReadFile(filepath.Join(wt, ".claude", "settings.local.json")); string(data) != "{}\n" {
		t.Errorf("tracked settings.local.json was rewritten: %s", data)
	}
}

func TestSelfHeal_GitignoreNegationNoNotice(t *testing.T) {
	repo, wt := healRepo(t, true)
	healLink(t, repo, wt)
	healWrite(t, filepath.Join(wt, ".gitignore"), "!.claude/settings.local.json\n")
	out := runSessionStart(t, wt, healStartup)
	if strings.Contains(out, "settings_local_") {
		t.Errorf("a .gitignore negation must not raise a Notice:\n%s", out)
	}
	if got := healSettingsDirs(t, wt); len(got) != 1 || got[0] != filepath.Join(repo, ".lets") {
		t.Errorf("additionalDirectories = %v\n%s", got, out)
	}
}

func TestSelfHeal_ExcludeWriteFailedIsANotice(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	repo, wt := healRepo(t, true)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	healLink(t, repo, wt)
	info := filepath.Join(repo, ".git", "info")
	if err := os.MkdirAll(info, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(info, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(info, 0o755) })
	out := runSessionStart(t, wt, healStartup)
	if !strings.Contains(out, "settings_local_exclude_failed") {
		t.Errorf("a failed info/exclude write must be a Notice:\n%s", out)
	}
}

// lets-nzdjy (K9): a linked worktree whose .claude/settings.local.json is a symlink to
// a file that already lists the main .lets/ gets no Notice - on every session start -
// and the linked file is never rewritten.
func TestSelfHeal_SymlinkedSettingsListingLetsNoNotice(t *testing.T) {
	repo, wt := healRepo(t, true)
	if err := os.Symlink(filepath.Join(repo, ".lets"), filepath.Join(wt, ".lets")); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(filepath.Dir(repo), "shared-settings.json")
	body := fmt.Sprintf("{\"permissions\":{\"additionalDirectories\":[%q]}}\n", filepath.Join(repo, ".lets"))
	healWrite(t, shared, body)
	if err := os.MkdirAll(filepath.Join(wt, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, filepath.Join(wt, ".claude", "settings.local.json")); err != nil {
		t.Fatal(err)
	}
	for run := 1; run <= 2; run++ {
		if notice := selfHeal(wt, "", ""); notice != "" {
			t.Errorf("run %d: a symlinked settings file that lists .lets must give no Notice, got %q", run, notice)
		}
	}
	if data, _ := os.ReadFile(shared); string(data) != body {
		t.Errorf("the linked file was rewritten: %s", data)
	}
	if fi, err := os.Lstat(filepath.Join(wt, ".claude", "settings.local.json")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the symlink was replaced (err=%v)", err)
	}
}

// ---- the team-file migration step (lets-taero K12) ----

// migW1 is the stale "Owner approves" line templates wrote until d0bd237.
const migW1 = "- **Owner approves** in the lead's pane: the plan, the start of code, every commit, push, PR, tracker write, anything external."

// migTeam makes wt (linked) the worktree of team snake, whose file holds body and -
// when lead is set - lead_name. It returns the team file's path.
func migTeam(t *testing.T, repo, wt, lead, body string) string {
	t.Helper()
	gd, ok := gitutil.LinkedWorktreeGitDir(wt)
	if !ok {
		t.Fatal("no git dir")
	}
	fm := "---\nteam: \"snake\"\nworktree: \"" + wt + "\"\ngit_dir: \"" + gd + "\"\n"
	if lead != "" {
		fm += "lead_name: \"" + lead + "\"\n"
	}
	path := filepath.Join(repo, ".lets", "teams", "snake.md")
	healWrite(t, path, fm+"---\n## 1. Charter\n"+body+"\n")
	return path
}

// The hook's own process is the only lead-name entry: the stale line goes, through
// the real hook, and the Notice names the team.
func TestSelfHeal_TeamMigrationRuns(t *testing.T) {
	repo, wt := healRepo(t, true)
	healLink(t, repo, wt)
	w := newGuardWorld(t)
	path := migTeam(t, repo, wt, "snake-lead", migW1)
	w.put(300, gSidLead, "snake-lead", wt, time.Now())
	w.callerIs(300)

	out := runSessionStart(t, wt, `{"session_id":"`+gSidLead+`","source":"startup"}`)
	if !strings.Contains(out, `Team file snake: removed the old "Owner approves" line`) {
		t.Errorf("no migration Notice:\n%s", out)
	}
	if got := readString(t, path); strings.Contains(got, migW1) || !strings.Contains(got, "lead_name: \"snake-lead\"") {
		t.Errorf("team file after the hook:\n%s", got)
	}
}

// Every doubt defers: no migration, the bytes unchanged, no Notice.
func TestSelfHeal_TeamMigrationDefers(t *testing.T) {
	for _, c := range []struct {
		name string
		lead string // the team file's lead_name ("" = absent: snake-lead applies)
		set  func(w *guardWorld)
		sid  string // the hook payload's session_id
	}{
		{"another live lead", "snake-lead", func(w *guardWorld) {
			w.put(300, gSidPane, "snake-architect", "/x", time.Now())
			w.put(301, gSidLead, "snake-lead", "/y", time.Now())
			w.callerIs(300)
		}, gSidPane},
		{"another process, same session id", "snake-lead", func(w *guardWorld) {
			w.put(300, gSidLead, "snake-lead", "/x", time.Now())
			w.put(301, gSidLead, "snake-lead", "/y", time.Now())
			w.callerIs(300)
		}, gSidLead},
		{"caller not identifiable", "snake-lead", func(w *guardWorld) {
			w.put(300, gSidLead, "snake-lead", "/x", time.Now())
			w.parentsAre(map[int]int{})
		}, gSidLead},
		{"caller id differs from the payload", "snake-lead", func(w *guardWorld) {
			w.put(300, gSidLead, "snake-lead", "/x", time.Now())
			w.callerIs(300)
		}, gSidNew},
		{"degraded registry", "snake-lead", func(w *guardWorld) {
			w.put(300, gSidLead, "snake-lead", "/x", time.Now())
			w.putRow(302, map[string]any{"sessionId": gSidNext, "peerProtocol": 2})
			w.callerIs(300)
		}, gSidLead},
		{"lead_name the registry cannot match, that lead live", "snake-lead!", func(w *guardWorld) {
			w.put(300, gSidPane, "someone", "/x", time.Now())
			w.put(301, gSidLead, "snake-lead!", "/y", time.Now())
			w.callerIs(300)
		}, gSidPane},
		{"no lead_name, another <c>-lead live", "", func(w *guardWorld) {
			w.put(300, gSidPane, "someone", "/x", time.Now())
			w.put(301, gSidLead, "snake-lead", "/y", time.Now())
			w.callerIs(300)
		}, gSidPane},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, wt := healRepo(t, true)
			healLink(t, repo, wt)
			w := newGuardWorld(t)
			path := migTeam(t, repo, wt, c.lead, migW1)
			before := readString(t, path)
			c.set(w)
			if got := selfHeal(wt, "", c.sid); strings.Contains(got, "Team file") {
				t.Errorf("Notice: %q", got)
			}
			if after := readString(t, path); after != before {
				t.Errorf("team file changed:\n%s", after)
			}
		})
	}
}

// An unrelated malformed file beside the team file (a FindByWorktree warning) never
// blocks the migration, and adds no Notice of its own.
func TestSelfHeal_TeamMigrationIgnoresOtherMalformedFiles(t *testing.T) {
	repo, wt := healRepo(t, true)
	healLink(t, repo, wt)
	w := newGuardWorld(t)
	path := migTeam(t, repo, wt, "snake-lead", migW1)
	healWrite(t, filepath.Join(repo, ".lets", "teams", "half.md"), "---\nteam: \"half\"\n") // half-written, never closes
	w.put(300, gSidLead, "snake-lead", wt, time.Now())
	w.callerIs(300)
	got := selfHeal(wt, "", gSidLead)
	if !strings.Contains(got, `Team file snake: removed the old "Owner approves" line`) || strings.Contains(got, "half.md") {
		t.Errorf("Notice: %q", got)
	}
	if after := readString(t, path); strings.Contains(after, migW1) {
		t.Errorf("team file not migrated:\n%s", after)
	}
}

// A team file with nothing stale: no Notice, no write.
func TestSelfHeal_TeamMigrationNothingStale(t *testing.T) {
	repo, wt := healRepo(t, true)
	healLink(t, repo, wt)
	w := newGuardWorld(t)
	path := migTeam(t, repo, wt, "snake-lead", "- **Lead:** x")
	before := readString(t, path)
	w.put(300, gSidLead, "snake-lead", wt, time.Now())
	w.callerIs(300)
	if got := selfHeal(wt, "", gSidLead); got != "" {
		t.Errorf("Notice: %q", got)
	}
	if after := readString(t, path); after != before {
		t.Errorf("team file changed:\n%s", after)
	}
}
