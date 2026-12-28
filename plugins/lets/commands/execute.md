---
description: Execute implementation plan from /lets:plan - inline, or delegated to named implementer subagents you review and correct
argument-hint: "[task-id|plan-path] [--status] [--solo|--implementers] [--gate per-commit|high-only|at-end] [--tests-at-end]"
---

# Execute Plan

Load an implementation plan and execute it - inline, or delegated: each commit-point chunk goes to a named implementer subagent, its diff is reviewed - by you or, under the run's gate policy, by the team's check - and corrections go back to that same agent. The plan provides the roadmap; the gates are the typed command and the stops of its gate policy.

**Plan is a roadmap, not a script.** Read real files before every change. Adapt cosmetically (a renamed variable, a line that moved). A change of the plan's APPROACH the team cannot settle is a **deviation** - see the Deviation gate in Step 5 - and STOPS the run; a silently adapted approach is a new, unapproved plan. Your own failures, moved anchors and an unplanned test file a Verify needs are not a stop: fix them, write a `**Deviation:**` note, continue (the core rules' deviation stop, at every level).

**Another agent instead of this session:** `/lets:handoff --execute --send [<tab>]` hands the plan to an agent tab of this worktree (Codex, Antigravity, Claude) as a self-contained brief; its commits come back UNVERIFIED for `/lets:review --branch`.

> When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`); the step's `Ask:` tag and the core `## Gates` table decide whether it asks.

## --auto mode

`/lets:execute --auto` is `--solo` under AUTO MODE (the core rules' `## AUTO MODE`), for a run nobody watches. It speeds up an already approved plan and lifts no gate. It differs from `--solo` only where nobody can answer: it REFUSES on `$LETS_MERGE_BRANCH` (Step 1), writes the pipeline-state marker, always runs `at-end`, and halts where `--solo` would ask - `blocked` marker, then the execute-blocked notify. It composes with a plan path, not with `--status`.

## Pipeline-state marker (under `--auto`)

A spawned autonomous session records its phase in a **per-task** marker file so N parallel worktrees don't clobber each other and a watcher can tell autonomous from interactive runs. **Per-task filename** (NOT a shared `pipeline-state` — `.lets/` is a symlink shared across worktrees): `.lets/cache/pipeline-state-<task-id>`, single line `<task-id>|<phase>|<iso>`, phase ∈ `planning | gate-clarify | gate-approve | executing | blocked | done`. Write helper (run at each transition; only under `--auto` — an interactive run writes no marker):

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel); mkdir -p "$LETS_PROJECT_ROOT/.lets/cache"
printf '%s|%s|%s\n' "{TASK_ID}" "{PHASE}" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$LETS_PROJECT_ROOT/.lets/cache/pipeline-state-{TASK_ID}"
```

`execute --auto` writes `executing` when implementation starts (Step 5), `blocked` on a hard-stop (with the notify), `done` on completion (Step 6). **Keep in sync:** the same contract + helper live in `plan-workflow.md` (which writes `planning`/`gate-clarify`/`gate-approve`).

**Execute-blocked notify.** On a hard-stop under `--auto` (3×-fail / fabrication / a gated op reached / `$LETS_MERGE_BRANCH` refused), after writing the `blocked` marker, send the one notification of `## Progress and time` with the title `{task title} ({TASK_ID}): execute blocked - needs you` and the reason as its body. Best-effort — the run also halts visibly in-band. With the blocked marker, also mirror it onto the Orca card:

```bash
[ "{LETS_LAUNCHER}" = "orca" ] && lets orca card --phase blocked --comment '{reason}' --json 2>/dev/null || true
```

## Step 1: Active Task Detection

**Positional argument** — if it is a path (ends in `.md` or contains `/`), it is a **plan-path**: bind `{PLAN_ARG}` to it (Step 2 consumes it and skips slug derivation) and skip the task resolve-and-claim below. Otherwise treat it as a `<task-id>`.

Use the **detect-task** skill to find the active task: `Skill(skill: "lets:detect-task")`.
If not on a feature/worktree branch and no in-progress task found - ask user which task to execute.

If invoked with an explicit `<task-id>` argument and it is not already the active/in-progress task (e.g. a spawned `execute --auto <id>` in a fresh worktree), resolve-and-claim it per the **detect-task** *explicit task-id argument* convention before resolving the plan - don't re-paraphrase the logic; that section is the single source of truth (incl. the AUTO-MODE entry-claim carve-out). `--orc` is stripped per that convention before the task-id test.

**If on `$LETS_MERGE_BRANCH`** — `/lets:execute` usually expects a feature branch.

**Under `--auto`: REFUSE, do NOT show the soft-gate.** Autonomous editing of the merge-branch must never be auto-authorized — trunk-mode is a deliberate human opt-in (via the take-task picker), and an unattended session cannot answer an `AskUserQuestion`. Write the `blocked` marker, fire the execute-blocked notify (body: `needs a feature branch`), and stop. A human re-runs on a feature branch, or opts into trunk-mode interactively (without `--auto`). `--auto` speeds an *authorized* path; it is not authorization to start editing `$LETS_MERGE_BRANCH`.

Without `--auto`, soft-gate before proceeding - a `choice`: `{LETS_GATES}` is `strict` or `standard` (or missing) -> the card below; `minimal` -> no card: an active task on this branch is the owner's trunk-mode pick -> **Continue here**; none -> **Take a branch**; say which in one line.

Ask: choice
```
AskUserQuestion(
  questions=[{
    question: "You're on {LETS_MERGE_BRANCH}. /lets:execute usually wants a feature branch. Proceed?",
    header: "Trunk-mode",
    options: [
      { label: "Take a branch (Recommended)", description: "Stop, take a feature branch via /lets:start" },
      { label: "Continue here", description: "Proceed in trunk-mode (plan lookup uses task-id)" },
      { label: "Cancel", description: "Stop, return to work" }
    ],
    multiSelect: false
  }]
)
```

**Handle response:**
- **Take a branch (Recommended)** -> stop. Inform user: "Run `/lets:start <id>` and pick **Branch**, then `/lets:execute` again."
- **Continue here** -> proceed to Step 2 (trunk-mode is detected at runtime by Step 2's `[ "$BRANCH" = "{LETS_MERGE_BRANCH}" ]` check; no flag passed).
- **Cancel** -> stop, return to user.

## Step 2: Load Plan

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
BRANCH=$(git branch --show-current)
PLAN=""; IDEA_REFUSED=""

# Explicit plan-path argument wins: `/lets:execute <path-to-plan>.md` skips slug derivation
# entirely (the escape hatch for detached HEAD / unresolved task-id / cross-worktree cases).
# {PLAN_ARG} = the orchestrator-substituted path argument, empty when none was passed.
if [ -n "{PLAN_ARG}" ] && [ -f "{PLAN_ARG}" ]; then
  PLAN="{PLAN_ARG}"
  # An idea document is not a plan: never execute one, even by explicit path.
  if printf '%s' "$PLAN" | grep -q -E -- '-idea(-v[0-9]+)?\.md$'; then
    echo "This is an idea document - run /lets:plan to turn it into a plan."; PLAN=""; IDEA_REFUSED=1
  fi
fi

if [ -z "$PLAN" ] && [ -z "$IDEA_REFUSED" ]; then
  # Derive slug: trunk-mode uses task-id (plan.md saves <date>-<HHMM>-<task-id>-plan.md);
  # otherwise the branch slug (covers feature/* and worktree-* branches).
  # ${TASK_ID} is substituted by the orchestrator from the Step 1 detect-task result.
  if [ "$BRANCH" = "{LETS_MERGE_BRANCH}" ]; then
    SLUG="${TASK_ID}"
  else
    SLUG="${BRANCH#feature/}"
  fi

  # Guard: an empty slug (detached HEAD, or unresolved task-id in trunk-mode) would collapse the
  # glob to *.md -> global latest -> another worktree's plan.
  if [ -z "$SLUG" ]; then
    echo "Could not derive a plan slug (detached HEAD or unresolved task-id). Pass a plan path (/lets:execute <path>.md) or run /lets:start."
  else
    # Latest plan for this slug - by id: <date>-<HHMM>-<task-id>-plan.md and the old
    # <task-id>-<slug>.md; a file that ends in the id needs an explicit path. Scoped, NOT global latest: .lets/plans is shared across worktrees via symlink.
    # task-id first (artifact-path naming, lets-05c4s); branch slug = only without a task id
    [ -n "${TASK_ID}" ] && PLAN=$(ls -t "$LETS_PROJECT_ROOT/.lets/plans/"*"${TASK_ID}"-*.md 2>/dev/null | grep -v -E -- '-idea(-v[0-9]+)?\.md$' | head -1)
    [ -z "${TASK_ID}" ] && PLAN=$(ls -t "$LETS_PROJECT_ROOT/.lets/plans/"*"${SLUG}"*.md 2>/dev/null | grep -v -E -- '-idea(-v[0-9]+)?\.md$' | head -1)
  fi
fi

[ -n "$PLAN" ] && { echo "PLAN=$PLAN"; grep -m1 '^\*\*Task:\*\*' "$PLAN"; }
```

**Whose plan it is.** With no plan path typed, read the plan's `**Task:**` line first. It names another task -> never execute it: take the next newest match whose line names this task and print its `PLAN=` path, else the no-plan message below. No such line (an old plan) -> judge by its content. No task id known -> nothing to compare: keep the branch's match and name its task.

Keep the echoed `PLAN=` path: it is the plan this run executes, and Step 6 records it as `{PLAN_USED}`.

If the explicit path was an idea document (`IDEA_REFUSED`), stop after that one line.

If no plan found:
> "No plan found for this task. Run `/lets:plan` first to create one."

Exit with LETS box suggesting `/lets:plan`.

## Step 3: Handle --status (exit early)

If argument is `--status`:

`Plan:` is the `PLAN=` path Step 2 kept after its **Whose plan it is** check - no second lookup.

**Tracker protocol:** `Skill(skill: "lets:protocol-tracker")` before this and any later `lets-tracker` block here, unless its text is in your current context.

```lets-tracker
show task=<task-id>
```

Resolve the session boundary through the shared reader - `Skill(skill: "lets:session-boundary")` - and read its echoed `SESSION_BOUNDARY` / `SESSION_RANGE_DESC`. Do NOT read the `session:` line here; report the range with its qualifier, never a bare number.

```bash
# {SESSION_BOUNDARY} is the ref the skill echoed; `none` means it resolved no boundary.
git log --oneline {SESSION_BOUNDARY}..HEAD
```

```
## Execution Status: **{task title}** (`{task-id}`)

Plan: {resolved plan path}
Commits this session: {N}

{commit list}
```

```
┌─ LETS ─────────────────────────┐
│  Continue?  /lets:execute      │
│  End?       /lets:end          │
└────────────────────────────────┘
```

Exit after showing status.

## Step 4: Plan Validation

Quick check before running:

1. Read the plan file
2. Extract file paths from `Create:` and `Modify:` sections
3. No unfinished run record, and a commit made after this plan was written touches files of a chunk without `[DONE]` (the owner committed it, or a run was cut off before the mark) -> compare the chunk's tasks with the code at HEAD, never with a commit message - a reverted chunk is not there. HEAD holds everything they ask for -> mark its tasks that name a file `[DONE]` and remove its `Stopped for review` line; a task that names no file is never marked here, it runs. HEAD holds a part -> leave it unmarked: the run finishes the rest. You cannot tell -> Ask: input - ask in words (under `--auto` that is a halt). Then: every task is `[DONE]` -> an unfinished run record and `--solo` -> Step 4.5 stops; the owner's message names a fix -> Step 6 **A correction in words**; an unfinished run record -> resume it (5-D.7); no `Final checks: settled on <sha>` line whose sha is HEAD -> Step 5-F, after the check lists below; otherwise print the Step 6 final summary again (from the run record when there is one, else from the plan and `git log`), without its tracker comment, and stop. Otherwise, for tasks not marked `[DONE]`: check that each `Modify:` target exists or an earlier task creates it
4. For tasks not marked `[DONE]`: check that no `Create:` target already exists

**If all OK:**
Present plan summary (title, task count, key files), then proceed to Step 4.5.

**If something does not match:** a moved or already-created file that leaves the plan's approach intact -> adapt, say so in one line, continue to Step 4.5. Under `--auto`, a mismatch that puts the approach in doubt is the deviation hard stop: write the `blocked` marker, fire the execute-blocked notify, halt.

**Otherwise, when the approach is in doubt**, Ask: input - use AskUserQuestion. Unless `--auto`, add the "Ask orchestrator" option per the Orchestrator offer protocol (Act shape; load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer).

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Plan drift detected: {details}. How to proceed?",
    header: "Drift",
    options: [
      { label: "Execute anyway", description: "Adapt implementation to current state" },
      { label: "Re-plan", description: "Run /lets:plan to update the plan" },
      { label: "Cancel", description: "Don't execute" },
      { label: "Ask orchestrator", description: "Stay at this gate; /lets:orc ask with the drift details" }  /* only per Orchestrator offer */
    ],
    multiSelect: false
  }]
)
```

**Handle response:**
- **Execute anyway** -> proceed to Step 4.5
- **Re-plan** -> invoke `Skill(skill: "lets:plan")`
- **Cancel** -> stop, return to the user
- **Ask orchestrator** -> `Skill(skill: "lets:orc", args: "verb=ask footer=none text=Plan drift before executing: {details}. Execute anyway or re-plan?")`. After the reply is relayed, show this gate again without that option - the user picks.

**Checks - two lists (both paths).** The project's own rules decide first: read CLAUDE.md, `.claude/rules/*.md` and any doc they point to for when a check runs - a line such as "the expensive gates run once on the final head" or "run `make lint` after every change" puts that check in the list it names. The CI-file scan fills only what those rules leave open: the repo's CI workflow files (e.g. `.github/workflows/*.yml`) and the Makefile targets they call. Split what you find into two lists:
- `CHUNK CHECKS` - cheap, limited to the files a chunk or task touches: its Verify commands, the tests of the touched files or packages, a linter limited to those files where the tool allows it.
- `FINAL CHECKS` - the project-wide gates: full lint, static analysis, the full suite, the CI-pipeline equivalent. They run ONCE, on the final head (Step 5-F), on the inline and the delegated path alike - never per task, never per chunk.

**Checks the plan already names.** A plan task or Verify command that is a `FINAL CHECKS` command is deferred to Step 5-F - it runs once there, not in the task or chunk; a caller task made only of final checks is satisfied by Step 5-F. Print ONE line per deferred item - `deferred to 5-F: <command> from Task N` - never drop a plan's check silently. A targeted Verify (the touched files or packages) stays per task / chunk.

**Tests at the end.** With `--tests-at-end`, or the owner asking for it in words, every command that runs tests is deferred to Step 5-F the same way, targeted ones included; a build, a lint of the touched files or a grep stays in the task or chunk. Write each one as `Deferred: <command>` under its task in the plan file: Step 5-F and a resumed run read those lines, not the flag. A fix that comes later writes its own lines before its work starts - under its `### Task F<n>`; the failed command that task repairs is never deferred, by this rule or the one above. A red run the plan asks for is never deferred: skip it and say so in one line.

Every check runs in its check mode; a target that rewrites files (a formatter in write mode) is never a check. No CI workflow and no rule -> each list reads `none found`, and the printed launch plan's warnings (delegated) or the Step 5 summary (inline) say so.

## Step 4.5: Choose Execution Mode

Two choices, no question.

**Who writes the code.** `--solo` - this session, in a team worktree too. `--implementers` - implementer agents: Step 4.6, Step 4.7, then Step 5-D. Neither typed -> an unfinished run record of this task (no `finished_at`) -> **Implementers**, which resumes it (5-D.7); else a chunk without `[DONE]` that has a `Stopped for review` line -> this session, said in one line: it stopped that chunk for its review; else by place: **Implementers** in a team worktree (`lets worktree info --json` -> the top-level `team` field set), this session (Step 5) elsewhere. Both -> REFUSED with one line. Who edits in a team worktree is `protocol/roles.md` `## Team flow`; a typed `--solo` is the owner's word to edit here. **One writer first:** while an implementer of this tree is listed `running`, a run in this session stops with one line: wait for it, or stop it (5-D.6). Over an unfinished run record `--solo` stops too, with one line (under `--auto` that is a halt): `an implementer run of this task is not finished - /lets:execute resumes it; to leave it, say "discard the run"`. The owner says so -> 5-D.7 **Discard the run**.

**Where the owner stops the run.** **`--gate <per-commit|high-only|at-end>`**, for both writers, over the level's default (`per-commit` at `strict`, `at-end` at `standard` / `minimal`): `per-commit` - before every commit is taken; `high-only` - at a Risk high or unmarked chunk; `at-end` - at no chunk. On a resumed delegated run a typed `--gate` replaces the record's `gate_policy` for the chunks not accepted yet, and the record's `approval` names that command too; without one the record's `gate_policy` stays. The run keeps its `commit_policy`: a chunk its implementer committed is reviewed by sha, and when the new gate is `per-commit` say in one line that its stop comes after the local commit. Everything else runs to the end; a stop that needs the owner sends one notification (`## Progress and time`).

**`--tests-at-end`** defers every test to Step 5-F, for both writers (Step 4).

**`--auto`** is `--solo` for the autonomous pipeline (`## --auto mode`). `--auto` with `--implementers` is REFUSED, and under `--auto` any `--gate` value other than `at-end` is REFUSED, each with one line.

An unknown flag (an old `--team` included) is named in one line and ignored. `--step` (`--step-by-step`) -> stop before anything starts with one line: `use --gate per-commit` - its owner asked for stops.


## Step 4.6: Split the plan (Implementers only)

Everything here is derived from the plan's existing `### Task N` sections - their `**Files:**` Create/Modify paths and their `**Commit:**` blocks. No other marker decides the split. The plan's `### Groups` list and a task's `**Needs:**` line are input for step 4: start from them, apply its rules, and where they disagree the rules win and the launch plan's Why says so.

**1. Classify every task, in document order:**

| kind | rule | who runs it |
|---|---|---|
| **caller task** | no `Create:` / `Modify:` path (`**Files:** none`, a check, a smoke, a tracker step) | this session, inline, in plan order |
| **chunk** | a maximal run of consecutive non-caller tasks ending at the first one whose `**Commit:**` is a real commit (not `none`); a non-caller task with `**Commit:** none` extends the run | one implementer |
| **malformed** | a run of non-caller tasks with no real commit before the next caller task or the end of the plan | nobody - refuse delegation (below) |

A `[DONE]` task is committed: classify it, show it in the table with Owner `done`, and never dispatch or run it. A `[DONE]` caller task is recorded `state: done`, and a chunk whose tasks are all `[DONE]` is recorded `accepted`, in no group and with no commit, from the start; a chunk with some of them holds only the others. Done chunks keep their ids, so a new chunk never takes an old chunk's report file. Chunk ids are `c1`, `c2`, ... in plan order; a `### Task F<n>` is a chunk of its own, `f<n>`. A chunk's **allowlist** is the union of EVERY path its tasks' Create/Modify items name - one item may name several (`Modify: a.md (:10) and b.md (:20)`), and taking only the first drops a planned file. A target that cannot be read as a path unambiguously refuses delegation (below).

A chunk's **Risk** is `high` when any of its tasks says `**Risk:** high` or its commit task has no `**Risk:**` line - missing = high; otherwise `low`. Review depth follows it.

**Files audit - a GATE.** Every path a task's step text creates, edits, renames or deletes must appear in that task's `**Files:**` (a path named only to read or cite is not a touch). Resolve the Files: lines first:

- expand `{a,b}` brace sets (`worktreecmd/{switch.go,team.go}` -> two paths);
- a bare name (no `/`) resolves, in this order: to the directory of the previous path on the same Files line only when the file exists there at BASE or the task creates it there (`info.go`, `info_test.go` -> both in `info.go`'s directory); else to the repo root when it exists there at BASE or the task creates it there (`plugins/lets/rules/lets-rules.md`, `CLAUDE.md` -> `CLAUDE.md` at the root); else it is unresolvable - a warning, never a refusal;
- a task's `Files add:` Amendment lines count as its Files.

Only a FULL path a step's text touches that is still missing from Files after this expansion refuses delegation (below), naming each task and path - it would put the implementer outside its allowlist, a certain deviation; fixing the plan's Files: lines, or `/lets:plan`, clears it. A name that cannot be resolved, or resolves ambiguously, is a warning in the `### Warnings` block, never a refusal.

**Removed-symbol check - a WARNING only.** Best-effort: for each symbol (function, type, flag, file, heading) a commit point's text removes or renames, grep the text of every LATER commit point for it. A later use is listed as a warning in the printed launch plan; it never refuses delegation - a grep over prose cannot prove a use.

**Anchor check against BASE - a WARNING only.** `BASE` = `git rev-parse HEAD` now. Mechanically check every `file:line` anchor the plan names (the line still holds what the plan says it holds), every pin counter (a count the plan or its tests fix, e.g. "exactly 3 Review gates" - count it in the file) and every path a Verify command names (it exists, or a task creates it). Read `${CLAUDE_PLUGIN_ROOT}/protocol/agents.md` (`## Team mode`) before this dispatch unless its text is in your current context. The checker comes from `Skill(skill: "lets:member-run", args: "op=route command=execute roles=explorer spawn=no fallback=inline")` (`spawn=no` - nothing is spawned before Start): a `member` line -> that standing explorer takes it through `member-run` (`op=next scope=<callsign> name=<name> id=<agentId>`, `role=lets:explorer`, `report-file=` the absolute `.lets/cache/run-{TASK_ID}-{RUN}-plan-explorer-n0.md`, which its brief also names as `REPORT_FILE:`); `member_busy` or `agent_gone` on that member, or no `member` line - else this session inline. Its report is read with `Skill(skill: "lets:member-run", args: "op=receive scope=<callsign> name=<name> id=<agentId> brief-file=<its brief> report-file=<that path>")` on every notification - before every `op=receive` re-read the team file's `## 7` and pass `dismissed` when it now holds a `Dismissed: <name> (lead <session6>)` line for that member (`## Team mode` item 5) - READ EVERY REPORT IN FULL; peek, one nudge, collect `retry=no` run inside it; never a retry, since nothing is spawned before Start. A mismatch is a warning listed in the printed launch plan, and so is a GAP, never a clean check; it adds no gate and no option.

**Chunk checks.** Every chunk brief carries the Step 4 `CHUNK CHECKS` as `CHUNK CHECKS:`. A `FINAL CHECKS` command never goes into a brief, except the failed one a fix chunk repairs - the lead runs those once in Step 5-F.

**2. File-sharing sets.** A caller task is a barrier: nothing before it may still be open when it runs, and nothing after it starts before it is done. A chunk holding a task that the plan's `### Groups` lists `after all` is a barrier too, when the run has more than one group: it is sent once every chunk before it is accepted and landed, runs in group `a`, and does not merge the groups whose output it uses. Within each stretch between barriers, two chunks share a set when their allowlists share a path, directly or through another chunk of the stretch. Sets keep plan order; groups (step 4) are built from them.

**3. Show the split** - printed at Start after the Step 4.7 launch plan (5-D.2). Every task exactly once, then the warnings, then the checks:

```
### Plan split

| Task | Owner    | Group | Risk | Allowlist             |
|------|----------|-------|------|-----------------------|
| 0    | caller   | -     | -    | none                  |
| 1-2  | chunk c1 | a     | high | a.md, b.md, cli/x.go  |
| 3    | chunk c2 | a     | low  | a.md                  |

### Warnings
- removed symbol: `oldName` removed by c1, still used by Task 3
- anchor: `a.md:120` no longer holds "Step 2" at BASE

### Checks
- chunk (every brief): {CHUNK CHECKS | none found}
- final (once, on the final head - Step 5-F): {FINAL CHECKS | none found}
```

A task missing from the table, or listed twice, is a derivation error: stop and say which. The Allowlist column names every path, so a dropped file is visible before Start. No warnings -> `### Warnings` reads `none`.

**4. Group the chunks.** Parallel where the plan allows it. In each stretch between barriers two chunks belong to one group when they are in one file-sharing set, when one uses what the other adds or changes ("file-disjoint is not independence"), or when their checks cannot run at the same time - a shared database, container, port or stand slot - or you cannot tell. All chunks are one group when `git --version` is older than 2.45, which `lets integrate` needs. Group `a` is the main group: the riskiest work, or the closest to what the team's implementer did before, and any chunk whose checks need untracked files a fresh worktree lacks; it runs in the task worktree and may hold chunks of every stretch. Every other group is temporary: chunks of one stretch, its own implementer, its own isolated worktree. At most three implementers run at once, the main one and two temporary; a further group starts when a temporary group has landed. **Files-disjoint gate across groups:** no path may sit in the allowlists of two groups of one stretch. Only one group, or the owner asked for one implementer -> every chunk is group `a`, said in one line: `one implementer: {why}`. A barrier waits until every chunk before it is accepted and landed.

**Holds (a pipelined run).** A chunk that uses what a `Risk: high` chunk of its group adds or changes waits for that chunk's clean team check, or for its Accept. Its Group cell says so (`a, waits c1`) and the record keeps it (`waits_for`). Nothing else waits but a barrier (step 2), and no hold waits for the owner.

**Refuse delegation** - stop before anything starts, with one line saying why and what clears it (`/lets:plan`, or `/lets:execute --solo`) - when any task is malformed (name it); when the Files audit fails (name each task and path); when the plan has no chunk at all; when no task has a `**Files:**` block (a hand-written plan cannot be split); or when any task's execution itself (not one conditional sub-step inside it) depends on something learned during the run - read each whole task section; a heading or opening line such as `only if`, `only when`, `only on` (any case) or `run this task if ...` is the usual sign. A delegated run dispatches every chunk, so such a plan runs inline, where the condition is judged when the plan reaches it.

## Step 4.7: Launch plan (proposal)

Before Start (5-D.2), read the plan and decide how to run it. This is reasoning about THIS plan, not a fixed rule: Step 4.6 says what may run apart, and each Why states the rule applied. The inputs:

- the plan's blocks (its `### Groups` list, its `**Unit:**` lines or an execution-order table, when it has them) and the Step 4.6 chunks and groups;
- each chunk's Risk (Step 4.6);
- the Files audit: which groups are file-disjoint;
- dependencies: a chunk that needs another chunk's output (a function, a flag, a file it creates) runs serially after it, whatever the files say - file-disjoint is not independence.

It names seven choices, each with a one-line reason:

| Choice | What it names |
|---|---|
| Implementers | how many, each by its name, and the blocks or chunks each one owns |
| Isolation | which implementers run isolated (every temporary group) and which run in the task worktree |
| Model | the model of the implementers spawned in this run: the owner's word, else the `model` cell of the team's implementer row, else `sonnet`. A team implementer already live keeps its own - say so when the owner named another |
| Integration order | the order in which chunks land in the task branch |
| Pipelined | whether an implementer starts its next chunk before the previous one is accepted - the run's commit policy, `pipelined` or `lead`, which the printed plan names: `pipelined` under `at-end` and `high-only`, `lead` under `per-commit`. The Why names each chunk that waits, and with `--tests-at-end` that a hold then rests on reading, not on tests |
| Gate policy | the level's default (`{LETS_GATES}`: `strict` -> `per-commit`, `standard` / `minimal` -> `at-end`) unless `--gate` sets one: `per-commit` (your Review gate before every commit), `high-only` (your gate on Risk high or missing only) or `at-end` (the team flow accepts, you read the final summary) - 5-D.5 dispatches on it |
| Overrides | which choices the owner's words or `--gate` fixed |

```
### Launch plan

| Choice            | Proposal                                  | Why                                           |
|-------------------|-------------------------------------------|-----------------------------------------------|
| Implementers      | 2: impl-{RUN} owns c1-c3, impl-{RUN}-b owns c4-c5 | c4-c5 share no file with c1-c3 and use nothing they add |
| Isolation         | impl-{RUN}-b isolated, impl-{RUN} in the task worktree | group b is temporary |
| Model             | sonnet | the default |
| Integration order | c1-c3 in plan order; c4, c5 between them | each lands when the main implementer is free |
| Pipelined         | yes; c2 waits for c1 | `at-end`; c1 is Risk high and c2 calls what it adds |
| Gate policy       | at-end                                    | the level's default (`standard`)              |
| Overrides         | none                                      | -                                             |
```

**The owner's words win.** What the owner asked for in the message that typed the command - one implementer, no pipelining, a model, a gate policy - replaces the choice, and its Why reads `you asked`; a `--gate` reads `fixed by --gate`. What cannot hold for this plan is said in one line and the run does not start. Said during the run, it applies to chunks not sent yet: one implementer -> temporary groups that have not started join group `a`; no pipelining -> every unsent chunk waits for the one before it (`waits_for`). Nothing is spawned before Start.

## Progress and time (both paths)

**The progress line** - one line after each inline task, each delegated Accept (the pipelined "Accept makes no commit" included), each correction round sent, and each Step 5-F check:

```
Progress: {id} {done <sha> | accepted <sha> | round <n> sent | final check <cmd> pass|fail} - {k}/{n} {tasks|chunks} done, next {id | final checks | none} - {id} took {d} - {D} since the {anchor} (execute {E})
```

**Times.** `date +%s` at the execute start, at each task / chunk start and end, and around Step 5-F. The `{anchor}` is the task's start, the first that exists: the branch's creation (its oldest reflog entry) -> `branch created`; else the task's oldest plan file (`.lets/plans/{date}-{HHMM}-{task-id}-plan*.md`) -> `plan start`; else the execute start -> `execute start`. The line always names its anchor; a value no longer in context is left out, never guessed. A branch checked out from a remote stamps the checkout, not the task start; no reflog (`core.logAllRefUpdates=false`, older than 90 days) falls through to the next anchor; on the merge branch (trunk mode) the reflog is skipped - its oldest entry is the clone, not the task. Never a session's start time (task-state session fields) - that is not the task's start.

**Tell the owner the run stopped.** Every question to the owner from Step 4 on, every stop there that asks nothing (the run cannot go on by itself), every halt under `--auto` and the final summary is preceded by one notification, in interactive runs too. Skip it only when the owner's own message or pick led straight there: no edit, no commit, no agent report and no check command (a test, a lint, a build) in between. Under `--auto` it is never skipped.

```bash
lets notify --cwd "$(git rev-parse --show-toplevel)" --title '{task title} ({TASK_ID}): execute waits for you' --body '{what it asks, one line}' --json 2>/dev/null || true
```

A `'` inside a value is written `'\''`.

## Step 5: Run inline

The typed `/lets:execute` is the code-write approval: no plan mode, no second plan document, no further question. Present the plan summary, then start.

```
## Ready to Execute

**Plan:** {plan title}
**Tasks:** {N} implementation tasks
**Key files:** {top 3-5 files from plan}
**Final checks:** {FINAL CHECKS | none found}
**Stops:** {per-commit | high-only | at-end}{, --auto}
**Started:** {time} ({anchor})
```

Run every task in plan order, to the end. Read the current state of the files the plan references (to detect drift) before the first edit. A chunk is the tasks up to the next commit point; its Risk is Step 4.6's (missing = high). Commit only at the plan's commit points, after the chunk's checks. Before a commit stage exactly the chunk's files, by name; another path already staged -> Ask: input first - name it and ask in words whether it leaves the index or joins the commit (under `--auto` that is a halt):

- **The gate policy does not stop here** (`at-end`; `high-only` on Risk low) -> `Skill(skill: "lets:commit", args: "approved=run")`.
- **It stops here** (`per-commit`; `high-only` on Risk high or missing) -> first add the line `Stopped for review` under the chunk's first task in the plan file, then 5-D.5's `complete` Review card, "This session" in place of `{agent}` and the full patch as its preview. **Accept** -> `Skill(skill: "lets:commit", args: "approved=review-accept")`. **Correct** -> Ask: input - ask in words, edit, run the chunk's checks again, show the card again. **Stop** -> nothing more is edited; the diff stays uncommitted and the line stays. `/lets:execute --solo` reopens this review.

No explorer or skeptic checks a chunk this session wrote.

**Under `--auto` (inline runs only):** write the `executing` pipeline-state marker, then implement. `approved=run` lets a new file the plan names in a `Create:` line of the committed tasks through without the commit skill's new-file question; any other new file nobody named still asks - nobody can answer unattended, so that commit is a halt: write the `blocked` marker, fire the execute-blocked notify (body = the new paths) and stop, uncommitted. Hard-stops still halt (push/PR/close/external gated; 3×-fail; fabrication; `$LETS_MERGE_BRANCH` refused per Step 1) — on any halt, write the `blocked` marker + fire the execute-blocked notify.

**Progress tracking:** `[DONE]` means committed: append it to the `### Task N:` heading of each task of a chunk in the plan file right after the chunk's commit, never before (a task that changes no file: when it has run, or when its every command is deferred to Step 5-F). On re-entry skip the `[DONE]` tasks. Uncommitted changes in files that chunks without `[DONE]` name are the unfinished or stopped work of the first such chunk: finish it, then its checks and its stop above, before any other task; a chunk marked `Stopped for review` shows its card whatever the gate policy now is (under `--auto` that is a halt), and the commit after its Accept removes the line; one whose changes the owner took out has nothing to show -> remove the line and run its tasks again; you cannot tell whose they are -> Ask: input - ask in words (under `--auto` that is a halt). Uncommitted changes in any other file are not the run's: name them and leave them out of every commit. After each task print the progress line (`## Progress and time`). A commit point's Verify commands that share a runner run as ONE batched run, unless the plan asks for a red run first.

After the last task -> Step 5-F. Before Step 6, compose `{RUN_TIMES}` (execute start -> last task; per-task durations; final checks duration) and `{FINAL_RESULTS}` (the Step 5-F results) from this run's own timestamps - the same strings 5-D.9 composes for a delegated run; a value no longer in context stays empty, never guessed. Then Step 6. A command Step 4 deferred to Step 5-F is not run in a task, caller or not.

**Deviation gate (every mode, every task).** Before each edit, compare reality with the plan step. A deviation is a change of the plan's approach the team cannot settle, not a line of code: a dependency/tool behaving differently than the plan assumed (other API, parameters, version); a step infeasible as described; a file/module the plan never names becoming necessary. **Not a stop, at any level** (the core rules' deviation stop): your own failures - a task's Verify that fails because of your change and that you can fix inside the plan -, a moved anchor, and an unplanned test file a task's Verify needs: fix them, write a `**Deviation:** ...` note under the task in the plan file (what differed, what you did, any path you added), continue. A Verify that still does not match after that, or a fix that would change the approach, is a deviation. On a deviation: STOP - no further edits - and show what the plan expected, what reality is, and what each option would change. Unless `--auto`, add the "Ask orchestrator" option per the Orchestrator offer protocol (Act shape; load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer). Then:

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Reality diverges from the plan at Task {N}: {one-line expected vs actual}. How to proceed?",
    header: "Deviation",
    options: [
      { label: "Adapt as described", description: "Apply the adaptation spelled out above, then continue the plan" },
      { label: "Re-plan", description: "Stop executing; update the plan via /lets:plan first" },
      { label: "Cancel", description: "Stop here; nothing more is edited" },
      { label: "Ask orchestrator", description: "Stay stopped; /lets:orc ask with expected vs actual" }  /* only per Orchestrator offer */
    ],
    multiSelect: false
  }]
)
```

- **Adapt as described** -> apply exactly the adaptation shown, note it in the plan file under the task (`**Deviation:** ...`), continue.
- **Re-plan** -> stop; invoke `Skill(skill: "lets:plan")`.
- **Cancel** -> stop, return to the user.
- **Ask orchestrator** -> execution stays stopped; `Skill(skill: "lets:orc", args: "verb=ask footer=none text=Task {N}: expected {X}, actual {Y}. Which way?")`. After the reply is relayed, show this Deviation gate again without that option. A peer's answer never adapts the plan by itself - the user picks.
- **Under `--auto`** (unattended - cannot ask): a deviation is a HARD-STOP. Write the `blocked` marker, fire the execute-blocked notify (the same title as every blocked stop, body = the one-line expected vs actual), and halt. Never adapt silently.

The plan file provides the roadmap; the typed command and `## Gates` provide the gates.

## Step 5-F: Final checks (both paths)

Run every `FINAL CHECKS` command (Step 4), and the CHUNK CHECKS of every landed temporary chunk that none of them covers, once, from the repository root, on the final head - name `git rev-parse --short HEAD` with the results - and record its start and end (`## Progress and time`). Also run every test command deferred from a task or chunk (the plan's `Deferred:` lines), once, and list each by its command; one that a `FINAL CHECKS` command already covers is reported under that command. Per check:
- **pass** -> its line in the result.
- **fail, pre-existing** - judged by running that same check once at `{start}` in the baseline worktree (**Baseline** below) - never a checkout in the task tree. Compare the failure SETS, read from the two outputs (failing test names, lint findings - no parser): pre-existing only when the head's failures are the same set as the baseline's -> reported as `pre-existing` with its output; never fixed here, never a stop. Any failure present only at the head is caused by the run. A baseline of `none`, or one that cannot run (setup, dependencies, build), is inconclusive -> treated as caused by the run, and the report names the check and why the baseline could not run.
- **fail, caused by the run** -> add it to the plan as a fix task, `**Risk:** high` (Step 6 **A correction in words**): its Files are the paths the fix names, chosen by the lead from the failure and the files the run's commits changed; its `Fixes:` names the chunk the failure comes from (the deferred command's task, or the chunk that changed the failing file); its Verify is the failed command, also under `--tests-at-end`. It runs under the gate policy, and in a delegated run the main implementer writes it, never this session. Then run the FULL list again on the new head, the deferred tests included.
  - A fix that changes the plan's approach is a deviation stop; the same check failing a third time is the 3-failures stop; under `--auto` an unfixable failure is a hard stop (blocked marker + notify).

**Baseline.** Both paths: `{start}` here = the `BASELINE` this block prints - computed again on every run, never taken from context or the run record, and never `HEAD`: a resumed run's `HEAD`, and a first chunk's `base` after a re-plan, already hold the run's own commits. Earlier commits of the same branch count as the run's. `{PLAN_USED}` is the plan this run executes, as in Step 6.

```bash
B=$(git branch --show-current); H=$(git rev-parse HEAD); START=""
if [ "$B" != "{LETS_MERGE_BRANCH}" ]; then
  S=$(lets worktree base --json 2>/dev/null | sed -n 's/.*"sha": *"\([0-9a-f]*\)".*/\1/p' | head -1)   # Go picks the remote
  [ -n "$S" ] && START=$(git merge-base "$S" HEAD 2>/dev/null)
else
  LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel); BRANCH_SLUG=$(echo "$B" | tr '/' '-')
  TASK_FILE=$(lets worktree task-state path 2>/dev/null) && case "$TASK_FILE" in /*/.task-*) ;; *) false ;; esac || TASK_FILE="$LETS_PROJECT_ROOT/.lets/sessions/.task-${BRANCH_SLUG}"
  START=$(sed -n 's/^start: //p' "$TASK_FILE" 2>/dev/null | head -1)
  git merge-base --is-ancestor "${START:-none}" HEAD 2>/dev/null || START=""
  # start: can be reset mid-run (a task switch): step back before this task's oldest commit since the plan was written
  D=$(basename '{PLAN_USED}' | sed -n 's/^\(....-..-..\)-\([0-9][0-9]\)\([0-9][0-9]\)-.*/\1 \2:\3/p')
  # (a plan name with no date -> all of the task's commits: only ever an earlier baseline)
  I=$(printf '%s' '{TASK_ID}' | sed 's/\./\\./g')   # a dot in an id is a dot, not "any character"
  F=$(git log ${D:+--since="$D"} --format=%H --grep="^Task: $I\$" HEAD | tail -1)
  [ -n "$F" ] && git merge-base --is-ancestor "$F" "${START:-HEAD}" && START=$(git rev-parse -q --verify "$F^")
fi
[ "$START" = "$H" ] && START=""
echo "BASELINE: ${START:-none}"
```

Run the failed check in a worktree of its own; inline, `{RUN}` is the first 6 characters of `$CLAUDE_CODE_SESSION_ID`, as in 5-D:

```bash
W="$(git rev-parse --show-toplevel)/.lets/cache/baseline-{TASK_ID}-{RUN}"
git worktree remove --force "$W" 2>/dev/null   # this run's own leftover
git worktree add --detach "$W" '{start}'
```

Afterwards `git worktree remove --force` on exactly that path: a check leaves untracked files there, and this run created it, detached, with no commits.

`FINAL CHECKS` is `none found` and nothing else is due here -> one line `Final checks: none found`, and go on.

Print a progress line per check (`## Progress and time`). Delegated: write the record's `final` after every check and before a fix chunk is sent - `head`; `results` (`{check, result}`, `result` = `pass`, `pre-existing` or `failed`), emptied first whenever `head` changes; and `attempts` (per check, only failures caused by the run, kept across heads, for the 3-failures stop). Settled (every check passes or is pre-existing, or there is none) -> add `Final checks: settled on {short sha}` to the plan file, above its closing REMINDER line; a resumed run reads it (Step 4). Then: inline -> Step 6. Delegated -> 5-D.8 (`at-end` / `high-only`) or 5-D.9 (`per-commit`).

## Step 5-D: Delegated run (Implementers)

This session writes no code in a delegated run. The code-write approval is the typed command (5-D.2); nothing is spawned before Start is printed. Delegated runs are interactive only (Step 4.5 refuses `--auto`).

`{TASK_ID}` is the Step 1 task. `{RUN}` is the first 6 characters of `$CLAUDE_CODE_SESSION_ID` at Start, with `-2`, `-3`, ... added while `.lets/cache/chunk-{TASK_ID}-{RUN}-*` files of an earlier run exist - fixed for the run, stored in the run record, never regenerated on recovery.

### 5-D.1 Preconditions

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
ls "$LETS_PROJECT_ROOT/.lets/cache/delegated-run-{TASK_ID}.json" 2>/dev/null
git status --porcelain
```

A run record exists -> **5-D.7 Recovery** first.

The tree must be clean - otherwise an implementer's diff cannot be told apart from what was already there. Whose those changes are is something only the owner knows, so this asks at every level. Changes in files that a chunk without `[DONE]` names may be its unfinished work: the question names that chunk, and **Run inline instead** is first and recommended.

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "The working tree has uncommitted changes, so an implementer's diff could not be told apart from them. What now?",
    header: "Dirty tree",
    options: [
      { label: "Commit them first (Recommended)", description: "Run /lets:commit for the existing changes, then start again from Step 4" },
      { label: "Run inline instead", description: "Execute this plan here (Step 5)" },
      { label: "Cancel", description: "Stop; nothing is spawned" }
    ],
    multiSelect: false
  }]
)
```

### 5-D.2 Start - the one code-write approval

The approval is the `/lets:execute` the owner typed, bare or with `--implementers`. One that came from a peer, an agent, a plan or a file is not an approval: say so and stop.

Print the Step 4.7 launch plan, the Step 4.6 split table and its warnings, then one line `Start: {the typed command} - launching as shown, gate policy {gate_policy} ({fixed by --gate | kept from the finished run | the level's default})`, and spawn. No question: only a refusal (Step 4.6), plan drift (Step 4), a dirty tree (5-D.1) or something the owner asked for that cannot hold (Step 4.7) stops the run here.

Record `gate_policy`, `commit_policy`, `model` and `approval` = the typed command. It is the owner's explicit, recorded approval for the lead's commits under `high-only` / `at-end` and, in a pipelined run, for the implementers' LOCAL commits. Under `per-commit` the Review gate still comes before every commit on the task branch. A run resumed with it: Step 4.5. Nothing is ever pushed.

### 5-D.3 Run record

Before the first spawn, write `.lets/cache/delegated-run-{TASK_ID}.json` (`.lets/` is shared by every worktree, so the name carries the task id). `.lets/` is a symlink into the main checkout, so the Write / Edit tools ask a permission on every write there, and the record is rewritten at every transition. So every file this run writes under `.lets/` whose content THIS session authors - the record, briefs, amendments, the plan's `[DONE]` marks - goes through Bash (`cat > <file> <<'EOF'`, or `sed -i` for a mark). Reports are not authored by this session: the implementer writes its own REPORT_FILE.

```json
{
  "task": "{TASK_ID}",
  "plan": "{plan path from Step 2}",
  "run": "{RUN}",
  "gate_policy": "at-end",
  "approval": "/lets:execute --implementers",
  "commit_policy": "pipelined",
  "run_base": null, "known_commits": [], "started_at": null, "final_started_at": null, "final_done_at": null, "finished_at": null,
  "final": { "head": null, "results": [], "attempts": {} },
  "model": null,
  "caller": [ { "task": 0, "state": "pending" } ],
  "groups": [ { "id": "a", "agent": "impl-{RUN}", "generation": 1, "isolation": null, "base": null, "agent_id": null, "dismissed": false, "team": null, "agent_branch": null, "agent_worktree_path": null, "integrated_source": null, "to_land": [] } ],
  "analysts": { "explorer": { "agent": "explorer-{RUN}", "agent_id": null, "dismissed": false }, "skeptic": { "agent": "skeptic-{RUN}", "agent_id": null, "dismissed": false }, "architect": { "agent": "architect-{RUN}", "agent_id": null, "dismissed": false }, "pragmatist": { "agent": "pragmatist-{RUN}", "agent_id": null, "dismissed": false } },
  "chunks": [
    { "id": "c1", "tasks": [1, 2], "group": "a", "risk": "high", "allowlist": ["path/a", "path/b"], "allowlist_amendments": [], "agent": "impl-{RUN}", "generation": 1, "base": null, "agent_branch": null, "agent_worktree_path": null, "commit_sha": null, "dispatched_at": null, "accepted_at": null, "corrections": [], "review_sha": null, "accepted_sha": null, "picked_sha": null, "patch_path": null, "phase": "pending", "round": 0, "nudged": false, "next_pending": false, "waits_for": [], "correct_pending": false, "fixes": null, "report": null, "status": null, "reason": null, "received": null, "patch_sha": null, "check": null, "skeptic": null, "domain": {}, "accepted_by": null, "committed_by": null, "commit": null }
  ]
}
```

Run fields: `gate_policy` is `per-commit`, `high-only` or `at-end` - the resolved value the typed command approved (`--gate`'s, else the level's default; the example shows `at-end`, the `standard` default); `approval` is the typed command verbatim (an old record may hold `start`) - the recorded approval of the lead's commits; `commit_policy` is `pipelined` or `lead` (Step 4.7). Per group: the agent that owns it now and its `generation`; `team` - the standing team's callsign when the group's agent is the team's `implementer` member (5-D.4 **The team's implementer**), else `null`; `agent_id` is the address the spawn returned, set from EVERY spawn's return (in-tree and isolated alike) - every later member-run call of that member passes `id={agent_id}`; `dismissed: true` and `agent_id: null` are written in ONE record write BEFORE the dismiss (the id is read for that one call first), and a member recorded `dismissed` is never messaged; for an isolated group (`isolation: worktree`) its `base` (the task branch's HEAD when its agent is spawned), and the `agent_branch` and `agent_worktree_path` the spawn returned; and `integrated_source` - the last agent-branch commit landed in the task branch; it moves only after the lead's commit, never on a report or a pick; and `to_land` - the reported shas not landed yet, in report order. Per chunk: `risk` from Step 4.6 (missing = high); `agent_branch`, `agent_worktree_path`, `commit_sha` (the latest `**Commit:**` sha the agent reported), `picked_sha` and `patch_path` belong to an isolated group's integration and stay `null` in the task worktree; under `pipelined` the record is keyed by sha: `commit_sha`, `corrections[]` (each correction's commit sha, in order - an ordinary commit, never a `fixup!`), `review_sha` (the last sha the review showed) and `accepted_sha` (the commit and its corrections, as accepted); `check` and `skeptic` hold the 5-D.5 verdicts (`queued` while a busy run analyst holds that check back); `domain` holds `{<role>: confirmed | <findings> | GAP | queued}` for each roster domain role that checks the chunk (5-D.5 **Domain**; `queued` as for the skeptic); `accepted_by` is `owner` or `team`; `committed_by` is `lead`, or `implementer` only under pipelining; `waits_for` lists the chunks whose clean team check or Accept it waits for (Step 4.6); `correct_pending` is `true` while a written amendment waits for its agent to be free; `fixes` names the landed chunk a fix chunk corrects; `allowlist_amendments[]` holds `{path, by, reason}` for every path added to the allowlist mid-run (5-D.5 Correct). `run_base` is HEAD at Start and never changes; `known_commits` holds the commits on this branch the run did not make but the owner knows (their own, reverts). Times are Unix seconds (`date +%s`): `started_at` at Start, a chunk's `dispatched_at` at its first `running` (a Correct round never resets it), `accepted_at` at Accept, `final_*` around Step 5-F. Liveness is never stored here - a send to the recorded id judges it (5-D.7). `analysts` holds the run's own `explorer-{RUN}`, `skeptic-{RUN}`, `architect-{RUN}` and `pragmatist-{RUN}`: `agent_id` is set from the spawn's return, and every later member-run call of a run analyst passes `id={agent_id}`; `dismissed: true` and `agent_id: null` are written in ONE record write BEFORE its dismiss. A standing-team member that took a check is recorded in the team file (`Member:`), never here.

`phase` moves `pending` -> `running` -> `review` -> (`correcting` -> `running` -> `review`)* -> `committing` -> `accepted`. A Stop at a review gate records `paused` (it reopens at its review card); a Stop while an agent works goes through `stopping` to `blocked`; `blocked` always carries a `reason` - `stopped`, `re-plan`, `unreachable`, `missing-report` or `unrecognized-commits`. `nudged` records that this round's one report nudge was sent; it resets to `false` whenever `round` or `generation` changes. `next_pending` is `true` only while a chunk's NEXT waits after a `member_busy` (5-D.4) - the record, not the context, says the chunk was already due - and it is cleared when that NEXT is sent. Caller tasks move `pending` -> `running` -> `done`. `report` is the path of the latest round's saved report, `status` and `reason` are read from it, `received` counts reports in arrival order across the run, and `generation` is 1 for the first agent of a chunk and grows with each replacement. Rewrite the record at every transition BEFORE acting on it, so an interrupted session always finds the state it was in.

### 5-D.4 Dispatch - in plan order

Read `${CLAUDE_PLUGIN_ROOT}/protocol/agents.md` before this step unless its text is in your current context.

Walk the Step 4.6 split:

- **Caller task** -> wait until every group has no chunk open, record its `state: running`, run it here, now, exactly as the plan writes it - except a command Step 4 deferred to Step 5-F, which is not run here - then record `state: done` and append `[DONE]` to its heading in the plan file; a caller task whose every command is deferred counts as run.
- **Barrier chunk** (Step 4.6 step 2: a task listed `after all`, more than one group) -> wait until every chunk before it is accepted and landed, under every commit policy and on a resumed run; then send it as a chunk, and send nothing after it before it is accepted.
- **Chunk** -> record `base` = `git rev-parse HEAD` and `phase: running`, write its brief, hand it to its group's agent (below), and end the turn - the report arrives as the agent's message (5-D.5 says what counts as one).

The SCOPE block (goal, non-goals, owner limits, working mode) is built ONCE per run, at the first 5-D.4 dispatch: `Skill(skill: "lets:scope-block", args: "task={TASK_ID} plan=<the run's plan path>")`, reused for every chunk. The brief, `.lets/cache/chunk-{TASK_ID}-{RUN}-{chunk}.md`:

```
MODE: {solo | isolated | pipelined}
TASK: {TASK_ID}   PLAN: {plan path}   RUN: {RUN}   CHUNK: {chunk} (group {group})
{scope_block: build}
APPROACH: {the plan's Approach line}
KEY DECISIONS (all bind you):
{the plan's Key Decisions section, verbatim}
YOU MAY WRITE ONLY:
{the chunk's allowlist, one path per line}
CORRECTIONS: your reviewer may send corrections for this chunk. Each arrives as an AMENDMENT to this brief and changes what it names, within YOU MAY WRITE ONLY - or within a path the AMENDMENT itself adds to it; one that needs any other file is a deviation. The one path you may add yourself is a test file a Verify needs: name it in your report's **Deviation (resolved)** block.
BASE: {base sha}
{isolated only, and only in the group's FIRST brief:}
CALLER_TOPLEVEL: {git rev-parse --show-toplevel of this session}
MAIN_ROOT: {main_root from lets worktree info --json}
{isolated only, in every brief:}
NEARBY: {the files the main group changes next to these and what it changes there, or none} - never edit them
TEAM KNOWLEDGE: {the entries of the team file's `## 9` that bear on these files, verbatim, or none}
{isolated or pipelined, in every brief:}
COMMIT MESSAGE: {the chunk's plan commit message, with its Task: footer}
TASKS:
{the chunk's ### Task sections verbatim, each **Commit:** block removed - its message is COMMIT MESSAGE where the agent commits; in `solo` this session commits after review}
CHUNK CHECKS: run them from the repository root before your report, once - the chunk's Verify tests as ONE batched run where the runner allows (one test invocation, one container start), not red/green per task unless the plan's Verify asks for a red run; a failing one is never `complete`:
{the Step 4 CHUNK CHECKS, one per line}
DEFERRED VERIFY: {the Verify commands of these tasks that Step 4 deferred to Step 5-F, one per line, or none} - the lead runs these after the last chunk. Do not run them; they do not count against `complete`.
Never run a FINAL CHECKS command - the lead runs those once on the final head; whatever Step 4 put in CHUNK CHECKS (a project rule may put a gate there) runs.
PROJECT RULES: read the repository's CLAUDE.md before editing.
In an execute run, send nothing to other agents; your report file is your only output channel.
REPORT_FILE: {absolute path of .lets/cache/run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round}.md}
REPORT: fill in exactly this skeleton and write it to REPORT_FILE (last line REPORT-END); your final message is REPORT_WRITTEN <path> and the report's **Status:** line. Status is one of `complete`, `deviation-stopped`, `blocked`; keep only the block that matches it:
### Chunk: {chunk}
**Status:** `complete`
**Files changed**
- `path` - what changed
**Verify**
Command: `...`
Output:
(raw output)
Result: `pass` (`deferred` for a DEFERRED VERIFY command)
**Tree**
Before: `...`
After: `...`
**Deviation (resolved)** (complete only, when you fixed a deviation yourself) - Differed / Done / Path added
**Deviation** (deviation-stopped only) - Plan expected / Reality / Options
**Blocked** (blocked only) - What / Why
```

In an isolated brief `BASE` is the literal group base - the task branch's HEAD sha when the agent is spawned - that the agent's guard switches to; `CALLER_TOPLEVEL` is the tree it must never write. A group's later briefs (`op=next`) carry `MODE: isolated` and no base instruction: the agent never switches or resets again. An isolated agent's report adds a `**Commit:** <sha>` line - its chunk's commit, or its fixup's on an amendment. In a pipelined run the main group's briefs carry `MODE: pipelined`, and its reports carry the same line.

**One persistent implementer per group.** The main group's agent is `impl-{RUN}`, in this tree; in a team worktree it is the team's implementer (below). A temporary group's is `impl-{RUN}-{group}`, isolated, on the run's model (Step 4.7). Each is spawned once, for its group's first chunk; every later chunk of the group goes to the same agent as its next brief, so it keeps its context from chunk to chunk. Each brief is complete on its own - the agent's memory helps, the brief is the contract.

- The group's first chunk: `Skill(skill: "lets:member-run", args: "op=spawn scope=run-{RUN} role=lets:implementer name={agent} brief-file=.lets/cache/chunk-{TASK_ID}-{RUN}-{chunk}.md report-file={abs .lets/cache/run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round}.md}")`, adding ` model=<the record's model>`, as every implementer spawn of the run does. After every spawn, write the returned `agent_id` into the group.
- A temporary group's first chunk: `Skill(skill: "lets:member-run", args: "op=spawn scope=run-{RUN} role=lets:implementer isolation=worktree name=impl-{RUN}-{group} brief-file=.lets/cache/chunk-{TASK_ID}-{RUN}-{chunk}.md report-file={abs .lets/cache/run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round}.md}")`. Record what it returns in the group (`agent_id`, `agent_branch`, `agent_worktree_path`) - the harness reaches an isolated agent only by its `agent_id`, and member-run addresses it by that.
- Every later chunk of the group: `Skill(skill: "lets:member-run", args: "op=next scope=run-{RUN} name={agent} id={agent_id} brief-file=.lets/cache/chunk-{TASK_ID}-{RUN}-{chunk}.md report-file={abs .lets/cache/run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round}.md}")` - ` id={agent_id}` on this and every later implementer call only when the group's recorded `agent_id` is non-null (a pre-upgrade record holds none; the call then goes by name). It returns `agent_gone` -> a team group first appends its `= gone` line (**The team's implementer**), then record `phase: blocked`, `reason: unreachable`, then the 5-D.7 Replacement gate - a replacement always runs under a visibly new name, never as the same agent. It returns `member_busy` (the implementer is still in a round) -> record the chunk back to `phase: pending` (its `base` cleared) with `next_pending: true`, end the turn, and send it on the agent's next notification (5-D.5 **A pending NEXT first**).

**The team's implementer** (the main group). Before the group's first spawn, `Skill(skill: "lets:member-run", args: "op=route command=execute roles=implementer fallback=run")`:
- a `member` line -> the group's agent is that member: record `agent: <c>-<name>`, `agent_id`, `team: <c>`, and send each chunk with `op=next scope=<c> name=<name> id=<agentId>`;
- a `spawn` line -> `Skill(skill: "lets:member-run", args: "op=spawn scope=<c> name=<name> role=lets:implementer brief-file=<the first chunk's brief> report-file=<path>")`, ` model=<the record's model>` added, the first chunk's brief opened by the `CONTEXT:` line of `protocol/agents.md` `## Team mode` item 4 (a `respawn` line announced `respawned implementer - the previous one is gone`); record it in the group (`agent: <c>-<name>`, `agent_id`, `team: <c>`) AND append its `Member: <name> = <agentId> lets:implementer (lead <session6>)` line to the team file `## 7`;
- a `run` line with reason `not-in-roster`, or `TEAM off` -> a run-scoped `impl-{RUN}`;
- `ROUTE implementer run busy` under `TEAM on` -> stop before Start's first spawn: `implementer busy - wait for its report, or the owner's word to run run-scoped`; `ROUTE implementer run dismissed` (the owner stopped it) -> stop the same way: `implementer dismissed - /lets:team spawn implementer, or the owner's word to run run-scoped`. A `run` line is never read as permission to bypass the writer rule (`protocol/roles.md` `## Team flow`).

Every implementer call of a group whose `team` is set (`op=next`, `op=correct`, a nudge) passes `scope=<team> name=<bare name>` where this file writes `scope=run-{RUN} name={agent}`, with the recorded `id={agent_id}` as always. Every such send that returns `agent_gone` first appends `Member: <bare name> = gone (lead <session6>)` to the team file `## 7` - so route no longer answers the dead id - and then runs the handler below as written. Execute never dismisses a team group's member: at completion it stays idle (`## Team flow`).

Every call passes `report-file=` = the absolute path of the brief's own `REPORT_FILE:` line; a new chunk for the persistent implementer is round 0 of that chunk (one report path per chunk and round). One chunk per group is live at a time; the groups run at the same time.

**One writer per tree.** The task worktree has one writer at a time: its in-tree group's agent while that chunk is `running` or `correcting`, or this session - which writes it only through `lets integrate` and the lead's commit, and only while the tree is clean. An isolated agent writes only its own worktree. A request to edit meanwhile -> say which `{agent}` is still working, and offer to wait for its report or to stop it (5-D.6).

**No item left** - every chunk `accepted` and landed, every caller task `done`, under every gate policy -> Step 5-F.

### 5-D.5 Review - one report at a time

**A pending NEXT first.** A notification from `{agent}` while a chunk of its group holds `next_pending: true` -> send that chunk's NEXT now (5-D.4; in a pipelined run in the order **When an implementer is free** gives) and clear `next_pending`, before any report or nudge logic - a `pending` chunk without the flag waits its turn in plan order; the notification itself belongs to the agent's earlier round and is handled below by that round's own state.

**What is a report.** On EVERY notification from `{agent}` after its latest spawn, next brief or correction - a message, an idle notification, a completion, EMPTY ones included - inspect the round's REPORT_FILE first, without concluding: `Skill(skill: "lets:agent-report", args: "op=peek dir={abs .lets/cache} names=run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round}")` - READ EVERY REPORT IN FULL. `OK` -> that file IS the report, whatever the message says or whether it is empty: `status` and `reason` come from its **Status** line and its **Blocked** / **Deviation** block (a message Status that disagrees is ignored and named in the review block). A file whose Status line is missing or holds any other value -> `blocked`, reason `malformed-report` - never infer a status from prose. Not `OK` -> the report is DUE when the message carries `REPORT_WRITTEN` or a `**Status:**` line (a claim): the one nudge below, with the write-report text; a round already nudged -> `Skill(skill: "lets:agent-report", args: "op=collect dir={abs .lets/cache} names=run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round} retry=no")` records the `GAP`, and the report is status `blocked`, reason `missing-report`, with the message text quoted UNVERIFIED. Not `OK` and neither marker: an interim message while `{agent}` is still working -> not a report yet, no gap, keep the phase and end the turn. An IDLE or COMPLETION notification (the agent has stopped) -> the report is due now, in this session: the one nudge below, with the resume text. **The one nudge** - one per round, on the record's `nudged` flag; the owner-ordered 5-D.6 stop - `phase: stopping`, or `blocked` with `reason: stopped` - is never nudged: when the chunk's record has no `nudged: true` for this round, record it, write `.lets/cache/nudge-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round}.md` with the text that fits - a claim without an `OK` file -> the write-report text ("Report on chunk {chunk} now: write your report to REPORT_FILE {path} and send REPORT_WRITTEN. This changes nothing in the chunk; do not re-run Verify unless you have not run it yet."); the implementer not running and no report claimed -> the resume text ("You stopped before your report. Continue chunk {chunk} from where you stopped - do not redo finished work - then write REPORT_FILE {path} in ONE Write call, last line REPORT-END, and send REPORT_WRITTEN.") - and send it through `Skill(skill: "lets:member-run", args: "op=correct scope=run-{RUN} name={agent} id={agent_id} correct-file=<that file> report-file={path}")` - an amendment, never a NEXT: the implementer re-checks for a clean tree on every NEXT and exempts only an amendment, so a nudged solo implementer would report `blocked` on its own uncommitted chunk. `report-file` is the SAME round's path and `round` does not advance - a nudge is no correction. An `agent_gone` (the agent is gone; a team group first appends its `= gone` line) settles the round at once: `op=collect ... retry=no`, `blocked`, `missing-report`; otherwise end the turn. A messaged agent takes a turn, so its NEXT notification - a reply or another idle - settles the round under this same rule; and the round never outlives the nudge: whenever this session is next invoked for any OTHER reason (a user turn, another agent's notification, a `/lets:execute` resume) while a nudged round still has no `OK` file, `op=peek` it and check `ListAgents`: `{agent}`'s id listed `running` -> it is still answering, leave the round pending; not running (it has had its turn since the nudge - idle, or no longer listed) -> settle now: `op=collect ... retry=no`, `blocked`, `missing-report`, and the review gate. When the round was already nudged, the same settlement applies. Never wait for a later `/lets:execute` to notice a stopped agent. Anything later in the same round is a repeat: record nothing.

When `{agent}` reports, record `phase: review`, `report` (the REPORT_FILE path), `status` and `reason` (read from its **Status** and its **Blocked** / **Deviation** block) and `received` (one more than the highest in the record). Reports are handled one at a time: a report that arrives while a gate is open is recorded, and handled after that gate; in a parallel run each group's agent is peeked on its own notifications.

**A resolved deviation amends the allowlist first.** In a `pipelined` run or an isolated group the path arrives uncommitted (`Path added: <path> (uncommitted - awaiting the owner)`): the implementer commits nothing outside its allowlist, so before any amendment, Ask: gate commit-new-file - ask the owner in words whether the path joins the chunk (it asks at every level); yes -> record the addendum below with `by: owner` and send an AMENDMENT naming the path as owner-approved (the implementer then commits it as its mode's row says - in `pipelined` a new commit with the AMENDMENT's COMMIT MESSAGE, in `isolated` a fixup in its own branch), no -> the chunk's review gate (Correct / Re-plan / Stop); no NEXT goes to that agent while the path waits. Otherwise (solo), a `complete` report whose `**Deviation (resolved)**` block names a path outside the chunk's allowlist, and that path is a test file the chunk's Verify runs (the one path the core deviation stop lets an executor add) -> before any check below, append `- {chunk}: {path} - by: deviation - {what differed}` under the plan file's `## Allowlist addendum` (created when there is none, above the plan's closing REMINDER line), record `{path, by: deviation, reason}` in the chunk's `allowlist_amendments[]` and add the path to its `allowlist` - no architect and no owner question; a later AMENDMENT of the chunk names it as an added path. Every check of the chunk then reads that ONE amended allowlist: the tree check and Accept staging, the pipelined source-commit check, the isolated source-commit and staged-path checks, a Correct and 5-D.7 Recovery. Any other path - not a test file, or one no Verify of the chunk runs - is not added: it stays outside the allowlist and is refused.

**Isolated chunk - integrate first (commit policy `lead`).** An isolated group's `complete` report is landed in this tree before any check or gate, and only while the tree is clean (an in-tree chunk that is running waits for its commit first):

1. The agent need not be live: a gone agent's branch can still be integrated (its context is lost; a correction then needs the 5-D.7 replacement).
2. Record the chunk's `base` again = `git rev-parse HEAD` now, so the tree check and recovery compare with the tree it lands on. Then `lets integrate --from {commit} --since {since} --run {RUN} --chunk {chunk} --json`, where `{commit}` is the reported `**Commit:**` sha (recorded first as the chunk's `commit_sha`) and `{since}` is the group's integrated_source, or its base. Record `picked_sha` (the last of `picked`) and `patch_path` on the chunk, and `agent_branch` / `agent_worktree_path` from the group.
3. Exit 50 (conflict) -> the caller tree is untouched: the `blocked` gate with the conflicting files - **Correct** (an AMENDMENT to that agent) or **Stop**. Any other failure -> show the error kind as-is, the `blocked` gate.
4. Success -> add one line to the review block with what the report says of its CHUNK CHECKS - `tests in {agent}'s worktree: {passed | deferred to Step 5-F | not run}` - they are not run again here, Step 5-F covers the combination; then the tree check below and the Accept dispatch, as for any chunk. `integrated_source` moves to that `--from` sha only after the lead's commit (Accept).

A **Correct**, **Re-plan** or **Stop** that rejects an integrated, uncommitted chunk first takes its patch back out: `lets integrate --revert --patch {patch_path} --json`; exits 58 / 59 are shown as-is and nothing else runs until the tree is sorted out. The agent's fixup then comes back as a new report and is integrated from the same `--since`.

**Pipelined run (`commit_policy: pipelined`) - review by sha.** The typed command approved local commits, so the review reads commits, never a working diff of a committed chunk:

- **When an implementer is free.** Free = no report of it is due, its last chunk (if any) is `complete` or recovered (5-D.7), it left nothing uncommitted, and - for the main implementer - the record holds HEAD (`run_base`, a commit of the run, or one of `known_commits`). While it is not free, only an amendment for the chunk it is on may go to it, and - the report nudge aside - only when no report of it is due. A HEAD the record does not hold -> Ask: input - name the commits and ask in words whether they are the owner's: yes -> add them to `known_commits` and go on; no -> stop. A `complete` report with a `**Commit:**` sha -> record `commit_sha`, and for a temporary group add the sha to its `to_land`. Then, and on any later notification that clears what it waited for, before any question to the owner:
  1. The main implementer is free -> land every temporary commit in `to_land`, in report order (**Isolated group** below). Never at another moment.
  2. A correction is due for this agent -> send the oldest one, and nothing more until its report.
  3. Otherwise send the group's next chunk (`op=next`): the first pending one, a `next_pending` one included, whose `waits_for` chunks are all `accepted` or have a clean team check; a barrier chunk (Step 4.6 step 2) only when every chunk before it is accepted and landed, and no chunk after it before that. A chunk may pass a held one only when it shares no file with it and uses nothing from it.

  Then send this chunk's team check. A report whose `**Deviation (resolved)**` names an uncommitted path does not move on: the owner's answer above comes first.
- **In-tree group** (`MODE: pipelined`, `committed_by: implementer`). The implementer is the only writer of the tree while it is in a round; this session writes there only to land a temporary commit while it is free. The tree check below is replaced by a check of the commits: the review block is `git show {commit_sha}`, then `git show {each correction}` - read-only, by sha. Every file they touch must be in the chunk's allowlist (the amended one - a resolved deviation's test file included), each commit's parent must be the chunk's `base` or a commit the record already holds, and each message must carry `Task: {TASK_ID}`; anything else -> the `blocked` gate. Record `review_sha` = the last sha shown; it takes the place of `patch_sha`. A chunk that is not `complete` has no commit: its review block is the uncommitted diff, by the tree check below.
- **Isolated group.** The agent commits per chunk and moves on. Its team check reads the agent's own commit (`git show {commit_sha}`) at once; landing waits for the main implementer to be free, and neither waits for the other. For each report, in this order:
  1. **Check the source commits** - `git show --name-only --format='%P%n%B' {sha}` for the reported sha and each of its fixups: every changed path is in the chunk's amended allowlist, each commit's parent is the last commit already checked for this group (or its `base`), each message carries `Task: {TASK_ID}`.
  2. **Integrate** from the reported sha, as step 2 of "Isolated chunk" above says - no gate yet.
  3. **Check the staged paths** - `git diff --cached --name-only` equals the integrate result's `files`, every one inside the amended allowlist, nothing else changed.
  4. **Only then the lead's commit** (`committed_by: lead`, `integrated_source` = that `--from` sha after the commit), recorded as the chunk's `commit`. CHUNK CHECKS are not run again here: the agent ran them, and Step 5-F covers the combination. The sha leaves `to_land`.

  Any mismatch in 1 or 3 -> the `blocked` gate and no lead commit; a patch already applied comes back out with `lets integrate --revert --patch {patch_path} --json`. A landing that failed and left this tree clean does not hold the main implementer: it gets its next message, then the gate is shown. An agent's correction goes through the same four steps and is committed by the lead as an ordinary commit under the project's commit convention - a subject naming what it corrects, the `Task: {TASK_ID}` footer - recorded in `corrections[]`; never a `fixup!` subject.
- **Correct** -> the AMENDMENT (framed as 5-D.5's Correct writes it, its `REPORT_FILE:` line and `report-file=` included) names the sha and carries the fix's COMMIT MESSAGE (a subject in the project's commit convention naming what it corrects, then `Task: {TASK_ID}`): "fix `{commit_sha}` - stage only the fix's paths and commit them as your mode's row says". A chunk with no commit yet (`deviation-stopped`, `blocked`): the AMENDMENT says to finish the chunk and commit it with the brief's COMMIT MESSAGE. It goes to the chunk's own agent: at once when this chunk is the one it is on and no report of it is due; otherwise -> record `correct_pending: true`, and send it when the agent is free, clearing the flag in the write that records `phase: correcting`. Once a temporary group's last chunk has landed, the correction is a fix task of the plan instead (Step 6 **A correction in words**), its `Fixes:` naming the chunk and its landed `commit`, recorded with `fixes: {chunk}`; the main implementer gets it before any other pending chunk, and no caller task holds it back: its team check reads the landed commit together with the fix, and accepting it accepts both.
- **Accept makes no commit**: record `accepted_sha` (the commit and its corrections), `accepted_by`, `accepted_at` and `[DONE]` as usual, then print the progress line. The team check and the Accept dispatch run as for any chunk, on the commits.
- **A reject no correction can fix** stops the pipeline: no further `op=next`. Once the running chunk has reported (or 5-D.6 stopped it), Ask: input - offer `git revert --no-edit <sha>`, newest first, for the rejected commit, its corrections and every later commit built on it (name them) - new commits, only on the owner's yes, never a reset; then add the reverts to `known_commits`, record those chunks `phase: blocked`, `reason: re-plan`, and take `[DONE]` off their tasks.

Check the real tree - the report is the agent's claim, the diff is the fact:

```bash
git rev-parse HEAD                                    # must equal the chunk's recorded base
git status --porcelain --untracked-files=all          # every listed path must be in the chunk's (amended) allowlist; new directories are expanded to their files
git diff --cached --name-only                         # in-tree chunk: must print nothing (an implementer never stages); integrated chunk: exactly the integrate result's files
git diff HEAD                                         # the patch of every tracked file, index and worktree alike
git ls-files --others --exclude-standard -z           # untracked files, NUL-separated so any file name is safe
```

For each untracked path, show it as a patch: `git diff --no-index -- /dev/null "<path>"` (read-only; nothing is staged). Its exit status 1 means a patch was printed; only a status above 1 is an error. HEAD moved, anything staged (beyond an integrated chunk's own files), or a path outside the allowlist changed -> the diff is NOT attributed to the agent: name the paths and use the `blocked` gate. An amendment cannot clean a path outside the allowlist (amendments stay inside it), so say plainly that those paths are the user's to remove or restore; once they are gone, `/lets:execute` re-checks the tree and, for a `complete` report, offers Accept.

**Team check - every `complete` report whose tree check is clean, before any gate.** Save the full patch (as Render review builds it; a pipelined chunk: `git show` of its commit and corrections) to `.lets/cache/patch-{TASK_ID}-{RUN}-{chunk}-r{round}.diff`, then:

**Who checks.** `Skill(skill: "lets:member-run", args: "op=route command=execute roles=explorer,skeptic fallback=run")` per chunk check on a `Risk: high` or unmarked chunk - plus the roster domain roles whose area the chunk touches (**Domain** below) - and `roles=explorer` alone on a `Risk: low` chunk - a route never names a role the chunk does not run, so a `spawn` line never spawns one; in a team worktree (`lets worktree info --json` -> the top-level `team` field set; it is not inside the `worktree` object) route finds the standing team's members, outside one it answers `TEAM off` and every role takes the `run` line. The first `member` line of each role -> `member-run` `op=next scope=<callsign> name=<name> id=<agentId>`; a chunk check is ONE item, so further `member` lines of that role get nothing and are not messaged (`protocol/agents.md` `## Team mode` item 2 deals a single item to the first line), and the role-keyed report path below stays unique. A `spawn` line -> `Skill(skill: "lets:member-run", args: "op=spawn scope=<c> name=<name> role=lets:<role> brief-file=<this check's brief> report-file=<path>")`, append its `Member:` line to the team file `## 7`, read its verdict with `op=receive` like a `member` line, and treat it as that role's `member` line from the next chunk. The spawn brief opens with the `CONTEXT:` line of `protocol/agents.md` `## Team mode` item 4; a `respawn` line is announced `respawned <role> - the previous one is gone`. A `run` line -> the run's own `explorer-{RUN}` / `skeptic-{RUN}`: `member-run` `op=spawn scope=run-{RUN}` the first time, recording its id in `analysts`; after that `Skill(skill: "lets:member-run", args: "op=next scope=run-{RUN} name=explorer-{RUN} id={agent_id} brief-file=<brief> report-file=<path>")` and `Skill(skill: "lets:member-run", args: "op=next scope=run-{RUN} name=skeptic-{RUN} id={agent_id} brief-file=<brief> report-file=<path>")`. `agent_gone` on a run analyst's `op=next` (its id no longer resolves - a new lead session) -> record its `agent_id: null`, spawn a fresh one under a new name (`explorer-{RUN}-r2`, `skeptic-{RUN}-r2`, then `-r3`, ...) with `op=spawn scope=run-{RUN}`, and record its name and id in `analysts` - the check brief is complete on its own. Every hand-over is a brief file naming the chunk's brief, the saved report and the saved patch, with its own `REPORT_FILE:` line; the member-run call passes the same absolute path as `report-file=` - `.lets/cache/run-{TASK_ID}-{RUN}-{chunk}-{member}-n{round}.md` (`{member}` = `explorer`, `skeptic` or a domain `<role>`). From the second check of a run on, the brief also lists the run's earlier check reports whose findings were corrected; a new finding that shares its cause with one of those is marked `recurring cause` with that report's path, the shared cause and the structural fix. Each verdict is read with `Skill(skill: "lets:member-run", args: "op=receive scope=<the line's scope> name=<name> id=<agentId> brief-file=<that brief> report-file=<that path>")` on every notification from the member - READ EVERY REPORT IN FULL - passing `dismissed` when the member is recorded dismissed now (a team member line: a `Dismissed: <name>` line by this lead session in the team file's `## 7. Current task`; a run analyst: `analysts.<role>.dismissed`): `RECEIVED` -> that file IS the verdict; `WAITING` / `NUDGED` -> end the turn; peek, one nudge and collect `retry=no` run inside `op=receive`. A member-run member is never retried by agent-report - that re-dispatch would bypass member-run, go unrecorded in the run record and start a second agent beside a live one. `member_busy` on a `member` line (something outside this run woke the team member - execute does not own that round) -> send the check to the run's own analyst instead (`fallback=run`). `member_busy` on a run analyst (pipelined runs and parallel groups can overlap two chunk checks) -> record `queued` as that check's value and send it when that analyst's current round returns `RECEIVED` or `GAP` (`op=receive`), chunk order kept; a queued check is not a gate, and 5-D.7 Recovery sends a `queued` check on resume. A `GAP` is a failed check, never a pass: under `at-end` it halts as a deviation, under `per-commit` / `high-only` it is shown at the Review gate. No model is passed for either role: a team member runs on its roster row's model, otherwise the explorer on its own `sonnet` pin and the skeptic on the session model.

- **CHECK** - every policy, every Risk. The explorer (`role=lets:explorer`) checks the patch against the brief: every step done, nothing beyond it, the report's CHUNK CHECKS output present and passing, each DEFERRED VERIFY command listed as deferred and never as passed. Record `check`: `clean`, or its findings.
- **Skeptic** - Risk high or missing, every policy. The skeptic (`role=lets:skeptic`) tries to refute the patch against the brief. Record `skeptic`: `confirmed`, or its findings. Risk low -> `skeptic: not-run`.
- **Domain** - Risk high or missing, in a team worktree. The lead adds to the route's `roles=` every roster domain role (`protocol/agents.md` `## Team mode` item 8) whose concern the chunk's files or brief touch - judged as review picks lenses by diff area, no `area` column (a Dockerfile -> devops, an auth path -> security); none relevant -> the route is `explorer,skeptic`. Each added role is handled exactly like the skeptic line: the first `member` line gets the one item, a `spawn` line spawns it (with its `CONTEXT:` line, as above), a `run` line or `member_busy` -> the run's own `<role>-{RUN}` analyst as for the skeptic (recorded under `analysts.<role>`). Its brief asks it to refute the patch from its area; report path `.lets/cache/run-{TASK_ID}-{RUN}-{chunk}-<role>-n{round}.md`, read with `op=receive`. Record `domain.<role>`: `confirmed`, its findings, or `GAP` - `queued` while a busy run analyst holds that check back, as for the skeptic. A `Risk: low` chunk gets no domain check - the branch review covers it. NITs are listed, not gated. The accept table gains no row.

**Accept dispatch - the ONE table.** `gate_policy` x the chunk's `risk` decides who accepts, who commits and where the owner stops:

Default: `per-commit` at `strict`, `at-end` at `standard` / `minimal`; `--gate` overrides.

| gate_policy | risk | CHECK | skeptic | accepted_by | committed_by | the owner stops |
|---|---|---|---|---|---|---|
| `per-commit` | any | yes | yes on high / missing | owner (Review gate) | lead | at every chunk |
| `high-only` | high / missing | yes | yes | owner (Review gate) | lead | at this chunk |
| `high-only` | low | yes | no | team | lead | only on a deviation |
| `at-end` | high / missing | yes | yes | team | lead | only on a deviation |
| `at-end` | low | yes | no | team | lead | only on a deviation |

This is the ACCEPT route of `protocol/roles.md`; the `Risk:` label is this command's depth rule, not the CLAIM bar.

The table is the extension point: a new policy is a new row, never a new code path. The skeptic runs whenever Risk is high or missing, in every policy. The `committed_by` column is the `lead` policy's; in a pipelined run the main group's commits are the implementer's, already made, and `high-only`'s Review gate reads them by sha - a rejection is a new commit, never a reset.

- **owner** -> Render review and the status gate below, the domain findings shown with the skeptic's (Correct folds them into the fix chunk); its Accept records `accepted_by: owner`.
- **team** -> every verdict clean (`check: clean`, `skeptic: confirmed` where it ran, every required `domain` verdict `confirmed`) - a pending domain verdict blocks automatic acceptance like a pending skeptic one -> compute `patch_sha` as Render review does, without a gate, then the Accept steps below with `accepted_by: team`: the command the owner typed is the approval for that commit. A finding marked `recurring cause` is not patched again: Render review and the `deviation-stopped` gate, now, the preview opening with the earlier round, the shared cause and the structural fix - under **Correct** the owner picks that fix or the patch. A finding the lead can fix inside the plan and the chunk's amended allowlist - a domain finding included -> Correct, with the lead writing the AMENDMENT, and the team check - domain roles included - runs again on the next report. A finding the team cannot settle inside the plan - a skeptic or domain finding included - and a domain `GAP` are a deviation: Render review and the `deviation-stopped` gate, now.
- **Hard stops and deviations halt at once in every policy**, `at-end` included: a `deviation-stopped` or `blocked` report, a failed tree check, an unresolvable finding or a hard stop (lets-rules `## AUTO MODE`) goes to the owner's gate now, never to the final summary.

Present it in the gate itself - the block below is the `preview` of the status gate's first option, because a tool result is shown collapsed and prose before a gate is skipped in practice - under the agent's name, the name this run spawned it under, never a name the agent wrote about itself - with the report verbatim and then the full patch (`git diff HEAD`, then each untracked file):

```
### {agent} - {chunk} - {status}
{the report, verbatim}
{the full patch}
```

The stat is validation; the patch is what the user reviews. Record `patch_sha` - the sha256 of the full patch exactly as shown (`git diff HEAD`, then each untracked file's patch, in path order) - so Accept can prove it commits that patch and nothing else. Then ask the gate for that status.

**Render review** = the tree check, a fresh `patch_sha`, then the status gate carrying the heading, the report verbatim and the full patch as its first option's `preview` - always in that order; a committed pipelined chunk is rendered by sha and records `review_sha` instead. Every path that shows a review gate runs it: a new report, a 5-D.7 recovery that ends at one, and an Accept that found the patch changed. No path asks a Review gate without first recording the sha of what it showed.

- **Orchestrator offer** - when it applies (the Orchestrator offer protocol, Act shape; load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer), add as the last option `{ label: "Ask orchestrator", description: "Stay at this gate; /lets:orc ask with the report and the patch" }`

**`complete`, every Verify `pass` or `deferred`, diff check clean:** The run's gate policy decides - this asks at every level.

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "{agent} completed chunk {chunk}. Accept its diff?",
    header: "Review",
    options: [
      { label: "Accept (Recommended)", description: "Take exactly this chunk - committed now, or already committed in a pipelined run", preview: "{the review block}" },
      { label: "Correct", description: "Send {agent} an amendment; it keeps its context" },
      { label: "Stop", description: "Pause here; nothing is discarded and /lets:execute reopens this review" }
    ],
    multiSelect: false
  }]
)
```

**`deviation-stopped`:** The run's gate policy decides - this asks at every level.

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "{agent} stopped at a deviation in chunk {chunk}: {one-line expected vs actual}. How to proceed?",
    header: "Review",
    options: [
      { label: "Correct", description: "Send the adaptation you choose as an amendment, within its allowed files", preview: "{the review block}" },
      { label: "Re-plan", description: "Stop; update the plan via /lets:plan" },
      { label: "Stop", description: "Pause here; nothing is discarded and /lets:execute reopens this review" }
    ],
    multiSelect: false
  }]
)
```

**`blocked`, or a failed diff check:** The run's gate policy decides - this asks at every level.

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "{agent} is blocked on chunk {chunk}: {reason}. What now?",
    header: "Review",
    options: [
      { label: "Correct", description: "Send an amendment that gets it past the block; it keeps its context", preview: "{the review block}" },
      { label: "Stop", description: "Pause here; nothing is discarded and /lets:execute reopens this review" }
    ],
    multiSelect: false
  }]
)
```

- **Accept** -> re-run the tree check above and recompute the patch sha first; a failed check, or a sha that differs from the recorded `patch_sha` -> Render review again (it records the new sha), never commit what was not reviewed. **A new file nobody named.** Under `accepted_by: team`, a new path of the chunk (untracked, or a staged addition) that is neither in the plan's `Create:` lines nor an allowlist addendum `by: architect` / `by: owner` - a `by: deviation` test file included - was named by nobody: before staging, Ask: gate commit-new-file - ask the owner in words, naming each such path, whether it joins the commit (it asks at every level); yes -> persist each such path as `by: owner` - its plan `## Allowlist addendum` line and its `allowlist_amendments[]` entry, as the pipelined / isolated path does - then go on; no -> record `phase: paused` and Render review. Under `accepted_by: owner` the owner's Accept saw the patch, so its new files are named. Then record `phase: committing`, stage exactly the chunk's amended allowlist paths (untracked ones included) and `Skill(skill: "lets:commit", args: "approved=review-accept")` - the owner's Accept pick, or under team acceptance the command the owner typed, is its approval, so the skill does not ask again. A delegated run's `run` grant (core Grants) reaches the commit skill as this `approved=review-accept`, never as `approved=run`: the gate policy still decides when a chunk commits. Then record `phase: accepted`, `commit`, `accepted_by` and `committed_by: lead`, append `[DONE]` to each of the chunk's `### Task` headings in the plan file, record `accepted_at`, print the progress line, and continue 5-D.4 with the next item.
- **Correct** -> Ask: input - ask in words what to change, then compare the correction with the chunk's allowlist. All paths inside it -> write the amendment. A path outside it -> name the path and go on below; unclear -> ask in words.

  **A path outside the allowlist** -> Ask: input - ask in words for the path and why. Route it to an architect by the same rule as the team check - `Skill(skill: "lets:member-run", args: "op=route command=execute roles=architect fallback=run")`: the first `member` line -> the standing team's architect (`op=next scope=<callsign> name=<name> id=<agentId>`; further `member` lines get nothing and are not messaged); a `spawn` line -> `Skill(skill: "lets:member-run", args: "op=spawn scope=<c> name=<name> role=lets:architect brief-file=<this check's brief> report-file=<path>")`, append its `Member:` line to the team file `## 7`, read its verdict with `op=receive` like a `member` line, and treat it as the architect's `member` line from the next chunk - the spawn brief opens with the `CONTEXT:` line of `protocol/agents.md` `## Team mode` item 4, and a `respawn` line is announced `respawned architect - the previous one is gone`; otherwise - a `run` line, `TEAM off` or `member_busy` - the run's own `architect-{RUN}` (`op=spawn scope=run-{RUN} role=lets:architect` the first time, recording its id in `analysts`; `Skill(skill: "lets:member-run", args: "op=next scope=run-{RUN} name=architect-{RUN} id={agent_id} brief-file=<brief> report-file=<path>")` after; no model passed; `agent_gone` on it -> a fresh `architect-{RUN}-r2` (then `-r3`, ...), as Who checks says; `member_busy` on `architect-{RUN}` itself -> wait for its current round's `RECEIVED` / `GAP` (`op=receive`), then send, as Who checks does for a busy run analyst) - with a brief naming the chunk, the path and the reason and a `REPORT_FILE:` line (`report-file=` the absolute `.lets/cache/run-{TASK_ID}-{RUN}-{chunk}-architect-n{round}.md`, read with `op=receive` as the team check reads its members, never retried by agent-report; a `GAP` is shown as "no verdict", never as a yes), then show its answer and confirm:

  Ask: input
  ```
  AskUserQuestion(
    questions=[{
      question: "Add {path} to chunk {chunk}'s allowlist? The architect says: {one-line verdict}.",
      header: "Addendum",
      options: [
        { label: "Add it", description: "Record the addendum, then send the amendment" },
        { label: "Re-plan", description: "Stop; update the plan via /lets:plan" },
        { label: "Cancel", description: "Send nothing; this review gate returns" }
      ],
      multiSelect: false
    }]
  )
  ```

  **Add it** -> add to the plan file (through Bash), above its closing REMINDER line, a `## Allowlist addendum` section when there is none, and under it `- {chunk}: {path} - by: {architect|owner} - {reason}` (`architect` when you took its recommendation, `owner` when you decided against or without it); record `{path, by, reason}` in the chunk's `allowlist_amendments[]` and add the path to its `allowlist`. Only then write the amendment, which names the added path. **Re-plan** -> as below. **Cancel** -> show the review gate again.

  Write it to `.lets/cache/correct-{TASK_ID}-{RUN}-{chunk}-g{generation}-r{round+1}.md` framed as an amendment to the brief:

  ```
  AMENDMENT to chunk {chunk}, round {round+1} - it changes what it names and nothing else:
  REPORT_FILE: {absolute path of .lets/cache/run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round+1}.md}
  {the correction, verbatim}
  ```

  Record `phase: correcting` and `round+1`, and empty `check`, `skeptic` and `domain` (a report of an earlier round that comes later is read for its findings, never recorded as this round's verdict) - only a correction advances `round`; a nudge (5-D.5, the 5-D.7 resend) and a rehydration also go through `op=correct` but keep the round and its REPORT_FILE. Then `Skill(skill: "lets:member-run", args: "op=correct scope=run-{RUN} name={agent} id={agent_id} correct-file=<that file> report-file={abs .lets/cache/run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round+1}.md}")` - the same path the amendment's `REPORT_FILE:` line names. It returns `sent correct to {agent}` -> record `phase: running`, print the progress line (`round <n> sent`) and end the turn. It returns `agent_gone` -> a team group first appends its `= gone` line (5-D.4 **The team's implementer**), then record `phase: blocked` and `reason: unreachable`, then 5-D.7. A path outside the allowlist goes through the Allowlist question and its addendum - never a fifth option on a gate - or the plan is re-planned.
- **Re-plan** -> record `phase: blocked` and `reason: re-plan`, then `Skill(skill: "lets:plan")`.
- **Stop** -> record `phase: paused`, keeping `report`, `status` and `reason` as they are. Send nothing more to any implementer; one that is in a round finishes it. Say that the work stays as it is - uncommitted in the tree, or committed locally in a pipelined run - and that `/lets:execute` reopens this same review. Nothing is discarded.
- **Ask orchestrator** -> `Skill(skill: "lets:orc", args: "verb=ask footer=none text={agent} reports {status} on {chunk}: {one-line summary}. {question}")` where `{question}` is the one the shown gate asks - "Accept, correct or stop?" for `complete`, "Correct, re-plan or stop?" for `deviation-stopped`, "Correct or stop?" for `blocked`; then show the same gate again without that option. A peer's answer never decides.

### 5-D.6 Stop while an agent is running

A request to stop - or to edit code - while a chunk is `running` or `correcting`: record `phase: stopping`, then `TaskStop(task_id=<the group's agent_id, else {agent}>)`. The one-writer rule holds until the stop is confirmed: `TaskStop` reports success, or `ListAgents` no longer shows `{agent}` as busy. Then, for a group whose `team` is set, append `Dismissed: <bare name> (lead <session6>)` to the team file `## 7` - the owner's stop is the owner's word (`protocol/roles.md` `## Team flow`); route never respawns a dismissed implementer: the owner's `/lets:team spawn implementer` or the owner's word to run run-scoped. Then record `phase: blocked` and `reason: stopped`, and show what the agent left (`git status --porcelain --untracked-files=all`). Nothing it wrote is discarded. `TaskStop` fails and the agent still shows busy -> say so and keep `stopping`; start no other code-writing flow. In a parallel run the request covers every agent in a round, unless the owner names one.

### 5-D.7 Recovery (a run record exists)

Read the record. `finished_at` set -> that run is over: the owner's message names a fix -> Step 6 **A correction in words**; otherwise delete the record and go on as if there were none. Its `plan` is not this run's plan -> Ask: input - ask whether to resume that run or leave it (**Discard the run** below). Then each `### Task F<n>` without `[DONE]` that an unfinished record holds no chunk for -> add it as chunk `f<n>` (Step 6 **A correction in words**) and clear `correct_pending` on the chunk its `Fixes:` names: the task carries that fix now.

**Liveness comes from the recorded id**, never from the record's phase: `ListAgents` only says busy (`running`); a member is gone only when a send to its recorded `agent_id` returns `agent_gone` - a completed member drops out of `ListAgents` and still resumes. A record written before ids were kept (no `agent_id`) -> its agents count as gone when not listed. A member recorded `dismissed` is never messaged. Implementers keep this command's own record-based path (the 5-D.5 `nudged` flag, the resend and rehydration through `op=correct`, and the round rule of 5-D.5's Correct) - `op=receive` is used only for the analysts (Who checks, the anchor check, the allowlist architect), so one round never has two nudge stores.

**Caller tasks first.** A caller task recorded `state: running` may have done its work before the interruption; it is never re-run by itself:

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Caller task {N} ({task title}) was running when the session ended and may already have run. What now?",
    header: "Caller task",
    options: [
      { label: "Mark it done", description: "It finished before the interruption; continue with the next item" },
      { label: "Run it again", description: "Repeat it now, exactly as the plan writes it" },
      { label: "Stop", description: "Leave the run as it is; nothing changes" }
    ],
    multiSelect: false
  }]
)
```

**Several groups.** Each row below applies per chunk, with its own group's agent. What a group's `to_land` holds is still to land: a patch of it left staged by the interruption comes out first (`lets integrate --revert --patch {patch_path} --json`), then it lands as usual; nothing to apply means it had landed - record it. A landing commit made but not yet recorded is found first, by the `committing` row's check. A `correct_pending` amendment is sent when its agent is free. In the main group of a pipelined run a gone agent may have committed before it reported: before the Replacement gate run the `committing` row's check from the last recorded commit - one matching commit -> record it (`commit_sha`, or `corrections[]`), the report as a `GAP`, `phase: review`; run its CHUNK CHECKS here and give that output to the team check in place of the report - the `review` row's rehydration is not for this case. A record without a field named here reads it as empty, and a run keeps the `commit_policy` it recorded.

Then, for each chunk not `accepted`, in plan order:

| phase | check | then |
|---|---|---|
| `pending` | - | continue 5-D.4 from here - a chunk set back to `pending` by a `member_busy` NEXT included, sent before any nudge of that agent - only a chunk recorded `next_pending: true`; any other `pending` chunk waits its turn |
| `running` / `correcting` | `ListAgents` shows `{agent}` busy (its id listed `running`) | it is still working: end the turn and wait for its report; a `correcting` one that then stops without an `OK` report -> the next row |
| `correcting` | its id not listed `running` | the amendment may never have been sent. FIRST the 5-D.5 `op=peek` on the round's REPORT_FILE - `OK` -> handle it as 5-D.5; otherwise write `.lets/cache/resend-{TASK_ID}-{RUN}-{chunk}-r{round}.md` = the line `If you already applied this amendment, do not apply it again: only write the report.`, then this round's saved `correct-` file verbatim, and send it as 5-D.5's **Correct** sends one, the same `round` and REPORT_FILE. It is not the round's one nudge. No `agent_id` recorded -> `phase: blocked`, `reason: unreachable`, the Replacement gate |
| `running` | `ListAgents` shows `{agent}` idle (its id listed, not `running`) | FIRST the 5-D.5 `op=peek` on the round's REPORT_FILE - `OK` -> handle it as 5-D.5 (the report was written, only the message was lost); otherwise 5-D.5's **The one nudge** - its text by 5-D.5's rule (no report was claimed: the resume text) - on the same per-round `nudged` state: not yet nudged -> record `nudged: true` and write `.lets/cache/resend-{TASK_ID}-{RUN}-{chunk}.md` with that text, `member-run` `op=correct` with it as `correct-file=`, `id={agent_id}` and `report-file=` the same round's path (`round` unchanged, as for the 5-D.5 nudge), and handle the reply as 5-D.5; already nudged -> `op=collect ... retry=no`, record `blocked`, `reason: missing-report`. A resumed session never nudges a round twice |
| `running` | `{agent}` not running (its id not listed at all - a completed member drops out of `ListAgents` and still resumes by id) | FIRST the same `op=peek` - `OK` -> handle as 5-D.5 (the agent finished before it dropped out of the list); otherwise the idle row's path by `id={agent_id}`: 5-D.5's **The one nudge**, which carries the resume text when no report was claimed ("You stopped before your report. Continue chunk {chunk} from where you stopped - do not redo finished work - then write REPORT_FILE {path} ..."), on the same per-round `nudged` state; only `agent_gone` on that send, or no `OK` report after the nudge, -> `op=collect ... retry=no`, record `phase: blocked`, `reason: unreachable`; the Replacement gate. No `agent_id` recorded (a record written before ids were kept) -> no send: `op=collect ... retry=no`, `phase: blocked`, `reason: unreachable`, the Replacement gate. The owner-ordered 5-D.6 stop - `phase: stopping`, or `blocked` with `reason: stopped` - is never nudged (the `stopping` and `blocked` rows below) |
| `stopping` | - | 5-D.6 again |
| `review` | the recorded `report` file peeks `OK` | go on in 5-D.5 where it stopped, from the saved report, never straight to a card: the tree check, the team check - this round's verdicts are kept while the patch (pipelined: its shas) is the one they read, only the missing ones are collected - then the Accept dispatch under the run's `gate_policy`. A chunk that an open fix chunk `fixes` waits for that one. A card shown here follows the next row's rule for a gone agent |
| `paused` | the recorded `report` file peeks `OK` | Render review (5-D.5) from the saved report, with its ORIGINAL status gate - Accept included when it was `complete` and the check is clean; a recorded `patch_sha` of `null` is simply replaced. `ListAgents` does not list `{agent}` and no `agent_id` is recorded (or a correction by `id={agent_id}` returns `agent_gone`) -> a correction needs the agent that wrote the diff: `complete` shows its gate without **Correct** (Accept, Stop), `deviation-stopped` without **Correct** (Re-plan, Stop), and `blocked` goes to the Replacement gate instead |
| `review` / `paused` | the recorded `report` file does NOT peek `OK` (MISSING, EMPTY, UNTERMINATED or UNREADABLE since it was recorded) | a **rehydration** of the SAME round, not a new report: `{agent}` listed, or an `agent_id` recorded (sent by id) -> write `.lets/cache/rehydrate-{TASK_ID}-{RUN}-{chunk}-g{generation}-n{round}.md` ("Your report for chunk {chunk}, round {round}, is no longer readable at {path}: write the same report to REPORT_FILE {path} again, unchanged, and send REPORT_WRITTEN. Do not re-run Verify and do not change the work.") and send it through `member-run` `op=correct` with `id={agent_id}` and `report-file=` the SAME round path; on its reply `op=peek` the same file - `OK` -> read it in full, overwrite the record's `status` / `reason` for THIS round (`round` and `received` unchanged - it is the same report), then the row above for its phase; still not `OK`, or `{agent}` not listed with no recorded `agent_id` (or `agent_gone` on the id) -> `op=collect ... retry=no`, record `blocked`, `reason: missing-report`, then the Replacement gate. 5-D.5's "anything later in the same round is a repeat" does not apply to a reply this row asked for |
| `committing` | `git log --format=%H {base}..HEAD` | exactly one new commit whose message carries `Task: {TASK_ID}` and whose `git show --name-only --format= <sha>` lists only paths of the chunk's amended allowlist -> record `accepted` and `commit`, mark `[DONE]`; no new commit -> record `review`, then the `review` row; anything else -> record `blocked`, `reason: unrecognized-commits` |
| `blocked`, `reason: re-plan` | - | say the chunk went to re-planning; after `/lets:plan`, `/lets:execute` starts a run of the new plan |
| `blocked`, `reason: stopped`, `unreachable` or `missing-report` | - | the Replacement gate |
| `blocked`, `reason: unrecognized-commits` | - | show `git log --oneline {base}..HEAD`; stop - the owner sorts the commits out, or leaves the run (**Discard the run** below) |

A chunk whose `check`, `skeptic` or `domain.<role>` is `queued` -> send that check now, as 5-D.5 **Who checks** does, in chunk order; a queued check is not a gate.

**Replacement gate.** A replacement agent refuses to start in a dirty tree (its own clean-start rule), so check first: `git rev-parse HEAD` against `base` (a pipelined correction: against the last recorded commit, none -> `base`), and `git status --porcelain --untracked-files=all`. A temporary group's replacement starts in a new worktree: for it this tree need not be clean or at `base`; say what the old worktree still holds uncommitted, then ask the first question below, reading "the old worktree keeps what it held" for "has no changes in the tree". For every other agent the sha checked here is the compare point of the three cases:

HEAD at the compare point and the tree clean:

Ask: choice
```
AskUserQuestion(
  questions=[{
    question: "{agent} is gone and chunk {chunk} has no changes in the tree. Start a replacement?",
    header: "Recovery",
    options: [
      { label: "Start a replacement (Recommended)", description: "A new agent with the brief and every amendment so far; it has no memory of the first" },
      { label: "Stop", description: "Leave the run blocked; nothing changes" }
    ],
    multiSelect: false
  }]
)
```

HEAD at the compare point, nothing staged, and only paths of the chunk's amended allowlist changed - an unfinished diff the first agent left. Show that patch first (as 5-D.5 renders one, headed `### {agent} (gone) - {chunk} - unfinished`), then:

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "{agent} is gone and left the unfinished diff above for chunk {chunk}. What now?",
    header: "Recovery",
    options: [
      { label: "Discard it and replace", description: "Remove this diff (asked again, naming every file), then start a replacement" },
      { label: "Keep it and stop", description: "Leave the diff and the run blocked; to finish it yourself, discard the run first" }
    ],
    multiSelect: false
  }]
)
```

HEAD anywhere else, anything staged, or a path outside the chunk's amended allowlist changed -> offer neither: show what changed and stop, naming the two ways on: put the tree back to what the run expects, or **Discard the run** below.

- **Start a replacement** -> `generation+1` on the chunk and its group. A group whose `team` is set: route again, `Skill(skill: "lets:member-run", args: "op=route command=execute roles=implementer fallback=run")` - R3 answers `spawn <name-N> respawn` - spawn it with `op=spawn scope=<c> name=<name-N> role=lets:implementer`, the chunk's brief (the `g{generation}` brief below) opened by its `CONTEXT:` line, announce `respawned implementer - the previous one is gone`, and record the replacement in BOTH the group (`agent: <c>-<name-N>`, `agent_id`) and a `Member:` line in the team file `## 7`; a `member <name> <agentId>` line (the owner's `/lets:team spawn implementer` after a Stop already spawned one) -> record it as the new generation (group `agent: <c>-<name>`, `agent_id`) and send the `g{generation}` brief below with `op=next scope=<c> name=<name> id=<agentId>`; any other route answer (`busy`, `dismissed`, ...) -> stop with its remedy, as at the first spawn. Otherwise the new name is `impl-{RUN}-r{generation}` (an isolated group's: `impl-{RUN}-{group}-r{generation}`), and it becomes the group's agent for its later chunks (`op=next`); record the new spawn's `agent_id` in the group. An isolated group's replacement is spawned isolated in a new worktree: first land what the gone agent reported and never landed - its group's `to_land`, as **When an implementer is free** says, never the branch tip, which can hold commits nobody reviewed. Under policy `lead` nothing lands before its Accept: name the chunk's `commit_sha` and the old branch as what stays behind. Then set the group's `base` to the task branch's HEAD, `integrated_source` to `null`, and its `agent_id` / `agent_branch` / `agent_worktree_path` from the new spawn; write `.lets/cache/chunk-{TASK_ID}-{RUN}-{chunk}-g{generation}.md` = the original brief plus an `AMENDMENTS SO FAR:` section holding every correction file of the chunk (its `correct-` files; a nudge, resend or rehydration changes nothing and is not copied), oldest first - drop every `REPORT_FILE:` line from the copied brief and amendments, and put one operative line `REPORT_FILE: {absolute path of .lets/cache/run-{TASK_ID}-{RUN}-{chunk}-g{generation}-n0.md}` (the NEW generation, round 0) directly above `REPORT:` - a replacement never writes an earlier generation's report; an isolated replacement's brief gets fresh `BASE:` (the group's new `base`), `CALLER_TOPLEVEL:` and `MAIN_ROOT:` lines, as a group's first brief; record `agent`, `generation`, `round: 0`, `phase: running`, and clear the first agent's `report`, `status`, `reason` and `patch_sha` to `null` so no stale round describes the new one; spawn it through `member-run` with that path as `report-file=`. Say plainly that it is a new agent.
- **Discard it and replace** -> a group whose `team` is set: route first, as above - any answer but `member` or `spawn` -> stop with its remedy and keep the diff. Then Ask: gate destroy - ask in words, listing every file, before touching anything (destructive). On yes: `git restore --staged --worktree -- <each changed tracked allowlist path>` and `rm -- "<each untracked allowlist path>"`, check the tree is clean, then **Start a replacement**.
- **Keep it and stop** / **Stop** -> leave the record as it is.

**Discard the run** - the one way to leave an unfinished run, from Step 4.5, another plan's record or any stop above, only on the owner's words. No implementer may be running (wait, or 5-D.6). Print what is still open, read from git and the record, since a stopped agent may have committed without a report: every chunk not `accepted`, with its phase and its open corrections and findings; every commit in `{RUN_BASE}..HEAD` that is neither an accepted chunk's nor in `known_commits`; for each temporary group its branch and worktree, with the commits past its `integrated_source` (none -> its `base`) and what it holds uncommitted; a caller task recorded `running` or `done` without its `[DONE]`; and the uncommitted files here. Anything on that list -> Ask: input - ask in words whether to leave it all as it is; that yes also ends the reviews still open. Then dismiss the run's own members, never the team's, and delete the record file. After a typed `--solo`, or over another plan's record, that command goes on from Step 4; otherwise stop: the next typed `/lets:execute` does. Code, commits, branches and worktrees stay, and nothing is copied into the plan.

**Nothing left but the final checks** (every chunk `accepted` and landed, every caller task `done`) -> when `final.head` equals `git rev-parse HEAD`, `results` holds every command Step 5-F runs and none is `failed`, do not run them again: take `{FINAL_RESULTS}` from `final.results` and go where Step 5-F goes next. Otherwise, also without `final` -> Step 5-F, `attempts` kept.

A chunk `accepted`, or a caller task `done`, with any of its `### Task` headings not yet `[DONE]` in the plan -> mark the missing ones, also right after **Mark it done**; nothing else. Never present a replacement as the same agent, and never discard a diff without the separate confirmation above.

### 5-D.8 Scope guardian (`at-end` and `high-only`)

Reached from Step 5-F, before completion: one run analyst `pragmatist-{RUN}` through member-run, as `explorer-{RUN}` / `skeptic-{RUN}`: `Skill(skill: "lets:member-run", args: "op=route command=execute roles=pragmatist fallback=run")`. Input: the `{RUN_BASE}..HEAD` diff, the tasks that were `[DONE]` before this run (their code is at HEAD, not in this diff), the plan path and `{scope_block: judge}` (`lets:scope-block`, `plan=` the run's plan). The hand-over is a brief file `.lets/cache/pragmatist-{TASK_ID}-{RUN}.md` with its own `REPORT_FILE:` line, and the report is `.lets/cache/run-{TASK_ID}-{RUN}-pragmatist-n{round}.md` (`{round}` = 0, one more each time this review returns after a fix chunk); the member-run call passes the same absolute path as `report-file=`. The route's answer is sent and read as 5-D.5 **Who checks** does for the skeptic: a `member` line -> `op=next scope=<callsign> name=<name> id=<agentId>`; a `spawn` line -> `op=spawn scope=<c> name=<name> role=lets:pragmatist brief-file=<brief> report-file=<path>` (append its `Member:` line to the team file `## 7`); a `run` line -> `op=spawn scope=run-{RUN}` the first time, `op=next scope=run-{RUN} name=pragmatist-{RUN} id={agent_id}` after; then `op=receive` on every notification, READ EVERY REPORT IN FULL. A `GAP` is shown in the final summary as `no report`, never as clean. It checks the run for drift from the plan, machinery nobody asked for and a required part dropped; its findings go into the final summary as one "Pragmatist" row. It is recorded under `analysts` like the others (`agent_id`, `dismissed`), so 5-D.7 recovery and dismiss see it. Only here - `at-end` / `high-only` runs; per-commit runs never reach this step.

**An open REQUIRED scope proposal stops here.** Ask: input - ask in words, with its consequence, its evidence and the smallest change, marked `REQUIRED (lead-checked, not verified)`: keep the scope, or change it. A yes is a plan change - `Skill(skill: "lets:plan")`; a no is recorded in the summary. Everything else goes to the summary, not to a question.

### 5-D.9 Completion

Reached from Step 5-F, or from 5-D.8: every chunk `accepted` and landed, every caller task `done`, Step 5-F settled (every check passes or is pre-existing), and - under `at-end` / `high-only` - 5-D.8 passed -> read the record's `plan` and `run_base` (an old record: the first chunk's `base`) - they are Step 6's `{PLAN_USED}` and `{RUN_BASE}` - then dismiss the temporary implementers, record `finished_at` and go to Step 6. The record stays, so a correction still finds the main implementer; the next `/lets:execute` deletes it. Before Step 6 compose `{RUN_TIMES}` = `execute {Start -> last accept}; chunks c1 9m, c2 14m, ...; final checks {d}` (inline Step 5 composes the same string from its own timestamps) and `{FINAL_RESULTS}` from Step 5-F. A group whose `team` is set is never dismissed here: the team's implementer stays idle (`protocol/roles.md` `## Team flow`), and so does a run-scoped main implementer.

**Isolated groups' worktrees.** Completion does step 1 below for each temporary group and asks nothing: it keeps the worktree and the branch, and the summary names each with the commands that remove it (those of steps 2 and 3). Steps 2 and 3 run only when the owner asks for the cleanup. For each group compare its `integrated_source` with the tip of its `agent_branch` (`git rev-parse {agent_branch}`). Not equal, or the branch is gone -> remove nothing; say which commits were never integrated (`git log --oneline {integrated_source}..{agent_branch}`). Equal -> Ask: gate destroy - it asks at every level, in words, naming the branch and the worktree; only on the user's yes, each a separate command, in this order:

1. `member-run` `op=dismiss` FIRST, `id=<the group's agent_id>` - read the id, then record `dismissed: true` and `agent_id: null` in ONE record write, then the call; its stop must be confirmed, so the agent can commit nothing more.
2. Compare `integrated_source` with `git rev-parse {agent_branch}` again, then `git worktree remove {agent_worktree_path}` - plain, never with `--force`: a failure (a dirty agent tree) stops the cleanup here, and it is not retried.
3. Compare them once more, then `git branch -D {agent_branch}`.

Any mismatch at step 2 or 3 -> remove nothing more and list the unintegrated commits.

## Step 6: Record Completion

**Final summary (both writers).** Print, ask nothing:

```
Run **{task title}** (`{TASK_ID}`): {done | done with open points}
Head: {short sha}
Commits:
- {sha} {subject} - {chunk}, Risk {risk}, written by {agent | this session}, check {verdicts | not checked}, accepted by {owner | team | -}{, corrected by {sha}}
Deviations: {one line each | none}
Final checks: {each command and its result; a test deferred by --tests-at-end is named as such}
Open points: {one line each | none}
```

A chunk with a `GAP` or a missing report comes first and is never shown as clean. The commits are `{RUN_BASE}..HEAD` (a run in this session: from its first commit); a chunk this session wrote is `not checked`. Chunks done before this run get one line above the commits: `Done before this run: {ids}`. Open points: pre-existing failures, a REQUIRED proposal the owner declined, RECOMMENDED proposals, the Pragmatist's findings, each kept temporary worktree with its remove commands. Last line: `Nothing is pushed. Something to change - say it here.`

**A correction in words** after it. Three fixes are a task of the plan before any work on them starts, whoever writes them: what the owner asks for here, a failed final check (Step 5-F), and a correction to a landed temporary chunk (5-D.5). For each, first add the fix to the plan as `### Task F<n>: {the fix}` - after the last open `### Task F<n>`, else above the first task without `[DONE]`, else last, above the closing REMINDER line - with its `**Files:**` (`Create:` / `Modify:` lines), `**Risk:**` (as the owner says, missing = high), a `Fixes:` line naming the chunk and commit it corrects when there is one, `**Verify:**` and `**Commit:**`. A `Create:` path that neither the original plan nor the owner named -> Ask: gate commit-new-file first (under `--auto` that is a halt). A typed `--gate` applies from here on, for every writer, as Step 4.5 says: a record gets it as its `gate_policy`, and `approval` names the command; none typed -> a record keeps its own. Then it runs as any other task, by the typed flag's writer, else the one that finished the run or is running it:

- **This session** -> Step 5.
- **Implementers, and a record whose main implementer is not dismissed** -> a finished one is reopened first (`finished_at` cleared, HEAD added to `known_commits`). Record the task as chunk `f<n>` of the main group, its allowlist = its Files and its `fixes` = the chunk its `Fixes:` names, and send it with its own brief through 5-D.4 and 5-D.5 under the run's gate policy. `agent_gone` on a record just reopened -> the next line, not the Replacement gate.
- **Implementers without such a record** -> delete a finished or just reopened one (its `gate_policy` carries over when no `--gate` is typed), then Step 4.6 and on: a new run with its own Start, still by implementers, in which only the tasks without `[DONE]` are left.

Then Step 5-F and this summary again. Undoing a commit is `git revert --no-edit <sha>` - a new commit, on the owner's word, added to `known_commits`; nothing here pushes.

After implementation is complete (all plan tasks done). **Under `--auto`:** write the `done` pipeline-state marker (the Pipeline-state marker helper, phase `done`) so the statusline / a watcher sees the run finished.

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
BRANCH=$(git branch --show-current)
BRANCH_SLUG=$(echo "$BRANCH" | tr '/' '-')
# {PLAN_USED} = the plan this run executed: Step 2's echoed PLAN= path (a delegated run: the
# record's `plan`, read in 5-D.9). Empty only when that value is no longer known (a compaction) -
# then the newest plan for the task is NAMED as unconfirmed, never recorded as the one that ran.
PLAN_LINE='{PLAN_USED}'   # single-quoted, '\'' for a quote inside: a path is data, never expanded
if [ -z "$PLAN_LINE" ]; then
  SLUG=${BRANCH#feature/}; [ "$BRANCH" = "{LETS_MERGE_BRANCH}" ] && SLUG="${TASK_ID}"
  G=""
  [ -n "${TASK_ID}" ] && G=$(ls -t "$LETS_PROJECT_ROOT/.lets/plans/"*"${TASK_ID}"-*.md 2>/dev/null | grep -v -E -- '-idea(-v[0-9]+)?\.md$' | head -1)
  [ -z "${TASK_ID}" ] && [ -n "$SLUG" ] && G=$(ls -t "$LETS_PROJECT_ROOT/.lets/plans/"*"${SLUG}"*.md 2>/dev/null | grep -v -E -- '-idea(-v[0-9]+)?\.md$' | head -1)
  PLAN_LINE="${G:+$G (newest plan for the task, not confirmed as the one that ran)}"
fi
# The range is TASK-scoped (a plan can run across sessions): the task boundary start: first, then the
# delegated run's first chunk base ({RUN_BASE}, empty on the inline path), then the legacy session ref.
# The comment names the boundary it counted from - task start and run start differ across runs.
# valid() reads its argument through `for r` - a dollar sign followed by a digit is replaced by Claude Code before the model reads this file.
valid() { for r; do printf '%s' "$r" | grep -Eq '^[0-9a-f]{7,40}$' && git rev-parse --verify --quiet "$r^{commit}" >/dev/null; return; done; return 1; }
TASK_FILE=$(lets worktree task-state path 2>/dev/null) && case "$TASK_FILE" in /*/.task-*) ;; *) false ;; esac || TASK_FILE="$LETS_PROJECT_ROOT/.lets/sessions/.task-${BRANCH_SLUG}"
START_REF=$(sed -n 's/^start: //p' "$TASK_FILE" 2>/dev/null | head -1); FROM="task start"
valid "$START_REF" || { START_REF='{RUN_BASE}'; FROM="run start (first chunk's base)"; }
valid "$START_REF" || { START_REF=$(cat "$LETS_PROJECT_ROOT/.lets/sessions/.session-start-ref-${BRANCH_SLUG}" 2>/dev/null); FROM="legacy session start"; }
# Degrade loud - never a number from no boundary, and never "0" for "unknown".
if valid "$START_REF"; then
  COUNT="$(git log --oneline "${START_REF}..HEAD" | wc -l | tr -d ' ') (since the ${FROM}, $(git rev-parse --short "$START_REF"))"; LOG=$(git log --oneline "${START_REF}..HEAD")
else
  COUNT="unknown - no task boundary"; LOG="(commit range unavailable - no valid start: in this branch's task-state and no run base)"
fi
B=$(git branch --show-current); NOW=$(date +%s); T0=""; TFROM=""
[ -n "$B" ] && [ "$B" != "{LETS_MERGE_BRANCH}" ] && T0=$(git reflog show --date=unix --format=%gd "refs/heads/$B" 2>/dev/null | tail -1 | sed -n 's/.*@{\([0-9][0-9]*\)}$/\1/p')
[ -n "$T0" ] && TFROM="branch created"
if [ -z "$T0" ]; then
  P=$(ls "$LETS_PROJECT_ROOT/.lets/plans/"*"-"${TASK_ID}"-plan"*.md 2>/dev/null | sort | head -1)
  S=$(basename "$P" 2>/dev/null | cut -c1-15)    # YYYY-MM-DD-HHMM
  if [ -n "$P" ]; then
    # BSD: seconds given explicitly (BSD fills missing fields from now); GNU: reformat first - "-2005" would read as a timezone
    T0=$(date -j -f '%Y-%m-%d-%H%M%S' "${S}00" +%s 2>/dev/null || date -d "$(printf '%s' "$S" | sed 's/^\(....-..-..\)-\(..\)\(..\)$/\1 \2:\3:00/')" +%s 2>/dev/null)
    [ -n "$T0" ] && TFROM="plan start"
  fi
fi
if [ -z "$T0" ]; then T0='{EXEC_START}'; case "$T0" in ''|*[!0-9]*) T0="" ;; *) TFROM="execute start" ;; esac; fi
ELAPSED=""; [ -n "$T0" ] && ELAPSED="$(( (NOW - T0) / 3600 ))h$(( (NOW - T0) % 3600 / 60 ))m"
RUN_TIMES='{RUN_TIMES}'; FINAL='{FINAL_RESULTS}'
mkdir -p "$LETS_PROJECT_ROOT/.lets/cache"
cat > "$LETS_PROJECT_ROOT/.lets/cache/exec-complete-<task-id>.md" <<EOF
## Plan execution complete $(date +%Y-%m-%d)

Plan: ${PLAN_LINE:-unknown}
Commits: ${COUNT}
Wall time: ${ELAPSED:-unknown} since the ${TFROM:-execute start}; ${RUN_TIMES:-execute time unknown}
Final checks: ${FINAL:-none run}

${LOG}
EOF
```

`{PLAN_USED}` and `{RUN_BASE}` are substituted by the orchestrator inside the single quotes (`'\''` for a quote inside a path - a `$` or a backtick in a path stays literal): the inline path passes Step 2's `PLAN=` and an empty `{RUN_BASE}`; a delegated run passes the two values 5-D.9 read. `{EXEC_START}`, `{RUN_TIMES}` and `{FINAL_RESULTS}` (single-quoted likewise; `{EXEC_START}` is the `date +%s` recorded at the execute start) come from `## Progress and time` and Step 5-F, composed in 5-D.9 or inline Step 5. A value no longer in context is substituted empty - never re-derived by hand.

```lets-tracker
comment-add task=<task-id> body-file=.lets/cache/exec-complete-<task-id>.md
```

## Rules

- What approves code: the `/lets:execute` the owner typed, whoever writes (5-D.2). Nothing is spawned before Start is printed.
- What approves a commit: the typed command where the gate policy does not stop, the owner's Accept where it does, and the typed command for a pipelined run's local commits. Nothing here pushes.
- One writer per tree: while an implementer works in this tree, this session edits no repository file, and a stop is confirmed before anything else writes.

## Output

**After completion:**
```
┌─ LETS ─────────────────────────┐
│  Check?   /lets:check          │
│  Review?  /lets:review --local │
│  Done?    /lets:done           │
└────────────────────────────────┘
```

**If no plan found:**
```
┌─ LETS ─────────────────────────┐
│  Plan?  /lets:plan             │
└────────────────────────────────┘
```
