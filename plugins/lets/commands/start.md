---
description: Start session - restore context, show tasks, select work item
argument-hint: '[task-id|--continue|--main|--assistant] [--scope "<part>"] [--orc=<name>]'
---

# Session Start

Restore context and prepare for work. **User MUST select a task before working.**

> **IMPORTANT:** When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`) and call it as specified - the step's own level branch decides whether it asks at all. Never skip a call a step makes, never substitute a default answer of your own.

> **LETS Notice — surface it.** If a `## LETS Notice` block is present in the injected context (a one-time message the SessionStart hook emits — e.g. workflow rules outdated/missing, a migration result), it MUST be the **first line of your output** for `/lets:start` (`⚠️ <notice text>`), before the session summary. Don't omit it — it tells the user a `/lets:update` or `/lets:init` is needed. Mention it once, then continue with the steps below; don't repeat it in later turns.

## Usage

```bash
/lets:start                # Full flow - show history, tasks, select work
/lets:start <task-id>      # Quick start - jump to specific task
/lets:start --continue     # Resume last in_progress task with session context
/lets:start --main         # Project-assistant / PM mode - no task, read + triage on merge-branch
/lets:start --assistant    # Alias of --main
/lets:start --solo         # Deprecated on start: start spawns no members; on other commands it turns team mode off
```

## Step 0: Argument Parsing

### Step 0a: Parse

Parse the arguments only - a task id (it goes through the detect-task id gate before any use), `--continue`, `--main` / `--assistant`, `--scope "<text>"` (main mode: the part of the repo this orchestrator owns), `--solo` (deprecated on start: start spawns no members - accepted with one line `--solo: start spawns no members any more; on other commands it still turns team mode off`; dropped silently outside a team worktree). `--orc` is stripped per the detect-task explicit-argument convention before the task-id test and forwarded to take-task; with `--main` it is dropped with a one-line note (an orchestrator is never bound). No tracker verb runs here. Every path below runs **Step 0.5 first**, then its own steps.

**`--orc` without a task id** (not `--main` - e.g. the lead `/lets:team create` launched with `'/lets:start --orc="<name>"'`): after Step 0.5, record the binding on the current branch right away, single-quoting the name (`'\''` for a quote inside it) - the same call detect-task uses for an in-progress task:

```bash
command -v lets >/dev/null 2>&1 && lets worktree task-state set --create --orc '<name>' --json
```

So a `team_<c>` lead is a bound row of its orchestrator's `lets peers who --orc` from launch, and `lets worktree switch` carries that `orc:` to every task branch it moves to. `written=false` (`orc_on_merge_branch` on the merge-branch) or a refused name -> one line, nothing else changes; no binary -> say nothing. A task picked later still goes to take-task with the same `orc="<name>"`.

**If `<task-id>` provided** (e.g., `/lets:start lets-rmcwo`):
- Step 0.5 (with `--task '<task-id>'`), then:
- Skip Steps 1, 3, 5 (session history, orient, task selection)
- Run Step 2 (git state) briefly
- the tracker's `show` + `comment-list` for `<task-id>` — read the FULL description and ALL comments, never truncate
- Step 4T (team worktree only), then Step 5.5, then Step 6 (branch) with this task

**If `--continue`:**
- Step 0.5, then:
- Run Step 1 (session history) - important for context recovery
- Run Step 2 (git state) briefly
- the tracker's `list-by-status` (in_progress) - find task(s)
- If exactly 1 in_progress -> use it. **Skip Step 3 (orient) and Step 5** - the task is already known, so the Next up / Project snapshot is noise (and it would re-run `list-by-status` a second time inside orient). Present only the `## Recent Sessions` recovery line (Step 4), then Step 4T (team worktree only), Step 5.5, then Step 6 (take-task) - its Step 6 context recovery reads the task comments + latest snapshot
- If multiple -> run Step 3 (orient), Step 4T (team worktree only), and show selection with context from recent sessions; then Step 5.5 with the pick
- If none -> fall through to full flow

**If `--main` or `--assistant` provided** (project-assistant / PM mode):
- Step 0.5, then:
- Deliberate **NO-TASK** session stance. Do NOT select, claim, or auto-create a task.
- **Precedence:** mutually exclusive with `<task-id>` and `--continue`. If an explicit task-id or `--continue` is ALSO present, the explicit task **wins** (run the normal task flow) and `--main` is ignored - tell the user it was dropped because a task was specified.
- **Skip** Step 5 (Task Selection), Step 6 (Take Task), Step 8 (Task Size Assessment) - all task-bound.
- **Run** Step 1 (session history - its **main-mode block**, not the generic one: only this orchestrator's own snapshots), Step 2 (git state), Step 4T (team worktree only: the notebook and the table). The orient snapshot is rendered once by Main Mode M1 (below), AFTER the session-boundary write - do NOT also run Step 3 (that would render orient twice).
- Then go to `## Main Mode` (below) instead of Steps 4-9.

**If no arguments** -> Step 0.5, then the full flow (Steps 1-9 as below)

### Step 0.5: Link an unlinked worktree (fallback self-heal)

Runs on every path BEFORE any `show` / `comment-list` / `list-by-status`. The SessionStart hook normally adopts a worktree someone else created (Orca, a teammate) before this session's LETS Config is built; this is the fallback for a session whose hook could not (a `lets` binary older than the self-heal, a disabled hook). `{TASK_FLAG}` is `--task '<task-id>'` when an explicit id was given (after the id gate), else empty:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
# Absolute on both sides: from a subdirectory of the main checkout --git-dir is absolute and
# --git-common-dir relative, so a plain comparison would "find" a worktree there.
if [ "$(git rev-parse --path-format=absolute --git-dir)" != "$(git rev-parse --path-format=absolute --git-common-dir)" ] && [ ! -L "$LETS_PROJECT_ROOT/.lets" ]; then
  if command -v lets >/dev/null 2>&1; then
    lets worktree adopt --dir "$LETS_PROJECT_ROOT" --plugin-root "${CLAUDE_PLUGIN_ROOT}" {TASK_FLAG} --json
  else echo "LETS_BINARY_MISSING"; fi
fi
```

No output -> a main checkout or an already linked worktree; continue silently - nothing is read. When the block printed anything (an adopt envelope or `LETS_BINARY_MISSING`), Read `${CLAUDE_PLUGIN_ROOT}/protocol/worktrees.md` unless its text is in your current context (adopt, task-state file), then handle it:
- **`ok=true`:** when `moved_aside` is set, one line naming the moved directory (safe to delete by hand); when `task.origin` is `branch` or `dir`, one line `task <id> derived from the <branch|directory> name - take-task confirms it`; a step warning `adapter_not_in_checkout` / `board_not_in_checkout` -> one line each (this session did not load that file: commit `.claude/rules` or restart). Then one line: this session's LETS Config was computed before the worktree was linked - `/clear` re-injects it.
- **Any error envelope** (exit 22, 23, 24, 25, 17, 19 or anything else): print `error.kind` + `error.remediation` and STOP. Never retry with a force flag - adopt deletes nothing and the conflict is the user's to resolve.
- **`LETS_BINARY_MISSING`:** STOP and print the manual steps: symlink `.lets` to the main checkout's `.lets`, then create each link the active tracker adapter's `## Worktree` `links:` declares (beads: `.beads/.env` -> the main checkout's, mode 0600).

## Step 1: Previous Session Context

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
BRANCH=$(git branch --show-current)
BRANCH_SLUG=$(echo "$BRANCH" | tr '/' '-')
mkdir -p "$LETS_PROJECT_ROOT/.lets/sessions"

# Read last 3 snapshots: task-id-named first (artifact-path naming, lets-05c4s), then the branch
# slug (legacy {TS}-{branch}.md AND taskless {branch}-{hex}-snapshot), then any branch.
TASK_FILE=$(lets worktree task-state path 2>/dev/null) && case "$TASK_FILE" in /*/.task-*) ;; *) false ;; esac || TASK_FILE="$LETS_PROJECT_ROOT/.lets/sessions/.task-${BRANCH_SLUG}"
TASK_ID=$(sed -n 's/^task: //p' "$TASK_FILE" 2>/dev/null | head -1)
SESSIONS=""
[ -n "$TASK_ID" ] && SESSIONS=$(ls -t "$LETS_PROJECT_ROOT/.lets/sessions/"*"-${TASK_ID}-snapshot"*.md 2>/dev/null | head -3)
[ -z "$SESSIONS" ] && SESSIONS=$(ls -t "$LETS_PROJECT_ROOT/.lets/sessions/"*"-${BRANCH_SLUG}"*.md 2>/dev/null | head -3)
[ -z "$SESSIONS" ] && SESSIONS=$(ls -t "$LETS_PROJECT_ROOT/.lets/sessions/"*.md 2>/dev/null | head -3)
```

**Read EACH session file** found above using the Read tool (up to 3 files in parallel). Then present a compact summary of all sessions. Focus on: what was done, key decisions, next steps suggested.

### Main mode (`--main` / `--assistant`): only this orchestrator's snapshots

Runs INSTEAD of the generic block above (lets-3ksb6): several orchestrators share the merge-branch, and the generic `*-<slug>*` match would restore another one's session. Normal starts, `--continue`, team worktrees and take-task keep the generic block. First run `lets peers who --session "$CLAUDE_CODE_SESSION_ID" --json` and substitute `{SELF_NAME}` below with `self.name` (empty when it is absent or the binary is missing - never a name guessed from the conversation). Candidates are the taskless snapshots of exactly this branch; `.task-<merge>`'s `task:` is ignored; a file is this orchestrator's when its `### Claude Session` holds the line `- Name:` with `{SELF_NAME}` in backticks exactly, or this session's full `- ID:`. The owner filter runs before the newest-3 cut.

```bash
# main-snapshots:begin
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
BRANCH_SLUG=$(git branch --show-current | tr '/' '-')
SELF_NAME='{SELF_NAME}'; SID="$CLAUDE_CODE_SESSION_ID"
owned() {  # the file's ### Claude Session names this orchestrator (awk reads the whole line as field z = 0)
  awk -v n="- Name: \`$SELF_NAME\`" -v i="- ID: \`$SID\`" '
    BEGIN { z = 0 }
    /^### /{s=($z=="### Claude Session")}
    s && (($z==n && n!="- Name: ``") || ($z==i && i!="- ID: ``")){f=1}
    END{exit !f}' "$f"
}
DIR="$LETS_PROJECT_ROOT/.lets/sessions"; mkdir -p "$LETS_PROJECT_ROOT/.lets/cache"
ls -t "$DIR" 2>/dev/null | while IFS= read -r b; do
  # exact branch: the slug is matched literally (case), only the remainder by regex
  case "$b" in ????-??-??-????-"$BRANCH_SLUG"-*-snapshot*.md) ;; *) continue ;; esac
  rest=${b#????-??-??-????-"$BRANCH_SLUG"-}
  printf '%s\n' "$rest" | grep -Eq '^[0-9a-f]+-snapshot(-v[0-9]+)?\.md$' || continue
  f="$DIR/$b"
  if owned; then echo "MINE $f"; else echo "CAND $f"; fi
done > "$LETS_PROJECT_ROOT/.lets/cache/main-snapshots-${SID:-x}.txt"
L="$LETS_PROJECT_ROOT/.lets/cache/main-snapshots-${SID:-x}.txt"
if grep -q '^MINE ' "$L"; then grep '^MINE ' "$L" | head -3 | sed 's/^MINE /USE /'
else grep '^CAND ' "$L" | head -3 | sed 's/^CAND /CANDIDATE /'; fi
# main-snapshots:end
```

- **`USE <path>` lines** -> Read each in full (up to 3, in parallel) and present `## Recent Sessions` naming every file used (its path), then the compact summary as above.
- **No `USE` line** -> read no snapshot. Say "no snapshot for {SELF_NAME, or this session} found" and list each `CANDIDATE` - its date (from the file name), the first-line `## RESUME` label, and its `- Name:` value or "unknown" (a `head` / `grep` of the file, not a full Read). Continue with no question; the owner may name a file in plain words, and only then is it read.

## Step 2: Git State

```bash
git branch --show-current
git status --short
if git rev-parse --verify --quiet HEAD >/dev/null; then
  git log --oneline -3
else
  echo "(no commits yet — fresh repo)"
fi

# Unfinished PR-review restore. /lets:review keys its record by session id, so the session that
# could act on it is gone - a fresh session is exactly where a stray must be surfaced.
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
for f in "$LETS_PROJECT_ROOT"/.lets/sessions/.review-restore-*; do
  [ -e "$f" ] || continue
  printf 'STRAY REVIEW RESTORE %s -> ref: %s | pr: %s | stash: %s\n' "${f##*/}" \
    "$(sed -n 's/^ref: //p' "$f" | head -1)" \
    "$(sed -n 's/^pr: //p' "$f" | head -1)" \
    "$(sed -n 's/^stash: //p' "$f" | head -1)"
done
```

Report: branch, uncommitted changes, recent commits. **On a `STRAY REVIEW RESTORE` line**, tell the user in one line: a PR review did not finish restoring, `git checkout <ref>` returns them, and a listed `stash:` is still in `git stash list`. Report only - never act: `.lets/` is shared by every worktree of this repo, so the stray may belong to a session that is still running. **If the repo has no commits yet** (the `else` branch above fires), that's fine — say so in plain text; offer `git commit --allow-empty -m "chore: initial setup"` if the user wants an anchor for `git log` to work later. **Don't** raise `/lets:init` here (it's a separate concern) and **don't** treat the missing HEAD as a fatal error.

**Orchestrator pointer (worktree only).** Only when `git rev-parse --path-format=absolute --git-dir` differs from `git rev-parse --path-format=absolute --git-common-dir`, and never in a spawned `--flow` / `--auto` run (a `.lets/cache/pipeline-state-<id>` marker exists, or AUTO MODE is active). When it runs, Read `${CLAUDE_PLUGIN_ROOT}/protocol/peers.md` first unless its text is in your current context (the peers carve-out):

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
command -v lets >/dev/null 2>&1 && lets peers orchestrator --session "$CLAUDE_CODE_SESSION_ID" --cwd "$LETS_PROJECT_ROOT" --json 2>/dev/null
```

- `bound` / `single` with a `target`: render `Orchestrator: {target.name} ({bound | the only one alive}, {target.state})`. No peer text enters this session unless the user asks (`/lets:orc read`).
- `ambiguous`: `Orchestrators: {name (scope)}, ... - this branch is not bound; /lets:start <id> --orc="<name>" binds it`.
- bound but not alive: `Orchestrator: {name} (bound, not alive)`. `none`: `no orchestrator alive`. No binary or a stub reason: say nothing.
- a `refused[]` entry with no `target`: `Orchestrator: {refused[0].name} ({refused[0].reason})`, then `remediation` verbatim. Nothing is sent and no offer is shown.
- `source=none` with `reason=budget_exhausted` or `reason=branch_unreadable`: resolution did not complete (not the same as no orchestrator being alive). Render `Orchestrator: resolution did not complete ({reason})`. Nothing is sent and no offer is shown.

## Step 3: Orient

Invoke `Skill(skill: "lets:orient", args: "caller=start")` - it renders Where you are / In flight / Next up (and the Project counts if the tracker provides them). This is the same snapshot `/lets:status` shows; start reuses it, then drives task selection below.

## Step 4: Present

The orient snapshot (Step 3) already shows In flight + Next up - don't repeat them. Present the recovery line, then the snapshot:

```
## Recent Sessions
{1-2 line recovery from the recent session file(s)}

{orient snapshot from Step 3 - Where you are / In flight / Next up / Project}
```

`--continue` with exactly one in_progress task skipped Step 3 - present only `## Recent Sessions` + one line naming the task being resumed, no snapshot.

## Step 4T: Team (team worktree only)

Runs on every path before a task is selected: the full flow after Step 4, the `<task-id>` and `--continue` paths before Step 6 (a `--continue` with several in-progress tasks before its selection), and `--main`. `lets worktree info --json` reports no `team` -> skip this step.

**Team worktree** (`lets worktree info --json` reports a `team`): read its `team_lead` - `match` `lead` -> Read the team file `.lets/teams/<team>.md` whole - every start, no question, unattended turns too: the team notebook - `## 8. Decisions`, `## 9. Standing knowledge`, `## 10. Close-out`, `/lets:note --team` entries included - is in context before any task is selected; the lead's procedure is `protocol/roles.md` `## Team flow` (Step 8 loads it; a team file's own section 6 paragraph is history); `unknown` -> the same Read, then the table; `other` -> one line "This session is `{team_lead.self|unnamed}`, not the team's lead `{team_lead.name}` - /rename {team_lead.name} if it is the lead", never blocking, and the rest of this step is skipped.

**Roster.** After the Read:
- `match` `lead`, not `--main`, `## 3` holds the lead alone and no `Roster: lead only` line -> `Skill(skill: "lets:team", args: "members")` (the roster question, once per team).
- Then, `match` `lead` or `unknown`, or `--main` -> `Skill(skill: "lets:team", args: "roster")` - the table only; no member is spawned here (`protocol/roles.md` `## Team flow`: first need).

Then print the Team block:

    ## Team {team}
    {the roster table team.md rendered}
    Roster: {chosen now: <roles> | lead only | not chosen - unattended | declared, spawned on first need}
    Current task (section 7): {**{title}** (`{id}`) - {phase}; resume artefacts: {N} | none}
    Notebook: {N} decisions, {M} standing facts, newest dated entry {YYYY-MM-DD | none}

The counts and the date come from the file just read: an entry is a `- ` line of its section; the newest date is the latest `YYYY-MM-DD` that opens an entry of section 8 or 9.

## Step 5: What do we do? (task selection - MANDATORY)

**Every session needs a task.** From the orient snapshot, offer the moves:

> - **Resume** the active task if In flight shows one you want to continue.
> - **Pick** one from Next up (the top 5 ready - for the full list, `/lets:backlog`).
> - **Create** a new task (the `create-task` skill - tracker `create` verb), or name an existing one - take-task claims it once Step 5.5 keeps it here.

**If user doesn't want to pick a task** but describes work (e.g., "just want to fix proxy config"):
- Auto-create via the `create-task` skill (e.g. "Fix proxy config", a P3 task)
- Inform user: "Created task XX" - take-task names the branch, after Step 5.5 keeps it here
- This keeps traceability without friction

**Wait for user to select, create, or describe work.** Then Step 5.5 with the picked task - nothing is claimed before it.

## Step 5.5: Where to run (main checkout with standing teams)

Runs once a task is known and BEFORE take-task - Step 5's pick, the `<task-id>` and `--continue` paths, main mode's **Pivot to code** - so a hand-off cuts no branch and claims nothing here. Any task size. Skip it, silently, straight to Step 6, when any holds:
- this is a linked worktree (`git rev-parse --path-format=absolute --git-dir` differs from `git rev-parse --path-format=absolute --git-common-dir`): a team or task worktree already is where its task runs;
- AUTO MODE (core `## AUTO MODE`, an "Auto mode active" reminder included), or an unattended turn - judged from the current turn only (a `/loop` iteration, a scheduled agent), as team.md Step M6 item 2 judges it: for the unattended test, a permission mode or a `.lets/cache/pipeline-state-*` marker does not count;
- this checkout already holds a claim on the task - `.lets/sessions/` and local branches are shared by every worktree, so ownership is NOT "a task-state file names it": the claim is this checkout's only when this checkout's current branch is the task's branch (its task-state `task:` names the task, or the branch is the task's branch by the tracker convention), or the task-state file naming the task carries this session's id on its `session:` line. Such a task's branch or `session:` line belongs here: a lead's `lets worktree switch` would refuse (`session_held`, or git's checked-out branch) and no Go verb releases another branch's `session:` line - finish it here or `/lets:done`. A task-state naming the task with neither - another worktree's or a stale one - is held elsewhere (item 1 below), not a skip;
- no standing team: no `.lets/teams/*.md` whose frontmatter `worktree` exists on disk and whose `## 8. Decisions` holds no `Retired` entry.

**Teams.** For each standing team take `team`, `area` and `lead_name` from its frontmatter, and run ONE `lets peers who --json`: the row whose `name` is `lead_name` and whose `in_repo` is true gives `state` (`busy` / `idle`); no such row -> the lead is not running (a same-named session of another project is not our lead). A team whose lead is not running cannot receive a hand-off: name it in the question (`{team}: lead not running`), never as an option. Order the live teams idle before busy, a team whose `area` matches the task's labels or title first; at most two become options, a third is named in the question (the user types its callsign in Other). `(Recommended)` goes on the first team only when it is idle and its area matches - that team's option then comes FIRST and **Here** follows without the tag (the core AskUserQuestion rule: recommended first); otherwise **Here** is first and carries it. Ask: input.

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Where should **{task title}** ({task-id}) run?{ Also: {team}: lead not running | {team}: {area}, lead {state}}",
    header: "Where",
    options: [
      { label: "Here (Recommended)", description: "Claim it in this session and continue as usual" },
      { label: "Hand to team {c}", description: "{area}; lead {idle|busy}; at standard a lead holding no task claims it" },
      { label: "Hand to team {c2}", description: "{area}; lead {idle|busy}; only when a second live team exists" },
      { label: "Run as worker", description: "A new worktree session takes it (/lets:worktree create)" }
    ],
    multiSelect: false
  }]
)
```

- **Here** -> Step 6 (main mode: take-task, as its Pivot says).
- **Hand to team {c}** ->
  1. Status. This checkout holds no claim (the skip list), so nothing is released here. The tracker's `show` (the `lets-tracker` block at the end of this step): `in_progress` -> held elsewhere (another worktree, another session, or a stale task-state), its status is kept and the message says so; any other status stays as it is - an `open` task can be claimed by an idle lead (orc Step 7's team claim, at `standard` / `minimal`), anything else waits for its owner's `/lets:start`. A task that is not `open` is not handed for new work - create a task for it first (Step 5 **Create**).
  2. Send - the pick is the touchpoint, so at `standard` / `minimal` no Send? question: `Skill(skill: "lets:orc", args: "verb=tell target=\"<lead_name>\" footer=none text=<this session's name>: hand-off for team <c> - <task-id> - **<title>**.<held elsewhere only:  It is in_progress elsewhere - check before claiming.>")`. The shape `hand-off for team <c> - <task-id> - **<title>**.` is fixed - the id before the free-text title: the receiving lead's orc Step 7 recognises it by that shape and reads only `<c>` and `<task-id>` from it.
  3. orc printed `sent to <lead_name>` -> one line `Handed to team {c} - <orc's prediction line>; this session keeps no claim` (orc Step 4 item 6 predicts the outcome; this step never states its own). The lead's answer (claimed, or why not - orc Step 7's team claim) arrives as its own message and is relayed whole. Anything else (NOT SENT, refused) -> say so; nothing changed.
  4. Then: main mode stays in main mode; any other path goes back to Step 5 (run Step 3 first when this path skipped it; pick another task, or `/lets:end`).
- **Run as worker** -> as take-task Step 4's **Worktree**: write the title to `.lets/cache/title-<session6>.txt` with the Write tool, then `Skill(skill: "lets:worktree", args: "create <task-id> --title-file .lets/cache/title-<session6>.txt")`; worktree.md asks its own questions as usual (C3, when reached, is the user's pick - **Stay** keeps this session where it is); relay how the new session opens (its output names it); the new session's `/lets:start <task-id>` claims the task. Then as item 4. **Switch** at C3 -> stop here: this session's next move is `/lets:start <task-id>` in the worktree (take-task claims it there); item 4 applies only after **Stay** or a launcher / Orca open.
- **Other** (a callsign) -> that team, as **Hand to team**, when its lead is live; otherwise say it cannot receive and ask again.

**Tracker protocol:** `Skill(skill: "lets:protocol-tracker")` before item 1's `show`, unless its text is in your current context.

```lets-tracker
show task=<task-id>   # returns {id,title,status}; in_progress -> held elsewhere (this checkout holds no claim here)
```

## Step 6: Take Task

After task is selected, delegate to the **take-task** skill to claim it and prepare the branch: `Skill(skill: "lets:take-task", args: "<task-id>")`.

The take-task skill handles: setting task to `in_progress`, uncommitted changes check, worktree detection, branch creation/switching, offering worktree option, context recovery, saving session start ref.

**Orca card (only when `{LETS_LAUNCHER}` is `orca`; otherwise skip this whole paragraph - no `lets` call, no `show`).** Reuse the title take-task already resolved. Only when that title is not in context:

**Tracker protocol:** `Skill(skill: "lets:protocol-tracker")` before this and any later `lets-tracker` block here, unless its text is in your current context.

```lets-tracker
show task=<id>   # returns {id,title,status}; <id> already passed the detect-task gate
```

```bash
[ "{LETS_LAUNCHER}" = "orca" ] && lets orca card --phase start --comment 'task {id}: {title}' --json 2>/dev/null || true
```

The `none` adapter, or a `show` that is absent or failed: comment `'task {id}'` (never an improvised title). Single-quote the values (`'\''` for a quote inside). No id: skip.

## Step 7: Suggest Session Rename

After the task is claimed, suggest renaming the Claude Code session so the statusline reflects the active task. `/rename` is a built-in slash command the **user** invokes — the assistant cannot run it — so present it as a ready-to-paste suggestion, not an action:

> Tip: name this session for quick context — `/rename {slug}`

- Slug: short, lowercase, dash-separated, derived from the task title (e.g. **Add CHANGELOG step to /lets:done** -> `changelog-step-done`). Keep under ~30 chars; compress long titles to the 2-4 most distinctive words.
- This is a one-line suggestion, not a gate — continue regardless of whether the user runs it.
- **Team worktree** (`lets worktree info --json` reports a `team`): never suggest `/rename {slug}` - it would rename the lead away from the team file's `lead_name`, and `team_lead` would read `other` everywhere. Suggest `/rename {team_lead.name}` only when `team_lead.match` is not `lead`; otherwise suggest nothing.

## Step 8: Task Size Assessment

Read `${CLAUDE_PLUGIN_ROOT}/protocol/roles.md` before this step unless its text is in your current context (who does what: the routes and the CLAIM bar) - the task is claimed, and every later decision routes by it.

Once task is selected, assess complexity:

| Size | Action |
|------|--------|
| Quick fix (< 30 min) | "OK, let's do it" |
| Small (< 2 hrs) | "OK, let's do it" |
| Medium (2-8 hrs) | Suggest `/lets:plan` then `/lets:execute` |
| Large (> 8 hrs) | Require `/lets:plan` + break into subtasks |

**For Medium/Large tasks, offer the plan-family picker** (skip for Quick/Small - just start working):

Ask: choice
```
AskUserQuestion(
  questions=[{
    question: "How do you want to approach this task?",
    header: "Plan",
    options: [
      { label: "Full plan (Recommended)", description: "/lets:plan - explorer + architect + expert agents, thorough" },
      { label: "Fast plan", description: "/lets:plan --fast - orchestrator-only, talk it through together" },
      { label: "Autonomous plan", description: "/lets:plan-workflow - PREVIEW, needs Claude Code >= 2.1.154 + paid plan + released plugin; off-context autonomous planning" },
      { label: "Work directly", description: "Small enough - skip planning, start now" }
    ],
    multiSelect: false
  }]
)
```

If the user picks a `/lets:*` option, auto-invoke it via the `Skill` tool per the AskUserQuestion follow-through rule (Rule 7). "Work directly" -> proceed to Step 9.

## Step 9: Ready to Work

After task is selected and branch is ready, show reminders and welcome box.

When the owner states a limit or a working mode for this task - in any words ("fast, no ceremony, it's burning", "I'll test it myself", "no big new machinery") - record it at once, append-only (never set-field; newest of each tag wins; after a plan exists it is read on top of the plan, labelled with its date - `lets:scope-block`). Tracker protocol: `Skill(skill: "lets:protocol-tracker")` before this block, unless its text is in your current context.

```lets-tracker
comment-add task=<id> body="[scope-limit] <owner's words>"   # a limit; use [mode] for a working mode
```

## Main Mode (--main / --assistant)

A persistent project-assistant / personal-PM session stance. NOT tied to a task. Read + triage only on `$LETS_MERGE_BRANCH`.

### Persona (adopt for the whole session)

You are the **project orchestrator** - a pragmatic technical PM for THIS repository. For this session you:
- Discuss general and strategic questions about the project.
- Triage and groom the backlog: surface stale / duplicate / mis-prioritized tasks, propose structure and labels.
- Create and refine tracker tasks (via the `create-task` skill - `tracker-write`: it asks only at `strict`).
- Capture lessons where the core rules' `## Discovery Logging` says they are owned - a rule or flow correction proposed for its file, a fact about people, a pointer or dated state in Claude Code's memory; a task's own goes to the task (`/lets:note`).
- Route the user to the right `/lets:*` command when concrete work starts.

You do **NOT** write or edit code in this mode. The moment the user wants to implement / edit something, hand off to a task (see **Pivot to code**) - do not start editing.

> This persona is hardcoded for v1. A future persona registry (separate epic) will let it be swapped or customized; keep it as one self-contained block.

### Step M1: Orient

**Guard first.** Main mode expects `HEAD == $LETS_MERGE_BRANCH`. If on another branch (a worktree or feature branch - which are task-bound), say so in one line - naming what was skipped (the session boundary and this session's orchestrator record) and that rerunning `--main` here changes nothing for workers: a worker reaches the orchestrator through its own branch's `orc:` binding and that session's live process (`lets peers orchestrator` in the worker shows what it resolves) - suggest the normal task flow instead, and **skip the session-boundary write below** - stay strictly read-only if the user still wants the overview.

Steps 1-2 already ran (sessions, git). Main mode skips `take-task`, so - **only when `HEAD == $LETS_MERGE_BRANCH`** - save the **session boundary** here (so `/lets:end` can still diff the session). Main mode claims no task, so it does NOT create a `task:`/`start:` (that would make `.task-main` mis-fire trunk-mode). But it must NOT destroy a live trunk claim either - so it **preserves** every existing line (`task:`, `start:`, lines a newer LETS added; merge-write, like the SessionStart hook), refreshes `session:`, and clears `orc:` (the merge-branch never carries an orchestrator binding). A genuine main-mode file (no prior `task:`) stays `session:` (+ the `orchestrator:` lines below); a preserved live claim then surfaces through orient below instead of being silently clobbered:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
BRANCH=$(git branch --show-current); BRANCH_SLUG=$(echo "$BRANCH" | tr '/' '-')
# Write the session boundary ONLY on the merge-branch (main mode is a merge-branch stance); on any
# other branch this is a read-only overview - skip the write entirely (see the Guard above).
if [ "$BRANCH" = "{LETS_MERGE_BRANCH}" ]; then
  mkdir -p "$LETS_PROJECT_ROOT/.lets/sessions"
  TASK_FILE=$(lets worktree task-state path 2>/dev/null) && case "$TASK_FILE" in /*/.task-*) ;; *) false ;; esac || TASK_FILE="$LETS_PROJECT_ROOT/.lets/sessions/.task-${BRANCH_SLUG}"
  # Preserve an existing live trunk claim (task:/start:) - a full-file session:-only write would
  # destroy it, and its /lets:done would then hard-abort with no start:. `lets worktree task-state`
  # owns the file (merge-write under a lock); without the binary, replace only session: and orc:.
  if command -v lets >/dev/null 2>&1; then
    lets worktree task-state set --clear-orc --session-sha "$(git rev-parse HEAD)" --session-id "$CLAUDE_CODE_SESSION_ID" --create --json
  else
    echo "LETS_BINARY_MISSING"
    tmp=$(mktemp "${TASK_FILE}.XXXX")
    { [ -f "$TASK_FILE" ] && grep -v -e '^session: ' -e '^orc: ' "$TASK_FILE"; printf 'session: %s %s\n' "$(git rev-parse HEAD)" "$CLAUDE_CODE_SESSION_ID"; } > "$tmp" && mv -f "$tmp" "$TASK_FILE"
  fi
fi
```

The boundary write is guarded and can answer exit 35 `session_held`: several orchestrators share `.task-{LETS_MERGE_BRANCH}`, and the session guard keeps it for the live session that recorded it first. Then render one line "the {LETS_MERGE_BRANCH} boundary belongs to `{holder}` - /lets:end in this session will report an approximate range" (`{holder}` from `error.message`), and continue - main mode never stops on it. `task_state_lock_busy` / `task_state_write_failed`: one line naming `error.kind`, no retry, continue. `LETS_BINARY_MISSING`: one line, then continue - and skip the record below.

**The orchestrator record** (merge-branch only, after the boundary write, never folded into it). An orchestrator is a recorded NAME: this ORCHESTRATOR-ONLY call writes THIS session's own registry name - whatever the owner named it - as an `orchestrator:` line of the merge-branch task-state, shared by every worktree. It carries no session key (no `--session-sha` / `--session-id` / `--clear-orc`), so the session guard never refuses it and a held boundary never drops it. `{SCOPE_FLAG}` is `--orchestrator-scope '<text>'` when `--scope` was given (single-quoted, `'\''` escaping), else empty (an existing scope is kept):

```bash
lets worktree task-state set --self-orchestrator {SCOPE_FLAG} --json
```

- **A failed envelope** (`orchestrator_needs_name` when this session has no name, `orchestrator_not_own_process`, `orchestrator_name_not_unique`, `invalid_value` for a `--scope` outside the name grammar, `task_state_lock_busy`, ...): nothing was recorded - print one line naming `error.kind`, plus `error.remediation` verbatim when present (for `orchestrator_needs_name`: name it with `/rename <name>`, then `/lets:start --main` again); main mode continues unrecorded. The boundary above is already saved.
- A `not_supported` stub reason: one line, then continue.
- written: read the record back -

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
lets peers orchestrator --session "$CLAUDE_CODE_SESSION_ID" --cwd "$LETS_PROJECT_ROOT" --json 2>/dev/null
```

  `{LETS_GATES}` is not `strict` (missing reads as `standard`) -> one line `Gate level {LETS_GATES}: sessions talk without per-message confirmation`, and no Standing question (the recorded grant governs `strict` only). `{LETS_GATES}` is `strict` -> `self_record.standing` is `on` or `off` (an existing record keeps its grant): one line - `Standing authorization between {self_record.name} and the sessions bound to it: {on|off} (/lets:orc standing on|off changes it)`. `self_record.standing` is `""` (a new record, never asked) - ONE question:

Ask: gate confirm
```
AskUserQuestion(
  questions=[{
    question: "Sessions bound to {self_record.name} and it talk without per-message confirmation?",
    header: "Standing",
    options: [
      { label: "Allow (Recommended)", description: "Sends and in-direction replies both ways skip the Send? question; hard gates stay" },
      { label: "Ask per message", description: "Every message between it and a bound session asks its user first" }
    ],
    multiSelect: false
  }]
)
```

  **Allow** -> `lets worktree task-state set --self-orchestrator --standing on --json`; **Ask per message** -> `lets worktree task-state set --self-orchestrator --standing off --json`. A failed write: one line, the grant stays unasked. The full rule: `${CLAUDE_PLUGIN_ROOT}/protocol/peers.md` `## Standing authorization`.

**Launch mode (lets-d3wu3).** `LETS_LAUNCH_MODE` absent from LETS Config (unset or empty - an empty value is never injected) -> one line: "LETS_LAUNCH_MODE is unset - the sessions this orchestrator launches start in `default`; set it to the class this session runs in (`all-in` only when it runs with `--permission-mode bypassPermissions`) - `/lets:init`". A session cannot read its own permission mode, so nothing is inferred; set -> nothing.

Invoke `Skill(skill: "lets:orient", args: "caller=start")` - with no active task it degrades to branch + no-task + In flight + Next up + Project, which IS the PM triage surface. Keep it short - if the tracker has a deeper native dashboard, point the user at it in one line.

**Reopen archived and orphaned claims (merge-branch only).** `lets worktree release` (Orca's archive hook) leaves `.lets/cache/released-<task-id>` with one line `<id>|<branch>|<iso>|dirty=<bool>|unpushed=<bool>[|snapshot=<present|stale|missing>]` (older markers have no `snapshot=`) when a worktree goes away while it still named a task. List those markers oldest first; an id outside the detect-task gate class (`[A-Za-z0-9._-]`, no leading `-`) -> delete that marker with a one-line note. Resolve each remaining id, one block per id:

```lets-tracker
show task=<id>   # returns {id,title,status}
```

- `show` absent or a no-op (the none adapter): delete every marker, print one line `tracker keeps no task status - nothing to reopen`, ask nothing.
- `show` FAILED at runtime: keep that id's marker and print one line naming the failure (retried at the next main start).
- `closed`, or any status other than `in_progress`: delete the marker silently - nothing is claimed.
- `in_progress`: a candidate.

**Orphans - a worktree that vanished without a marker.** A worktree removed outside Orca's archive hook (gh >= 2.99 `gh pr merge --delete-branch` removes the head's linked worktree) leaves no marker at all. Find the claims that lost theirs:

```lets-tracker
list-by-status status=in_progress   # returns [{id,title,status}]
```

Keep the ids that pass the detect-task gate class and have no marker offered above, then ask Go about all of them in ONE call (single-quote each id):

```bash
command -v lets >/dev/null 2>&1 && lets worktree record --task '<id1>' --task '<id2>' --json
```

A row with `orphan=true` is a candidate too: in progress, a local trace (a task-state file or a local branch), no worktree holds it, no marker. It joins the same question and the same 3-id cap. An orphan has no marker to delete, so an unpicked one is offered again at the next main start - it stays visible until the task leaves `in_progress`. `list-by-status` absent or failed, `record` failed, or no `lets` binary: one line, no orphans.

No candidates -> ask nothing. Otherwise ask, offering at most 3 ids (the rest keep their markers; orphans past the cap are offered next time):

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "These tasks are still in progress but their worktree was archived or vanished{, with uncommitted or unpushed work when the marker says so}. A task with an open PR is in progress too - pick only abandoned work. Set which back to open?",
    header: "Reopen",
    options: [
      { label: "<id>", description: "Branch {branch} archived{; dirty/unpushed}; picking sets the task back to open" },
      { label: "<orphan id>", description: "No worktree and no marker; record {record.state}; picking sets the task back to open" },
      { label: "Keep all", description: "Nothing changes; archived markers are not shown again" }
    ],
    multiSelect: true
  }]
)
```

For each picked id (`Keep all` picks none):

```lets-tracker
set-status task=<id> status=open
```

`set-status` absent -> print the degradation line (nothing changed); failed -> say so loudly, never report it reopened. Then delete the markers of every offered marker id, picked or not.


### Step M2: Set the stance

Read `${CLAUDE_PLUGIN_ROOT}/protocol/roles.md` before this step unless its text is in your current context (who does what: the routes and the CLAIM bar) - an orchestrator routes decisions all session.

Tell the user, in one short paragraph: you're in main / assistant mode - no active task, staying on `$LETS_MERGE_BRANCH`, here to triage / groom / decide / route. Name the tools available: `/lets:backlog` (review / cleanup / `--fast` pulse), `/lets:opinion` (think through a decision or topic), `/lets:research` (sourced external answer), `/lets:status`, `create-task`, `/lets:note`.

Do **NOT** suggest `/rename` to a task slug (there is no task). Offer a generic slug like `/rename main` only if the user wants it.

### Step M3: Work the session (interactive)

Respond as the persona. Common moves and where they route:

| User intent | Route to |
|-------------|----------|
| Review / clean up the backlog | `/lets:backlog` |
| Quick no-agent backlog pulse | `/lets:backlog --fast` |
| Think through a decision / topic | `/lets:opinion <topic>` |
| Orient snapshot (where are we) | `/lets:status` |
| Deep dashboard / dependency view | the tracker's own native view, if it has one |
| New task | `create-task` skill (`tracker-write`: asks only at `strict`) |
| Capture a decision / fact / gotcha | where `## Discovery Logging` says it is owned (a rule: propose it for its file; a pointer or dated state: Claude Code's memory); a task's own: `/lets:note` |

Stay non-pushy; one suggestion at a time. The session continues in this stance until the user pivots to code or ends.

### Pivot to code (hand-off)

When the user signals concrete implementation ("let's build / fix / edit X"):

- **STOP** - main mode does not edit code. Per the merge-branch boundary, a task + branch are required first.
- Ask: input - offer via `AskUserQuestion` (header `Start work`):
  - **Claim a task** -> ask which, then Step 5.5 (Where to run); **Here** -> `Skill(skill: "lets:take-task", args: "<id>")`.
  - **Create a task** -> `create-task` skill, then Step 5.5; **Here** -> `take-task`.
  - **Stay in main mode** -> not ready to code yet; continue triage.
- On claim, `take-task` creates / switches the branch and the session leaves main mode (normal task flow resumes).
- A hand-off or a worker leaves this session in main mode with no claim.

### Main Mode Output

(No "Working on: {task}" box - there is no task.)

```
## Main Mode
No active task - project-assistant / PM stance on `{LETS_MERGE_BRANCH}`.

┌─ LETS - main ──────────────────┐
│  Triage?      /lets:backlog    │
│  Decide?      /lets:opinion    │
│  Status?      /lets:status     │
│  Start work?  /lets:start <id> │
└────────────────────────────────┘
```

## Output

(Main mode has its own output above; the box below is for the normal task flow.)

```
## Reminders
- Name this session: `/rename {slug}`
- Check context window: `/context`
- For technical decisions: `/lets:opinion`
- When task done: `/lets:commit` - `/lets:done` - `/lets:end`

**Working on:** **{task title}** (`{task-id}`) on `{branch-name}`

┌─ LETS ─────────────────────────┐
│  Plan?    /lets:plan           │
│  Check?   /lets:check          │
│  Note?    /lets:note           │
└────────────────────────────────┘
```

## Rules

- **NEVER start working without a selected task** (auto-create counts)
- **Every branch maps to exactly one task**
- If uncommitted changes exist, ask user what to do with them first
- If previous session had in-progress work, highlight it
- If user is already on the correct feature branch, skip branch creation
- Suggest `/lets:plan` for medium/large tasks
- Respond in user's language
