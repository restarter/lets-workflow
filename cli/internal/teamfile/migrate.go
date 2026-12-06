package teamfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/restarter/lets-workflow/cli/internal/fsutil"
)

// ErrMigrateBusy: another process holds the team file's migration lock; nothing was
// written and the next session start retries.
var ErrMigrateBusy = errors.New("team file migration busy")

// The "Owner approves" lines past templates wrote into section 1, byte for byte
// (plugins/lets/templates/team.md:28 at 8edfea9, d0bd237 and 8c4d112).
const (
	w1 = "- **Owner approves** in the lead's pane: the plan, the start of code, every commit, push, PR, tracker write, anything external."
	w2 = "- **Owner approves** in the lead's pane what the core rules' `## Gates` table lists at `LETS_GATES` - the plan and the start of code always."
	w3 = "- **Owner approves** in the lead's pane what the core rules' `## Gates` table lists at `LETS_GATES`, and - by the core rules' Development Workflow - the plan and the start of code always."
)

// staleMandates are the "Owner approves" lines past templates wrote into section 1
// (W1-W3). The rule now lives in protocol/roles.md ## Team flow; the line is removed.
// Exact, whole-line matches only: a line the owner edited is never touched.
var staleMandates = []string{w1, w2, w3}

// mandateMessage is what Migrate reports for each removed line.
var mandateMessage = map[string]string{
	w1: `removed the old "Owner approves" line - approvals now follow LETS_GATES and protocol/roles.md ## Team flow (fewer asks than the old line at standard / minimal)`,
	w2: `removed the "Owner approves" line - the rule is in protocol/roles.md ## Team flow`,
	w3: `removed the "Owner approves" line - the rule is in protocol/roles.md ## Team flow`,
}

// Migrate removes the known stale mandate lines from the team file's body and says
// what it removed (nil when nothing). The frontmatter is never touched. Atomic write.
//
// The read -> transform -> write runs under a per-team lock,
// <teamsDir>/.<team>.migrate.lock, taken without waiting: held -> ErrMigrateBusy
// and nothing written. The lock serialises hooks; it cannot stop a model's Edit,
// so the caller runs Migrate only when no other live lead session can be writing.
func Migrate(teamsDir, team string) ([]string, error) {
	if !ValidName(team) {
		return nil, errors.New("invalid team name " + team)
	}
	lf, err := os.OpenFile(filepath.Join(teamsDir, "."+team+".migrate.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer func() { _ = lf.Close() }()
	if err := fsutil.TryLockFile(lf, time.Time{}); err != nil {
		if errors.Is(err, fsutil.ErrLockBusy) {
			return nil, ErrMigrateBusy
		}
		return nil, err
	}
	defer func() { _ = fsutil.UnlockFile(lf) }()

	path := filepath.Join(teamsDir, team+".md")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(data), "\n")
	body := bodyStart(lines)
	stale := map[string]bool{}
	for _, m := range staleMandates {
		stale[m] = true
	}
	out := make([]string, 0, len(lines))
	var msgs []string
	for i, l := range lines {
		if i >= body && stale[l] {
			msgs = append(msgs, mandateMessage[l])
			continue
		}
		out = append(out, l)
	}
	if len(msgs) == 0 {
		return nil, nil
	}
	if err := fsutil.AtomicWriteBytes(path, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return nil, err
	}
	return msgs, nil
}

// bodyStart is the index of the first line after the frontmatter block (the first
// line `---` to the next `---`); 0 when the file opens without one. A frontmatter
// that never closes leaves no body: nothing is migrated.
func bodyStart(lines []string) int {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return i + 1
		}
	}
	return len(lines)
}
