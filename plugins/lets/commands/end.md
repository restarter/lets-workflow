---
description: End a work session - a settlement pass that reconciles uncommitted / unpushed work + session context into git, the tracker, and a session snapshot file. --session (aliases --snapshot, --pre-compact, --compact) skips settlement and only writes the shared snapshot, keeping the session going.
argument-hint: "[--session]"
---

# Session End

End a work session cleanly. `/lets:end` is a **settlement pass**: it reconciles the volatile session state (uncommitted changes, unpushed commits, in-conversation context) into durable stores (git remote, the tracker, a session-snapshot file) so the window can close - or compact - without losing anything.

**This is NOT task completion.** Use `/lets:done` to finish a TASK; `/lets:end` ends a SESSION.

**Invariant:** `/lets:end` only READS the `.task-<slug>` `session:` boundary - it NEVER writes it. The boundary writers are `take-task` (at `/lets:start`) and the SessionStart hook (refresh on a genuinely new session). End mutating the boundary was the old `--fast` divergence bug; it stays gone.

> **IMPORTANT:** When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`) and call it as specified - the step's own level branch decides whether it asks at all. Never skip a call a step makes, never substitute a default answer of your own.

## Modes

One settlement core (the default flow); the flags below are separate paths, NOT modifiers of it:

- **(default)** - full settlement pass (Steps 1-3) + worktree hint (Step 4) + the orchestrator leftovers line (Step 5) + a one-line terminal prose hint (Output). Auto-skip keeps it silent on a tidy session.
- **`--session`** (aliases `--snapshot`, `--pre-compact`, `--compact` - one path, four spellings) - a session record on request, **NOT a session end and NOT a settlement pass**. It runs NO settlement (no commit / push / progress / finish offers) - it ONLY writes the shared session snapshot via `session-snapshot` (`kind=session`) and the session continues. Use it to bank the state of a long session, before a `/compact` or not. **Identical to `/lets:note --session`.** See the early-exit at the top of Step 1.

  There is deliberately no second flag for the pre-compaction case. The record it writes is permanent and `/lets:start` reads it back, so the snapshot must describe what HAPPENED, not what the caller intended to do next - and "written mid-session, the session continued" is true whether or not a `/compact` follows. Two flags asserting two intents was the wrong shape for that problem: the honest sentence fixes it, a choice at the call site does not.
- **`--fast`** - DEPRECATED. It now runs the default flow (which already stays silent when there is nothing to settle). Emit one line - `--fast is deprecated; running the unified /lets:end (it auto-skips when there's nothing to settle).` - then proceed as default. (Accepted for one release; removal is a follow-up.)

## Step 1: Detect (silent)

**Snapshot-only early exit (runs BEFORE any settlement detection):** if invoked with `--session`, `--snapshot`, `--pre-compact` or `--compact`, do NOT run the settlement detect/settle steps. Delegate straight to the snapshot primitive - `Skill(skill: "lets:session-snapshot", args: "kind=session pointer=auto")` - then show the `--session` Output and STOP. Byte-identical to `/lets:note --session`. Steps 1-3 below are the DEFAULT (settlement) flow only.

Read all state ONCE, compute which settlements are actionable, prompt nothing here.

First find the active task: use the **detect-task** skill - `Skill(skill: "lets:detect-task")`. (No task -> S2/S3 below auto-skip; main-mode `/lets:end` is a normal, mostly-silent settle.)

Then, **only if detect-task returned a task**, read its STATUS - S2 and S3 both gate on it, and detect-task's own liveness probe runs only on `$LETS_MERGE_BRANCH`, so off the merge-branch nothing here knows the status yet. No task means no read and no id to substitute; skip straight to the state block below:

**Tracker protocol:** `Skill(skill: "lets:protocol-tracker")` before this and any later `lets-tracker` block here, unless its text is in your current context.

```lets-tracker
show task=<task-id>   # returns {id,title,status}; read status
```

`/lets:end` runs once per session, so one tracker round-trip is affordable here - unlike the hot paths detect-task deliberately guards. If `show` is unsupported (`LETS_TRACKER=none`) or fails, say so in ONE line and treat the status as UNKNOWN: S2 and S3 both stand down rather than guess a task's state. A settlement offered on a guessed status is the same class of error as a range reported from an unvalidated boundary.

Then resolve the session boundary through the shared reader - `Skill(skill: "lets:session-boundary")`. It echoes `SESSION_BOUNDARY` / `SESSION_TRUST` / `SESSION_COMMITS` / `SESSION_RANGE_DESC`; read them verbatim and surface its stderr NOTEs. Do NOT re-derive any of it here: the validation ladder lives in that skill alone, because a second copy is a second answer, which is how a stale boundary once became a confident "260 commits" for a 6-commit session (lets-370mx). `RANGE_DESC` below IS its `SESSION_RANGE_DESC`.

Then one bash block for the rest of the state:

```bash
# Echoed, not just assigned: a bash var dies with the fence, and three consumers downstream need
# the branch - the Output line, Step 4's worktree hint, and S5's label, whose whole job is to name
# the concrete push target (informed consent).
BRANCH=$(git branch --show-current); echo "BRANCH=$BRANCH"

git status --short   # DIRTY if non-empty (S1)

# Unpushed (S5), upstream-aware (mirrors /lets:done Step 8)
if git rev-parse --abbrev-ref @{u} >/dev/null 2>&1; then
  AHEAD=$(git rev-list --count @{u}..HEAD); echo "AHEAD=$AHEAD"
else
  echo "AHEAD=no-upstream ($(git rev-list --count HEAD 2>/dev/null || echo 0) local commits)"
fi

# Worktree (S6)
GIT_DIR=$(git rev-parse --git-dir 2>/dev/null); echo "GIT_DIR=$GIT_DIR"
```

**Actionable set:** S1 if DIRTY; S2 if the active task is `in_progress` AND `SESSION_COMMITS > 0`; S3 if the active task's status is `open` or `in_progress` AND this session touched it (`SESSION_COMMITS > 0` OR DIRTY OR `AHEAD > 0`); S5 if `AHEAD > 0` (or no-upstream + local commits exist). S4 always; S6 if `GIT_DIR` contains `worktrees/`. (No S7 - the snapshot-only flags are Step 1 early exits, not settlement steps.)

**Boundary-trust rule.** `SESSION_TRUST` never gates an OFFER - it gates what may be CLAIMED. S2 is offered on any boundary; what changes is the wording, because `RANGE_DESC` carries the level with it into the chat, the snapshot's `### Range` block and the progress comment. That is the whole mechanism: a weak boundary degrades the sentence, it does not suppress the record. (`session-boundary` defines the levels - do not restate them here.)

| `SESSION_TRUST` | the range in writing |
|---|---|
| `exact` | stated as this session's work |
| `prior-session` | marked best-effort, NOTE carried |
| `estimate` | marked as the branch's range, not the session's |
| `none` | no number at all |

**S3 is deliberately off this axis.** Whether to refer the user to `/lets:done` is a status fact plus observable activity, never an inference from a commit count about whether the work is finished. That inference is `/lets:done`'s Scope Verification step, which reads the task description; `end` does not attempt it. The gate is `open`/`in_progress` rather than "not closed" because `in_review` means `/lets:done` ALREADY ran (it sets that status after opening the PR) and `blocked` is not a state `done` can advance - referring either one sends the user in a circle. S1/S4/S5/S6 are unaffected by `SESSION_TRUST`.

## Step 2: Settle

If the actionable set (S1/S2/S3/S5) is **empty**, write nothing here and continue - a tidy session produces ZERO prompts.

**By level** (the card is a `choice` in the core `## Gates` table). `{LETS_GATES}` is `strict` or `standard` (or missing - reads as `standard`) -> present ONE consolidated prompt with only the actionable options, below. `{LETS_GATES}` is `minimal` -> no card: run the actionable **Commit** and **Post progress**, and **Push** only when the branch is the active task's own branch, in the execution order below, and name each in one line - on `{LETS_MERGE_BRANCH}` or another task's branch the card is shown with the **Push** option alone (`push-shared` / `merge`: asks at every level); **Finish task** is never picked for you - when S3 is actionable, the Output's `Settled:` line ends with `task still open - /lets:done`.

The card declares both branches: the routine Settle picks are a `choice`; its Push option on `{LETS_MERGE_BRANCH}` or another task's branch is `gate push-shared` (asks at every level).

Ask: choice / Ask: gate push-shared
```
AskUserQuestion(
  questions=[{
    question: "Found {N} things to settle before ending. Pick what to do (none = end as-is):",
    header: "Settle",
    options: [
      { label: "Commit", description: "Run /lets:commit for the uncommitted changes" },            # S1, only if DIRTY
      { label: "Post progress", description: "Add a Session Progress comment to **{task title}** ({task-id})" },  # S2, only if actionable
      { label: "Finish task", description: "**{task title}** ({task-id}) is still open - hand off to /lets:done" }, # S3, only if actionable (the snapshot-only flags never reach Step 2 - they early-exit in Step 1)
      { label: "Push", description: "Push {N} commits to origin/{branch} (no PR)" }                  # S5, only if AHEAD>0; label names the concrete target = informed consent
    ],
    multiSelect: true
  }]
)
```

**Execution order (run the picks in this fixed order; deselect-all = "end as-is"):**

1. **Commit** -> `Skill(skill: "lets:commit")`. (If both Commit and Finish task are picked, commit runs first, then hand off.)
2. **Finish task** -> **RECORD, then REFER + STOP.** First run **Step 3a only** with `pointer=off` - the session file, no task pointer. Right here the branch, HEAD and the task are still this session's, which is the state the snapshot exists to capture; the stop below is about writing AFTER the hand-off, and loses none of its force by letting the record land before it. Skipping it cost a real session its record (lets-fkm0n), on the longest kind of session there is. Step 3b does NOT run: it is a task-side record and `done` writes its own. Then say "Handing off to /lets:done" and name any other picks being dropped with it (`multiSelect` lets the user select alongside it, and silently discarding a pick is worse than declining it). Then `Skill(skill: "lets:done")` and **STOP the entire /lets:end flow** (do NOT run Step 3b, Step 4, or Output). That is the whole rule, and it is deliberately the whole rule: `end` does not enumerate what `done` will redo, because once `end` stops there is nothing left for it to reason about. `done` owns the task lifecycle from here - its own scope check, its commit/push/PR/close, and its terminal menu, which may switch branches or call `/lets:end` again. That re-entry is safe BECAUSE S3 gates on `open`/`in_progress`: `done` leaves the task `closed` or `in_review`, neither of which re-arms this offer. Stopping is what keeps any FURTHER branch-slugged write off a branch `done` may have moved away from - the one that mattered was already written, above, while the branch was still ours.
3. **Push** (only reached when Finish task was NOT picked) -> upstream-aware push of the current branch, NO PR, never `--force`: `git push` when upstream exists and ahead; `git push -u origin <branch>` on first push. At `strict` / `standard` the explicit multiSelect pick IS the approval - the core `push` row's `/lets:end` Push pick, which is why the option label always names the concrete target; at `minimal` the `push` row does not ask for the task's own branch.
4. **Post progress** (only reached when Finish task was NOT picked) -> remember this pick; the progress comment is written in Step 3b, AFTER Step 3a produces the snapshot file it references. Do NOT write it here.

## Step 3: Write artifacts

Orca card, best effort, after 3a (the last progress line, single-quoted):

```bash
[ "{LETS_LAUNCHER}" = "orca" ] && lets orca card --phase end --comment '{last progress line}' --json 2>/dev/null || true
```

(Reached in the DEFAULT flow only; the snapshot-only early exit in Step 1 handled those paths. On the Finish-task referral Step 2 already ran 3a and stopped, so 3b and 3c are skipped there.)

### 3a. Session snapshot (ALWAYS, written FIRST)

Write the session-level snapshot that bootstraps the next `/lets:start`, via the shared primitive so every snapshot kind shares one template and none of them drift. The `pointer` arg depends on which record the task is going to receive from elsewhere:

`Skill(skill: "lets:session-snapshot", args: "kind=end pointer=<off if Post progress was picked, else auto> task-id={task-id} range={RANGE_DESC}")` - `task-id` from Step 1; `range` LAST (contains spaces).

- `pointer=off` (Post progress picked) -> the skill writes NO task comment; end folds the pointer into the progress comment's `### Snapshot` line (3b).
- `pointer=auto` (Post progress NOT picked) -> the skill writes the standalone one-line pointer to its own file; 3b then does nothing task-side. Either way exactly ONE task comment, and the pointer string lives ONLY in the skill (Step 4) - no cross-file duplication.
- `pointer=off` (**Finish-task referral**, called from Step 2 before the hand-off) -> same reason, different writer: `/lets:done` puts its own completion comment on the task, so a pointer from `end` would be a second record a minute apart. The file still lands, which is the whole point of running 3a there.
- `kind=end` -> the `snapshot` artifact kind; the path comes from the skill's return, never rebuild it. `range` -> the skill includes the `### Range` block. Capture the returned `SNAP_FILE` path - used in 3b + the Output block.

### 3b. Progress comment (only when "Post progress" was picked)

**If "Post progress" was picked in Step 2** (3a passed `pointer=off`): write the `## Session progress` comment. **MANDATORY:** the `Claude session: $CLAUDE_CODE_SESSION_ID` line MUST appear between `## Session progress` and `### Range` (bash expands the env var at runtime in the heredoc, so the tracker gets the literal UUID). The commit LIST is intentionally dropped (git owns it); keep a range pointer. End the comment with a `### Snapshot` line pointing at 3a's file - this IS the task-side pointer, so do NOT also write a standalone one. The bash block writes the body to a temp file; the `comment-add` verb submits it via `body-file=` (`lets:protocol-tracker` "Bodies" - the orchestrator fills the `{...}` narrative fields first):

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel); mkdir -p "$LETS_PROJECT_ROOT/.lets/cache"
cat > "$LETS_PROJECT_ROOT/.lets/cache/progress-<task-id>.md" <<EOF
## Session progress $(date +%Y-%m-%d)

Claude session: $CLAUDE_CODE_SESSION_ID

### Range
{RANGE_DESC}

### Done
- {narrative of what was completed this session}

### Remaining
- {what's left}

### Context for next session
- {recovery info}

### Snapshot
- .lets/sessions/{SNAP_FILE basename}
EOF
```

```lets-tracker
comment-add task=<task-id> body-file=.lets/cache/progress-<task-id>.md
```

**If "Post progress" was NOT picked:** do NOTHING here - 3a passed `pointer=auto`, so the skill already wrote the standalone pointer to its own file (the pointer string lives ONLY in the skill's Step 4 - no duplication).

**Naming peers.** Whenever this command mentions another session (the snapshot's `### Peers`, a hint), name it by role / name plus its 6-character session prefix - never a full session id.

### 3c. Record lessons (only what their owner does not hold yet)

What this session learned that meets the core rules' `## Discovery Logging` criteria and its owner does not hold yet - at most 3, each where its behaviour is owned. A flow correction or a rule-shaped lesson - how the owner wants work done included - is proposed, never written: `Proposed for <file>: <lesson>` naming the file that owns it - plugin source, the project's CLAUDE.md / `.claude/rules`, the team file, or the tracker board file. No owning file is edited at session end: the owner takes the wording (the lead writes a team-file one on the owner's yes). A fact about people, a pointer or dated temporary state: Claude Code's memory, typed and written the way its own memory instructions say -> `Remembered: <fact> -> memory (<type>)`. Task content is 3a's and 3b's. An existing entry on the same point is updated, never duplicated - re-read it (and the memory index) right before the write, since every session of this repository writes the same places. Each lesson adds its one line to the Output; nothing new -> silent. No memory directory in this session's instructions (auto memory off, or a session run as a custom agent such as `lets:lead`) -> one line, nothing written. It asks nothing at any level.

## Step 4: Worktree hint

Output-time, never a prompt. If `GIT_DIR` contains `worktrees/`: extract the worktree name (last path segment), then pick by the status read in Step 1 - `closed` -> the cleanup line (`/lets:worktree remove {name}` from the main repo), anything else -> the resume line. A worktree lets did not create (`lets worktree info --json` reports `worktree.kind=other`, e.g. one Orca made) cannot be removed with `/lets:worktree remove`: its cleanup line is "archive it in Orca (runs `lets worktree release`)".

Both branches are reachable, and not through Step 2: the referral stops end before Step 4, so this is never the hand-off path. The cleanup branch exists for the INDEPENDENT route - `/lets:done` runs on its own, closes the task, and its worktree menu offers "End session", which lands here with a closed task. Printing a resume hint there contradicts what `done` just said. If the status is UNKNOWN (no task, or the read failed), show the resume line: it is the safe default, since it points at work rather than at deletion.

## Step 5: Leftovers for the orchestrator

Output-time, never a prompt - a session tidy in git can still end with leftovers, and "tidy session = zero prompts" holds either way. A worker's results and leftovers otherwise stay where only the next session of the same task looks (the snapshot, the task); its orchestrator learns of them only if the human carries them over.

Offer only when BOTH hold, otherwise say nothing:
- 3a's snapshot has real items under `### Remaining + NEXT STEP` - not the `- (none)` stub, and not only a `NEXT:` line that says the work is finished.
- a live orchestrator resolves, per the resolution and silence conditions of the Orchestrator offer protocol (load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer). This is a `ping` - a notification - so that rule's selection test does not apply, exactly as for the `/lets:done` PR ping.

- **Orchestrator ping (Nav)** -> one Output line right after `Snapshot:` - `Leftovers for {target.name}?  /lets:orc ping`. The name appears only when `source` is `bound` / `single`; on `ambiguous` there is no single target, so the line reads `Leftovers for an orchestrator?  /lets:orc ping` and the orc skill asks which - never print a guessed name. The user types it; the orc skill builds the message from the snapshot just written and previews it. This command sends nothing and asks nothing.

Never on the snapshot-only paths (the session continues - nothing to hand over yet) and never on the Finish-task referral (end has stopped there; `/lets:done` owns the output and has its own PR ping).

## Output

### Default

```
## Session End

Git: {clean / N uncommitted}
Branch: {branch}
Task: {task-id and title, or "none"}
Settled: {e.g. "committed; pushed 3" / "nothing - tidy session"}
Snapshot: .lets/sessions/{date}-{HHMM}-{task-id}-snapshot.md
```

If in a worktree, append the resume line (`cd {LETS_PROJECT_ROOT from LETS Config} && claude -> /lets:start`). Each `Proposed for` / `Remembered:` line from 3c follows `Snapshot:`; when Step 5 applies, its one line comes after them.

Then a SINGLE prose line (no AskUserQuestion, no wrap-up card):

> Run `/compact` to keep this window lighter, or `/clear` + `/lets:start` for a fresh session.

(`/compact` and `/clear` are user-typed Claude Code commands - never auto-execute them. `/compact` keeps the window with a compacted summary; Claude Code re-loads the rules after it, the SessionStart hook re-injects LETS Config, and the snapshot just written stays on disk for `/lets:start`.)

### --session

```
## Session Snapshot

Snapshot -> .lets/sessions/{date}-{HHMM}-{task-id}-snapshot.md
Task pointer -> {task-id}  (only if a task is unambiguously active; else "none - file only")
Branch: {branch}
Range: {RANGE_DESC returned by the skill, or "none - no valid session boundary"}

Recorded - the session continues. Resume later: /lets:start reads the snapshot file.
```

Then STOP - no AskUserQuestion, no settlement, no push, no `git checkout`. The session continues, and a `/compact` may safely follow. (Identical output contract to `/lets:note --session`.)

## Rules

- **end never writes the `.task-<slug>` boundary** - it only reads `session:` (take-task + the hook own writes).
- **Tidy session = silent wrap** - when nothing is actionable, end produces zero prompts.
- **NEVER push without the approval the core `push` row asks for** - at `strict` / `standard` the Step 2 multiSelect pick is that approval; at `minimal` the task's own branch is pushed without one. Never `--force`.
- **Always write the session snapshot** via the shared `session-snapshot` primitive - on EVERY path that reaches Step 2, the Finish-task referral included, where 3a runs before the hand-off while the branch is still this session's. No exceptions: a session that ends by finishing a task is the one whose record is worth the most. The snapshot is file-primary; the task gets at most a one-line pointer, and none on the referral, where `/lets:done` writes the task-side record.
- **`--session` runs NO settlement** (snapshot-only; it early-exits at the top of Step 1). Its aliases are spellings of the same path, not variants - the snapshot states what happened, never what the caller planned to do next.
- **3c writes only what a lesson's owner (the team file, a proposal, memory) does not hold yet** - silent when there is nothing; never on `--session` or the Finish-task referral (`/lets:done`'s Remember owns that).
- **End with a one-line compact/clear prose hint, never a wrap-up card.**
- **The orchestrator ping is an Output line, never a Settle option** - Settle already holds four options, and a leftover is not something to settle before the window closes.
- **Refer to `/lets:done`, never finish a task** - offer the hand-off only when the task is open AND this session touched it, and never judge whether the work is complete. `end` is a SESSION command; the task lifecycle is `done`'s.
- Respond in user's language.
