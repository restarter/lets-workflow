package teamfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/fsutil"
)

const migrateFM = "---\nteam: \"snake\"\nworktree: \"/w/team_snake\"\nlead_name: \"snake-lead\"\n---\n"

// l3 is the section-6 lead paragraph of an older team file (today's snake.md shape):
// history, never migrated.
const l3 = "**The lead** delegates code and doc changes to implementers by default, through `member-run`: `/lets:execute` (in a team worktree it runs implementers by default) or `/lets:team spawn implementer`. It edits a file itself when that is the better move - a small fix, a rebase conflict, a command step that writes one (`/lets:done`'s CHANGELOG entry) - or when the owner asks. The lead writes this file and `.lets/` artefacts, and commits what the check accepted. It keeps its context lean by routing, not doing: a repo fact or a mechanical check to the explorer, a claim that meets the CLAIM bar to the skeptic, a plan change to the architect. Idle teammates are the normal state: it never stops or dismisses a teammate without the owner's explicit word - a dismissed member is never messaged again. Other leads and the orchestrator: through `/lets:orc`."

func migrateFile(t *testing.T, body string) (dir, path string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, "snake.md")
	if err := os.WriteFile(path, []byte(migrateFM+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func TestMigrate_RemovesEachStaleMandate(t *testing.T) {
	for name, c := range map[string]struct{ line, msg string }{
		"W1": {w1, "approvals now follow LETS_GATES"},
		"W2": {w2, "the rule is in protocol/roles.md ## Team flow"},
		"W3": {w3, "the rule is in protocol/roles.md ## Team flow"},
	} {
		t.Run(name, func(t *testing.T) {
			body := "## 1. Charter\n\n- **Lead:** x\n" + c.line + "\n\n## 2. Workspace\n"
			dir, path := migrateFile(t, body)
			msgs, err := Migrate(dir, "snake")
			if err != nil || len(msgs) != 1 || !strings.Contains(msgs[0], c.msg) {
				t.Fatalf("msgs=%v err=%v", msgs, err)
			}
			got, _ := os.ReadFile(path)
			want := migrateFM + "## 1. Charter\n\n- **Lead:** x\n\n## 2. Workspace\n"
			if string(got) != want {
				t.Errorf("file:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// W1 plus the old lead paragraph: W1 goes, the paragraph stays; a second run finds
// nothing and writes nothing; the frontmatter bytes never change.
func TestMigrate_KeepsLeadParagraphAndIsIdempotent(t *testing.T) {
	dir, path := migrateFile(t, "## 1. Charter\n"+w1+"\n\n## 6. Boundaries\n\n"+l3+"\n")
	msgs, err := Migrate(dir, "snake")
	if err != nil || len(msgs) != 1 {
		t.Fatalf("first run: %v %v", msgs, err)
	}
	got, _ := os.ReadFile(path)
	if strings.Contains(string(got), w1) || !strings.Contains(string(got), l3+"\n") || !strings.HasPrefix(string(got), migrateFM) {
		t.Errorf("after the first run:\n%s", got)
	}
	fi1, _ := os.Stat(path)
	msgs, err = Migrate(dir, "snake")
	again, _ := os.ReadFile(path)
	fi2, _ := os.Stat(path)
	if msgs != nil || err != nil || !bytes.Equal(got, again) || !fi1.ModTime().Equal(fi2.ModTime()) {
		t.Errorf("second run: msgs=%v err=%v changed=%v", msgs, err, !bytes.Equal(got, again))
	}
}

// Only exact whole body lines: a hand-written variant, an indented W1 and a W1 in
// the frontmatter block are never touched.
func TestMigrate_OnlyExactBodyLines(t *testing.T) {
	for name, content := range map[string]string{
		"hand-written": migrateFM + "- **Owner approves** push, PR, merge only on the owner's word\n",
		"indented":     migrateFM + "  " + w1 + "\n",
		"frontmatter":  "---\nteam: \"snake\"\n" + w1 + "\nworktree: \"/w\"\n---\nbody\n",
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "snake.md")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		msgs, err := Migrate(dir, "snake")
		got, _ := os.ReadFile(path)
		if msgs != nil || err != nil || string(got) != content {
			t.Errorf("%s: msgs=%v err=%v file:\n%s", name, msgs, err, got)
		}
	}
}

// The lock already held: ErrMigrateBusy, the file unchanged.
func TestMigrate_LockBusy(t *testing.T) {
	dir, path := migrateFile(t, w1+"\n")
	before, _ := os.ReadFile(path)
	lf, err := os.OpenFile(filepath.Join(dir, ".snake.migrate.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lf.Close() }()
	if err := fsutil.TryLockFile(lf, time.Time{}); err != nil {
		t.Fatal(err)
	}
	msgs, err := Migrate(dir, "snake")
	after, _ := os.ReadFile(path)
	if !errors.Is(err, ErrMigrateBusy) || msgs != nil || !bytes.Equal(before, after) {
		t.Errorf("busy: msgs=%v err=%v changed=%v", msgs, err, !bytes.Equal(before, after))
	}
}
