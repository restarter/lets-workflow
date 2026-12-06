//go:build unix

package peerscmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/ccregistry"
	"github.com/restarter/lets-workflow/cli/internal/gitutil"
	"github.com/restarter/lets-workflow/cli/internal/orcacmd"
	"github.com/restarter/lets-workflow/cli/internal/peername"
	"github.com/restarter/lets-workflow/cli/internal/taskstate"
)

const (
	sidMain  = "aaaaaaaa-1111-4111-8111-000000000001"
	sidFable = "aaaaaaaa-1111-4111-8111-000000000002"
	sidWork  = "aaaaaaaa-1111-4111-8111-000000000003"
)

func peerBySession(ps []Peer, sid string) *Peer {
	for i := range ps {
		if ps[i].Session == sid {
			return &ps[i]
		}
	}
	return nil
}

// linkedWorktree adds a git worktree of repo whose .lets is a symlink to the main
// checkout's - the shape /lets:worktree create and `lets worktree adopt` produce.
func linkedWorktree(t *testing.T, repo, branch string) string {
	t.Helper()
	wt := filepath.Join(filepath.Dir(repo), "wt-"+strings.ReplaceAll(branch, "/", "-"))
	if out, err := exec.Command("git", "-C", repo, "worktree", "add", "-q", "-b", branch, wt).CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v %s", err, out)
	}
	if err := os.Symlink(filepath.Join(repo, ".lets"), filepath.Join(wt, ".lets")); err != nil {
		t.Fatal(err)
	}
	return wt
}

// taskState writes the task-state file of branch in repo's .lets.
func taskState(t *testing.T, repo, branch, content string) {
	t.Helper()
	p := filepath.Join(repo, ".lets", "sessions", ".task-"+strings.ReplaceAll(branch, "/", "-"))
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// nestedFixture is the lets-v936k shape: a parent LETS repo P (merge main), a LETS
// repo N nested at P/code/n (merge dev, its own .lets, no .task-dev), an unrelated
// LETS repo U and an unrelated plain repo Z. HOME is a temp dir (repoWithLets).
type nestedFixture struct{ P, N, U, Z string }

func nestedRepos(t *testing.T) nestedFixture {
	t.Helper()
	f := nestedFixture{P: repoWithLets(t, "")}
	f.N = filepath.Join(f.P, "code", "n")
	if err := os.MkdirAll(f.N, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "dev"}, {"-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "--allow-empty", "-m", "i"}} {
		if out, err := exec.Command("git", append([]string{"-C", f.N}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.MkdirAll(filepath.Join(f.N, ".lets", "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.N, ".lets", ".env"), []byte("LETS_MERGE_BRANCH=dev\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.U = siblingRepo(t)
	f.Z = gitRepo(t)
	return f
}

// lastSeenWritten reports whether root's last-seen directory holds any file.
func lastSeenWritten(root string) bool {
	files, _ := filepath.Glob(filepath.Join(peersDir(root), "last", "*.last"))
	return len(files) > 0
}

func who(t *testing.T, o WhoOptions) *WhoResult {
	t.Helper()
	res, err := Who(context.Background(), o)
	if err != nil || !res.OK {
		t.Fatalf("who: %+v %v", res, err)
	}
	return res
}

// One row per live session of the machine; this repo's rows (worktrees included)
// carry the branch's task and orc binding - never the merge-branch file's - and none
// of the old role / Orca fields.
func TestWho_RowsFromRegistry(t *testing.T) {
	repo := repoWithLets(t, "orca") // the launcher no longer matters: who never consults Orca
	wt := linkedWorktree(t, repo, "feature/w1")
	elsewhere := gitRepo(t)
	taskState(t, repo, "feature/w1", "task: lets-abc\norc: MAIN-LETS\n")
	taskState(t, repo, "main", "task: lets-trunk\norc: SOMEONE\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}, {102, sidWork, "W1", wt}, {103, sidWork, "W1", wt}, {104, sidFable, "OTHER", elsewhere}})

	res := who(t, WhoOptions{Cwd: wt})
	if len(res.Peers) != 3 || res.RepoSlug != peername.RepoSlug(repo) || res.RepoSlug == "" {
		t.Fatalf("rows: %+v slug=%q", res.Peers, res.RepoSlug)
	}
	w := peerBySession(res.Peers, sidWork)
	if w == nil || w.Name != "W1" || w.Branch != "feature/w1" || w.Task != "lets-abc" || w.Orc != "MAIN-LETS" || w.Alive != "alive" || w.Session6 != sidWork[:6] {
		t.Errorf("worker row: %+v", w)
	}
	if m := peerBySession(res.Peers, sidMain); m == nil || m.Branch != "main" || m.Task != "" || m.Orc != "" {
		t.Errorf("the merge-branch file is never a row's binding: %+v", m)
	}
	if o := peerBySession(res.Peers, sidFable); o == nil || o.Relation != "none" || o.InRepo || o.RepoRoot != elsewhere || o.Branch != "" || o.Task != "" || o.LastActivity != "" {
		t.Errorf("another repo's session is listed, never enriched: %+v", o)
	}
	if w.RepoRoot != repo || w.Relation != "same" || !w.InRepo {
		t.Errorf("a worktree session belongs to this repo: %+v", w)
	}
	b, _ := json.Marshal(res.Peers)
	for _, gone := range []string{`"role"`, `"send"`, `"via"`, `"terminal_id"`, `"reason"`, `"repo"`} {
		if strings.Contains(string(b), gone) {
			t.Errorf("who must not fill %s any more: %s", gone, b)
		}
	}
}

func TestWho_SelfExcludeAndOrc(t *testing.T) {
	repo := repoWithLets(t, "")
	wt := linkedWorktree(t, repo, "feature/w1")
	taskState(t, repo, "feature/w1", "task: lets-abc\norc: MAIN-LIC\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-PWA", repo}, {102, sidFable, "MAIN-LIC", repo}, {103, sidWork, "W1", wt}})
	res := who(t, WhoOptions{Cwd: repo, Orc: "MAIN-LIC"})
	if len(res.Peers) != 1 || res.Peers[0].Session != sidWork {
		t.Errorf("--orc keeps the sessions bound to it: %+v", res.Peers)
	}
	res = who(t, WhoOptions{Cwd: repo, Session: sidWork, ExcludeSession: sidWork})
	if res.Self == nil || res.Self.Session != sidWork || peerBySession(res.Peers, sidWork) != nil || len(res.Peers) != 2 {
		t.Errorf("self lookup + exclude: %+v", res)
	}
}

// A recorded name is the orchestrator, with its record's scope and standing; while a
// recorded name is live the <repo>-orc convention counts for nothing.
func TestWho_RecordedOrchestrators(t *testing.T) {
	repo := repoWithLets(t, "")
	taskState(t, repo, "main", "orchestrator: MAIN-LETS scope=docs standing=on\norchestrator: MAIN-ETH standing=off\norchestrator: MAIN-GONE\n")
	conv := peername.Orchestrator(peername.RepoSlug(repo), "")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}, {102, sidFable, "MAIN-ETH", repo}, {103, sidWork, conv, repo}})
	res := who(t, WhoOptions{Cwd: repo})
	m, e, c := peerBySession(res.Peers, sidMain), peerBySession(res.Peers, sidFable), peerBySession(res.Peers, sidWork)
	if m == nil || !m.Orchestrator || m.Scope != "docs" || !m.Standing {
		t.Errorf("recorded with standing on: %+v", m)
	}
	if e == nil || !e.Orchestrator || e.Standing {
		t.Errorf("recorded with standing off: %+v", e)
	}
	if c == nil || c.Orchestrator {
		t.Errorf("the convention must not count while a recorded name is live: %+v", c)
	}
	if !res.Peers[0].Orchestrator || !res.Peers[1].Orchestrator || res.Peers[2].Orchestrator {
		t.Errorf("orchestrators sort first: %+v", res.Peers)
	}
	for _, p := range res.Peers {
		if p.Name == "MAIN-GONE" {
			t.Errorf("a recorded name with no process is never a row: %+v", p)
		}
	}
	if len(res.NotRunning) != 1 || res.NotRunning[0].Name != "MAIN-GONE" {
		t.Errorf("not_running: %+v", res.NotRunning)
	}
}

// With no recorded name live, <repo>-orc[-scope] is an orchestrator (scope from the
// name, standing off); a name that only starts like it is not.
func TestWho_ConventionFallback(t *testing.T) {
	repo := repoWithLets(t, "")
	taskState(t, repo, "main", "orchestrator: MAIN-GONE standing=on\n")
	slug := peername.RepoSlug(repo)
	claudeHome(t, []regRow{{101, sidMain, peername.Orchestrator(slug, "docs"), repo}, {102, sidFable, slug + "-orchestra", repo}})
	res := who(t, WhoOptions{Cwd: repo})
	if m := peerBySession(res.Peers, sidMain); m == nil || !m.Orchestrator || m.Scope != "docs" || m.Standing {
		t.Errorf("convention row: %+v", m)
	}
	if f := peerBySession(res.Peers, sidFable); f == nil || f.Orchestrator {
		t.Errorf("not a convention name: %+v", f)
	}
}

// A name another live session carries anywhere on the machine is a duplicate; one
// session under two pids is not.
func TestWho_DuplicateNameMachineWide(t *testing.T) {
	repo := repoWithLets(t, "")
	elsewhere := gitRepo(t)
	claudeHome(t, []regRow{{101, sidMain, "MAIN", repo}, {102, sidFable, "MAIN", elsewhere}, {103, sidWork, "W1", repo}, {104, sidWork, "W1", repo}})
	res := who(t, WhoOptions{Cwd: repo})
	if m := peerBySession(res.Peers, sidMain); m == nil || !m.Duplicate {
		t.Errorf("MAIN is carried in another repo too: %+v", m)
	}
	if w := peerBySession(res.Peers, sidWork); w == nil || w.Duplicate {
		t.Errorf("one session under two pids is not a duplicate: %+v", w)
	}
}

// A session parked into a background job and that job are ONE logical session
// (ccregistry.Snapshot.Named): one row - the continuation - and no duplicate_name.
func TestWho_ParkedContinuationIsOneSession(t *testing.T) {
	repo := repoWithLets(t, "")
	claudeHomeJobs(t, []regRow{{101, sidMain, "MAIN", repo}, {102, sidFable, "MAIN", repo}}, map[int]map[string]any{
		101: {"kind": "interactive", "parkedJobId": "deadbeef"},
		102: {"kind": "bg", "jobId": "deadbeef"},
	})
	res := who(t, WhoOptions{Cwd: repo})
	var named []Peer
	for _, p := range res.Peers {
		if p.Name == "MAIN" {
			named = append(named, p)
		}
	}
	if len(named) != 1 || named[0].Session != sidFable || named[0].Duplicate {
		t.Errorf("a parked session and its continuation: want one row (the continuation), no duplicate: %+v", named)
	}
}

// Every who refreshes the last-seen file of each orchestrator row it lists; a busy
// lock is silent, and a repo without .lets is never written.
func TestWho_RefreshesLastSeen(t *testing.T) {
	repo := repoWithLets(t, "")
	taskState(t, repo, "main", "orchestrator: MAIN-LETS scope=docs\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN-LETS", repo}, {103, sidWork, "W1", repo}})
	peers := peersDir(repo)

	unlock, err := lockPeers(repo, 0)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	who(t, WhoOptions{Cwd: repo})
	unlock()
	if _, err := os.Stat(lastSeenFile(peers, "MAIN-LETS")); !os.IsNotExist(err) || time.Since(start) > 2*time.Second {
		t.Errorf("a busy lock skips the write, briefly: err=%v after %v", err, time.Since(start))
	}

	who(t, WhoOptions{Cwd: repo})
	got := readLastSeen(peers)
	if len(got) != 1 || got[0].Name != "MAIN-LETS" || got[0].Session != sidMain || got[0].Scope != "docs" || got[0].Pid == nil || *got[0].Pid != 101 {
		t.Errorf("last-seen: %+v", got)
	}
	if _, err := os.Stat(lastSeenFile(peers, "W1")); !os.IsNotExist(err) {
		t.Error("only orchestrator rows get a last-seen file")
	}

	bare := gitRepo(t)
	claudeHome(t, []regRow{{101, sidMain, peername.Orchestrator(peername.RepoSlug(bare), ""), bare}})
	who(t, WhoOptions{Cwd: bare})
	if _, err := os.Stat(filepath.Join(bare, ".lets")); !os.IsNotExist(err) {
		t.Error("who must not create .lets in a repo without one")
	}
}

func TestWho_DegradedKeepsRows(t *testing.T) {
	repo := repoWithLets(t, "")
	taskState(t, repo, "main", "orchestrator: MAIN standing=maybe\n")
	claudeHome(t, []regRow{{101, sidMain, "MAIN", repo}}, 199)
	res := who(t, WhoOptions{Cwd: repo})
	reasons := map[string]bool{}
	for _, d := range res.Degraded {
		reasons[d.Reason] = true
	}
	if len(res.Peers) != 1 || !reasons["registry_protocol_unknown"] || !reasons["orchestrator_line_invalid"] {
		t.Errorf("rows kept, both sources named: %+v", res)
	}
	if res.Peers[0].Orchestrator {
		t.Errorf("a malformed record names nobody: %+v", res.Peers[0])
	}
	if _, err := Who(context.Background(), WhoOptions{Cwd: t.TempDir()}); err == nil || err.(*Error).Kind != "not_in_repo" {
		t.Errorf("outside a repo: %v", err)
	}
}

// The hub's view: each Orca repo's live orchestrator rows with repo_index, and its
// stopped recorded orchestrators from last-seen files minus the live ones - without
// writing anything in any repo.
func TestWho_OrcaReposReadOnly(t *testing.T) {
	_ = repoWithLets(t, "orca")
	a, b := siblingRepo(t), siblingRepo(t)
	gone := siblingRepo(t)
	fakeRepos(t, a, gone, b)
	_ = os.RemoveAll(gone)
	taskState(t, a, "main", "orchestrator: LIVE-A standing=on\norchestrator: STOPPED-A\n")
	convB := peername.Orchestrator(peername.RepoSlug(b), "")
	claudeHome(t, []regRow{{101, sidMain, "LIVE-A", a}, {102, sidWork, "WORKER-A", a}, {103, sidFable, convB, b}})
	for _, name := range []string{"LIVE-A", "STOPPED-A", "UNRECORDED-A"} {
		_ = writeLastSeen(peersDir(a), lastSeen{Session: sidFable, Pid: 9, Name: name})
	}
	_ = writeLastSeen(peersDir(b), lastSeen{Session: sidMain, Pid: 8, Name: peername.Orchestrator(peername.RepoSlug(b), "old")})
	_ = writeLastSeen(peersDir(b), lastSeen{Session: sidWork, Pid: 7, Name: "MAIN-OLD"}) // a v0.10.0-era name: listed while b records none
	// a branch task-state and a transcript the hub must never open in another repo
	withBranch(t, "feature/x")
	bindBranch(t, a, "feature/x", "SOMEONE")
	writeTranscript(t, ccregistry.HomeDir(), a, sidMain, assistantText("2026-10-12T12:00:00Z", "private"))
	before := map[string]map[string]string{a: treeState(t, filepath.Join(a, ".lets")), b: treeState(t, filepath.Join(b, ".lets"))}

	res := who(t, WhoOptions{OrcaRepos: true})
	if len(res.Peers) != 2 {
		t.Fatalf("only orchestrator rows: %+v", res.Peers)
	}
	if p := peerBySession(res.Peers, sidMain); p == nil || p.RepoIndex == nil || *p.RepoIndex != 0 || !p.Standing {
		t.Errorf("repo a: %+v", p)
	}
	for _, p := range res.Peers {
		if p.Branch != "" || p.Task != "" || p.Orc != "" || p.LastActivity != "" {
			t.Errorf("hub rows classify only - no branch, task-state or transcript read in another repo: %+v", p)
		}
	}
	if p := peerBySession(res.Peers, sidFable); p == nil || p.RepoIndex == nil || *p.RepoIndex != 2 {
		t.Errorf("repo b (convention): %+v", p)
	}
	var stopped []string
	for _, lo := range res.LastOrchestrators {
		stopped = append(stopped, lo.Name)
		if lo.RepoIndex == nil {
			t.Errorf("a stopped orchestrator carries its repo_index: %+v", lo)
		}
	}
	if strings.Join(stopped, ",") != "STOPPED-A,MAIN-OLD,"+peername.Orchestrator(peername.RepoSlug(b), "old") {
		t.Errorf("stopped = %v", stopped)
	}
	named := false
	for _, d := range res.Degraded {
		named = named || (d.Source == "repo" && d.Reason == "repo_invalid" && d.Detail == filepath.Base(filepath.Dir(gone)))
	}
	if !named || len(res.Repos) != 3 {
		t.Errorf("an unreadable repo degrades by name: %+v", res.Degraded)
	}
	for dir, st := range before {
		after := treeState(t, filepath.Join(dir, ".lets"))
		if len(after) != len(st) {
			t.Errorf("%s changed: %d -> %d entries", dir, len(st), len(after))
		}
		for p, s := range st {
			if after[p] != s {
				t.Errorf("%s changed", p)
			}
		}
	}

	old := listOrcaRepos
	listOrcaRepos = func(context.Context) (*orcacmd.ReposInfo, *orcacmd.Failure) {
		return &orcacmd.ReposInfo{Reason: "orca_unavailable"}, &orcacmd.Failure{Reason: "orca_unavailable"}
	}
	t.Cleanup(func() { listOrcaRepos = old })
	if res := who(t, WhoOptions{OrcaRepos: true}); len(res.Degraded) != 1 || res.Degraded[0].Reason != "orca_unavailable" {
		t.Errorf("Orca unavailable: %+v", res.Degraded)
	}
}

// The lets-v936k case from the nested repo: the parent's orchestrator is listed as a
// related, enriched row; an unrelated project's orchestrator is listed bare; a
// session in a plain repo is listed; nothing of the unrelated repos is read beyond
// their merge-branch records.
func TestWho_NestedSeesParent(t *testing.T) {
	f := nestedRepos(t)
	recordOrchestrators(t, f.P, "orchestrator: MAIN-P standing=on\n")
	recordOrchestrators(t, f.U, "orchestrator: MAIN-U standing=on\n")
	if err := os.WriteFile(filepath.Join(f.N, ".lets", "sessions", ".task-dev"), []byte("orchestrator: MAIN-N\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var branchCalls []string
	old := branchOf
	branchOf = func(_ context.Context, cwd string) string { branchCalls = append(branchCalls, cwd); return "feature/x" }
	t.Cleanup(func() { branchOf = old })
	merges := map[string]int{}
	oldMerge := mergeBranchOf
	mergeBranchOf = func(ctx context.Context, root string) (string, bool) { merges[root]++; return oldMerge(ctx, root) }
	t.Cleanup(func() { mergeBranchOf = oldMerge })
	claudeHome(t, []regRow{{1, sidM, "MAIN-P", f.P}, {2, sidN, "MAIN-U", f.U}, {3, sidO, "PLAIN", f.Z}, {4, sidW, "LEAD", f.N}, {5, sidFable, "MAIN-N", f.N}})

	res := who(t, WhoOptions{Cwd: f.N})
	p, u, z := peerBySession(res.Peers, sidM), peerBySession(res.Peers, sidN), peerBySession(res.Peers, sidO)
	if p == nil || !p.Orchestrator || p.Relation != "parent" || p.InRepo || !p.Standing || p.Branch != "feature/x" {
		t.Errorf("the parent's orchestrator: %+v", p)
	}
	if u == nil || !u.Orchestrator || u.Relation != "none" || u.Standing || u.Branch != "" {
		t.Errorf("an unrelated orchestrator is listed bare, never standing: %+v", u)
	}
	if z == nil || z.Orchestrator || z.Relation != "none" {
		t.Errorf("a plain repo's session: %+v", z)
	}
	for _, c := range branchCalls {
		if c == f.U || c == f.Z {
			t.Errorf("an unrelated row was enriched: branchOf(%s)", c)
		}
	}
	if merges[f.Z] != 0 || merges[f.U] != 1 {
		t.Errorf("records read only from LETS repos, each once: %v", merges)
	}
	if lastSeenWritten(f.P) || lastSeenWritten(f.U) {
		t.Errorf("a call from N wrote another project's last-seen files")
	}
	// K10 in the caller's own directory: only N's orchestrator, never MAIN-P / MAIN-U
	var names []string
	for _, lo := range readLastSeen(peersDir(f.N)) {
		names = append(names, lo.Name)
	}
	if len(names) != 1 || names[0] != "MAIN-N" {
		t.Errorf("N's last-seen files hold only its own orchestrator: %v", names)
	}
}

// Codex r1: two live processes share one session id (`claude -r` beside a running
// original) under different names and repos. Machine-wide, the unrelated entry listed
// first must not hide the related orchestrator - from who, from resolution, or from
// the sender check.
func TestWho_SharedSessionAcrossRepos(t *testing.T) {
	f := nestedRepos(t)
	withBranch(t, "feature/x")
	recordOrchestrators(t, f.P, "orchestrator: MAIN-P\n")
	// pid 1 sorts first in the registry glob: the unrelated process comes first
	claudeHome(t, []regRow{{1, sidM, "STRAY", f.U}, {2, sidM, "MAIN-P", f.P}, {3, sidW, "LEAD", f.N}})
	res := who(t, WhoOptions{Cwd: f.N})
	var stray, mainP bool
	for _, p := range res.Peers {
		stray = stray || (p.Name == "STRAY" && p.Relation == "none")
		mainP = mainP || (p.Name == "MAIN-P" && p.Orchestrator && p.Relation == "parent")
	}
	if !stray || !mainP {
		t.Fatalf("both processes of one session id are rows: %+v", res.Peers)
	}
	r, _ := orcEnv(t, f.N, sidW)
	if r.Source != "single" || r.Target == nil || r.Target.Name != "MAIN-P" {
		t.Errorf("resolution: %+v", r)
	}
	s, err := Sender(context.Background(), f.N, StandingProbe{FromName: "MAIN-P", FromAddr: "uds:/tmp/cc-socks/2.sock"})
	if err != nil || !s.SenderOK || s.Name != "MAIN-P" {
		t.Errorf("sender: %+v %v", s, err)
	}
}

// Codex r2: the CALLER shares its session id with an unrelated recorded orchestrator.
// The caller's identity is its own row in its own repo: never source=self toward the
// foreign process, never its record; the parent still resolves.
func TestWho_CallerSharesSessionWithForeignOrchestrator(t *testing.T) {
	f := nestedRepos(t)
	withBranch(t, "feature/x")
	recordOrchestrators(t, f.P, "orchestrator: MAIN-P\n")
	recordOrchestrators(t, f.U, "orchestrator: FOREIGN standing=on\n")
	// pid 9 sorts last in the registry glob ("9.json" after "1.json", "2.json"): the
	// caller W comes first, the foreign process with the caller's session id last
	claudeHome(t, []regRow{{1, sidM, "MAIN-P", f.P}, {2, sidW, "W", f.N}, {9, sidW, "FOREIGN", f.U}})
	// N records FOREIGN too (c3-F2): a foreign identity WOULD then yield a
	// self_record named FOREIGN, so the self_record assertions below can fail
	writeRecords(t, f.N, "dev", "orchestrator: FOREIGN standing=on\n")
	res := who(t, WhoOptions{Cwd: f.N, Session: sidW})
	if res.Self == nil || res.Self.Name != "W" || res.Self.Relation != "same" {
		t.Fatalf("self: %+v", res.Self)
	}
	r, env := orcEnv(t, f.N, sidW)
	if r.Source != "single" || r.Target == nil || r.Target.Name != "MAIN-P" {
		t.Errorf("resolution: %+v", r)
	}
	if sr := env["self_record"]; sr != nil {
		t.Errorf("the foreign process's record is not the caller's: %v", sr)
	}

	// Codex r3: the caller's own row is absent, a foreign orchestrator holds its session
	// id - fail closed: no foreign Self, no SelfRecord, no source=self; the parent still
	// resolves through the tiers.
	claudeHome(t, []regRow{{1, sidM, "MAIN-P", f.P}, {9, sidW, "FOREIGN", f.U}})
	res = who(t, WhoOptions{Cwd: f.N, Session: sidW})
	if res.Self != nil {
		t.Errorf("no caller row - no Self: %+v", res.Self)
	}
	r, env = orcEnv(t, f.N, sidW)
	if r.Source != "single" || r.Target == nil || r.Target.Name != "MAIN-P" {
		t.Errorf("caller row absent: %+v", r)
	}
	if sr := env["self_record"]; sr != nil {
		t.Errorf("caller row absent: no self_record: %v", sr)
	}
	// standingFromWorker's caller identity is callerEntry too: the foreign process's
	// name and N's record of it never make this session the orchestrator FOREIGN.
	w, err := Who(context.Background(), WhoOptions{Cwd: f.N, Orc: "FOREIGN", Session: sidW, Probe: StandingProbe{FromName: "MAIN-P", FromAddr: sock(1)}})
	if err != nil || !w.OK {
		t.Fatalf("who --orc FOREIGN: %+v %v", w, err)
	}
	checkStanding(t, "caller row absent", standingEnv(t, w), false, "no_self_record")
}

// A repo's records classify only its own rows: an unrelated session carrying a
// recorded name of ours, or our convention name, is not our orchestrator.
func TestWho_RecordsClassifyOwnRepoOnly(t *testing.T) {
	f := nestedRepos(t)
	recordOrchestrators(t, f.P, "orchestrator: MAIN-P\n")
	conv := peername.Orchestrator(peername.RepoSlug(f.P), "")
	claudeHome(t, []regRow{{1, sidM, "MAIN-P", f.U}, {2, sidN, conv, f.Z}})
	res := who(t, WhoOptions{Cwd: f.P})
	for _, sid := range []string{sidM, sidN} {
		if r := peerBySession(res.Peers, sid); r == nil || r.Orchestrator {
			t.Errorf("an unrelated session classified as ours: %+v", r)
		}
	}
}

// From the parent, `who --orc MAIN-P` lists the nested lead bound to it: the lead's
// orc: is read from the NESTED repo's .lets, not the caller's.
func TestWho_OrcFindsNestedLead(t *testing.T) {
	f := nestedRepos(t)
	recordOrchestrators(t, f.P, "orchestrator: MAIN-P\n")
	wt := linkedWorktree(t, f.N, "feature/x")
	taskState(t, f.N, "feature/x", "task: lets-abc\norc: MAIN-P\n")
	claudeHome(t, []regRow{{1, sidM, "MAIN-P", f.P}, {4, sidW, "LEAD", wt}})
	res := who(t, WhoOptions{Cwd: f.P, Orc: "MAIN-P"})
	if len(res.Peers) != 1 || res.Peers[0].Name != "LEAD" || res.Peers[0].Relation != "nested" || res.Peers[0].Task != "lets-abc" {
		t.Fatalf("bound rows: %+v", res.Peers)
	}
	if !lastSeenWritten(f.P) {
		t.Errorf("the caller's own orchestrator row still refreshes its last-seen file")
	}
}

// An exhausted budget skips other repos' records loudly and keeps every row.
func TestWho_BudgetSkipsOtherRepos(t *testing.T) {
	f := nestedRepos(t)
	recordOrchestrators(t, f.U, "orchestrator: MAIN-U\n")
	claudeHome(t, []regRow{{2, sidN, "MAIN-U", f.U}, {4, sidW, "LEAD", f.N}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	v := loadNameView(ctx, f.N)
	found := false
	for _, d := range v.degraded {
		if d.Source == "repo" && d.Reason == "budget_exhausted" {
			found = true
		}
	}
	if !found || len(v.rows) != 2 {
		t.Errorf("degraded %+v, rows %+v", v.degraded, v.rows)
	}
}

// c3-F1: the caller's own merge-branch is resolved outside the budget; a foreign LETS
// repo whose merge-branch fallback the deadline cut is skipped with
// repo/budget_exhausted, its orchestrator unclassified - never read from a guessed
// `main`.
func TestWho_ForeignMergeBranchCutIsSkipped(t *testing.T) {
	f := nestedRepos(t)
	recordOrchestrators(t, f.U, "orchestrator: MAIN-U\n")
	writeRecords(t, f.N, "dev", "orchestrator: MAIN-N\n")
	callerDeadline := true
	old := mergeBranchOf
	mergeBranchOf = func(ctx context.Context, root string) (string, bool) {
		if root == f.U {
			return "", false
		}
		if root == f.N {
			_, callerDeadline = ctx.Deadline()
		}
		return old(ctx, root)
	}
	t.Cleanup(func() { mergeBranchOf = old })
	claudeHome(t, []regRow{{2, sidN, "MAIN-U", f.U}, {5, sidFable, "MAIN-N", f.N}, {4, sidW, "LEAD", f.N}})
	res := who(t, WhoOptions{Cwd: f.N})
	found := false
	for _, d := range res.Degraded {
		if d.Source == "repo" && d.Reason == "budget_exhausted" && d.Detail == peername.RepoSlug(f.U) {
			found = true
		}
	}
	if !found {
		t.Errorf("a cut foreign merge-branch is named in degraded[]: %+v", res.Degraded)
	}
	if u := peerBySession(res.Peers, sidN); u == nil || u.Orchestrator {
		t.Errorf("the skipped repo's orchestrator is not classified: %+v", u)
	}
	if n := peerBySession(res.Peers, sidFable); n == nil || !n.Orchestrator {
		t.Errorf("the caller's own records are still read: %+v", n)
	}
	if callerDeadline {
		t.Error("the caller's own merge-branch must be resolved without a deadline")
	}
}

// Codex branch review r1: a caller inside a submodule resolves like its peers - the
// superproject - so its own row is `same`, Self is found, the sender check sees
// this project and Tail keeps the superproject's sessions. Real git.
func TestWho_SubmoduleCaller(t *testing.T) {
	super := repoWithLets(t, "")
	subSrc := gitRepo(t)
	for _, args := range [][]string{
		{"-c", "protocol.file.allow=always", "submodule", "add", "-q", subSrc, "sub"},
		{"-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "-m", "sub"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", super}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	sub := filepath.Join(super, "sub")
	claudeHome(t, []regRow{{1, sidM, "MAIN", super}, {3, sidW, "W", sub}})

	if root, e := mainRootOf(sub); e != nil || root != super {
		t.Fatalf("mainRootOf(%s) = %q %+v, want %s", sub, root, e, super)
	}
	res := who(t, WhoOptions{Cwd: sub, Session: sidW})
	if res.Self == nil || res.Self.Name != "W" || res.Self.Relation != "same" || !res.Self.InRepo {
		t.Errorf("self: %+v", res.Self)
	}
	if m := peerBySession(res.Peers, sidM); m == nil || m.Relation != "same" {
		t.Errorf("the superproject's session: %+v", m)
	}
	s, err := Sender(context.Background(), sub, StandingProbe{FromName: "MAIN", FromAddr: sock(1)})
	if err != nil || !s.SenderOK || !s.InRepo || s.Relation != "same" {
		t.Errorf("sender: %+v %v", s, err)
	}
	tr, err := Tail(context.Background(), TailOptions{Cwd: sub, Name: "MAIN"})
	if tr.Error != nil && tr.Error.Kind == "peer_not_found" {
		t.Errorf("tail must find the superproject's session: %+v %v", tr, err)
	}
}

// lets-pvqlo: repositories A and B share one store (B/.lets -> A/.lets), each with a
// session on feature/x. Each row carries its OWN task-state - B's never A's - so a
// binding written in A cannot make B's worker pass the standing check.
func TestWho_SharedStoreOwnTaskState(t *testing.T) {
	a := repoWithLets(t, "")
	b := gitRepo(t)
	if err := os.Symlink(filepath.Join(a, ".lets"), filepath.Join(b, ".lets")); err != nil {
		t.Fatal(err)
	}
	wtA := linkedWorktree(t, a, "feature/x")
	wtB := linkedWorktree(t, b, "feature/x")
	for _, w := range []struct{ repo, task, orc string }{{a, "lets-aaa", "MAIN-LETS"}, {b, "lets-bbb", "OTHER-ORC"}} {
		if _, err := taskstate.MergeWrite(filepath.Join(w.repo, ".lets"), "feature-x", taskstate.WriteOpts{Create: true, Set: map[string]string{"task": w.task, "orc": w.orc}}); err != nil {
			t.Fatal(err)
		}
	}
	recordOrchestrators(t, a, "orchestrator: MAIN-LETS standing=on\n")
	const pidA, pidB = 211, 212
	claudeHome(t, []regRow{{pidOrc, sidM, "MAIN-LETS", a}, {pidA, sidW, "WA", wtA}, {pidB, sidN, "WB", wtB}})

	res := who(t, WhoOptions{Cwd: a})
	wa, wb := peerBySession(res.Peers, sidW), peerBySession(res.Peers, sidN)
	if wa == nil || wa.Task != "lets-aaa" || wa.Orc != "MAIN-LETS" {
		t.Errorf("A's worker row: %+v", wa)
	}
	if wb == nil || wb.Relation != relSharedLets || wb.Task != "lets-bbb" || wb.Orc != "OTHER-ORC" {
		t.Errorf("B's worker row must carry B's own task-state: %+v", wb)
	}

	probe := who(t, WhoOptions{Cwd: a, Orc: "MAIN-LETS", Caller: sidM, Probe: StandingProbe{FromName: "WB", FromAddr: sock(pidB)}})
	checkStanding(t, "B's worker against A's orchestrator", standingEnv(t, probe), false, "not_bound_here")
	probe = who(t, WhoOptions{Cwd: a, Orc: "MAIN-LETS", Caller: sidM, Probe: StandingProbe{FromName: "WA", FromAddr: sock(pidA)}})
	checkStanding(t, "A's bound worker", standingEnv(t, probe), true, "")
}

// mainRootOf names why the caller could not place itself - not_in_repo (git said
// so), git_timeout, git_failed (git's own diagnostic) - exit 10 each, and the three
// verbs that stop on it carry the remediation in the serialized error.
func TestMainRootOf_Kinds(t *testing.T) {
	_, e := mainRootOf(t.TempDir())
	if e == nil || e.Kind != "not_in_repo" || e.Code != ExitNotInRepo {
		t.Errorf("a plain dir: %+v", e)
	}

	if os.Geteuid() == 0 {
		t.Log("running as root: an unreadable dir is readable - git_failed checked through the seam only")
	} else {
		locked := filepath.Join(t.TempDir(), "locked")
		if err := os.Mkdir(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		_, e = mainRootOf(locked)
		if e == nil || e.Kind != "git_failed" || e.Code != ExitNotInRepo || !strings.Contains(e.Remediation, "git could not read this directory (") {
			t.Errorf("an unreadable dir: %+v", e)
		}
	}

	repo := repoWithLets(t, "")
	claudeHome(t, nil)
	for _, c := range []struct {
		err        error
		kind, want string
	}{
		{gitutil.ErrGitTimeout, "git_timeout", "git did not answer within 2 s - retry"},
		{errors.New("exit status 128: fatal: detected dubious ownership"), "git_failed", "git could not read this directory (exit status 128: fatal: detected dubious ownership) - check that it exists, is readable and is a repository git trusts (safe.directory)"},
		{&exec.Error{Name: "git", Err: exec.ErrNotFound}, "git_failed", "git is not installed or not on PATH - install it"},
	} {
		old := projectRootOf
		projectRootOf = func(string, time.Duration) (string, error) { return "", c.err }
		_, e := mainRootOf(repo)
		if e == nil || e.Kind != c.kind || e.Code != ExitNotInRepo || e.Remediation != c.want {
			t.Errorf("%s: %+v", c.kind, e)
		}
		boundaries := map[string]func() (any, error){
			"who":          func() (any, error) { return Who(context.Background(), WhoOptions{Cwd: repo}) },
			"orchestrator": func() (any, error) { return Orchestrator(context.Background(), repo, sidWork) },
			"tail":         func() (any, error) { return Tail(context.Background(), TailOptions{Cwd: repo, Name: "W"}) },
		}
		for verb, run := range boundaries {
			res, err := run()
			if pe, ok := err.(*Error); !ok || pe.ExitCode() != ExitNotInRepo || pe.Kind != c.kind {
				t.Errorf("%s %s: err=%v", verb, c.kind, err)
			}
			b, _ := json.Marshal(res)
			var env struct {
				OK    bool                               `json:"ok"`
				Error struct{ Kind, Remediation string } `json:"error"`
			}
			_ = json.Unmarshal(b, &env)
			if env.OK || env.Error.Kind != c.kind || env.Error.Remediation != c.want {
				t.Errorf("%s %s: serialized %s", verb, c.kind, b)
			}
		}
		projectRootOf = old
	}
}
