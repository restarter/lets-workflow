---
description: Structured planning - read the code, settle the open questions, design one approach, have experts check it, write a detailed implementation plan
argument-hint: "[task-id or feature description] [--fast] [--solo] [--ask-orc] [--idea]"
---

# Plan

Turn a task or idea into a detailed implementation plan: read -> ask -> design -> experts check the design -> write the plan -> self-check -> stop. The owner is asked only what changes the plan; a run with nothing to ask reaches the saved plan with no stop.

**HARD-GATE: This command produces a plan, NOT code. No files are modified except .lets/plans/, `.lets/cache/scope-*` (the scope-block detail file), the agent report files under .lets/reports/ that the agent-report skill names, and the team-mode bookkeeping a dispatch makes member-run and `/lets:team` write - `.lets/cache/route-*` (member briefs), `.lets/cache/routes-*` (member-run's routes copy at a spawn), `.lets/cache/nudge-*` (op=receive), `.lets/cache/member-*` (a spawn brief) and the team file's `## 3` rows, `## 7` lines and `## 8` GAP lines - never a repository file. The command ENDS when the plan is saved - implementation starts ONLY when the user runs `/lets:execute`. Nothing the user says after the plan ("ok", "approved", a question) starts it.**

## Flags

| Flag | Effect |
|---|---|
| `--fast` | No one-shot agent: every dispatch uses `fallback=inline`. A team's members still take part (one may be spawned on first need); outside a team worktree, or with `--solo`, this session does every step itself. The questions, the self-check, the plan format and the saved file do not change |
| `--solo` | As if there were no team (`protocol/agents.md` `## Team mode`) |
| `--ask-orc` | The plan's questions go to the orchestrator first (Step 4) |
| `--idea` | A concept document instead of a plan (next section). `--fast`, `--solo` and `--ask-orc` have no effect with it - name a typed one in one line and go on |

Who does the work:

| Run | Read | Design (work that is not small) | Check the design |
|---|---|---|---|
| team worktree | the team's explorer | the team's architect | the team's skeptic and domain roles; a role the team lacks runs as a one-shot |
| team worktree, `--fast` | the team's explorer | the team's architect | the team's members only |
| elsewhere, or `--solo` | this session; one-shot explorers when the area is large | a one-shot architect | one-shot experts |
| elsewhere with `--fast`, or `--solo --fast` | this session | this session | this session, and the output says so |

## --idea mode

`/lets:plan --idea` (combinable with a task-id) writes a **concept document**, not a plan: the wish, captured before anyone decides how to build it. `/lets:execute` never picks it up and refuses it by path; a later `/lets:plan` on the same task reads it as input.

| Step | In `--idea` mode |
|---|---|
| 3, 5, 6, 8 | SKIPPED - no codebase exploration, no design, no experts; no code snippets or file paths anywhere in the document |
| 4 | Questions about the wish: who wants it, why, how it should feel, what triggers it, what is out of scope, who takes it over (the handoff target); then behaviour variants the user would notice, not implementations. Always in this chat |
| 7 | The idea template below - NO `STOP` banner (there is nothing to execute) |
| 9 | Save via `Skill(skill: "lets:artifact-path", args: "kind=idea ext=md task={TASK_ID}")` and record it (below) |

Idea template:

```markdown
# {Idea name}

> **IDEA BANK ENTRY - NOT A PLAN.** Nothing here is executable; /lets:execute refuses this file.

**Task:** {task-id or none}
**Date:** {YYYY-MM-DD}

## Problem
## What exists today
## The wish (user-visible behaviour)
## Triggers
## Constraints
## Open questions
## Handoff
```

When a task is active:

**Tracker protocol:** `Skill(skill: "lets:protocol-tracker")` before this and any later `lets-tracker` block here, unless its text is in your current context.

```lets-tracker
comment-add task=<task-id> body="Idea document: .lets/plans/<ARTIFACT basename>"
```

Output: the saved path and one line - "Idea saved - run `/lets:plan` on this task to turn it into a plan."

## Step 1: Capture the Goal

Strip the flags of the table above from the arguments; the rest is a task id or the feature goal. No goal typed -> the active task is the goal (Step 2). Neither -> Ask: input - "What are you trying to build or change?" - and wait.

## Step 2: Task Context

Use the **detect-task** skill to find the active task: `Skill(skill: "lets:detect-task")`.

If Step 1 captured an explicit `<task-id>` argument (e.g. an interactive `--flow plan` launch into a fresh worktree), resolve-and-claim it per the **detect-task** *explicit task-id argument* convention - pointer only, don't re-paraphrase. `--orc` is stripped per that convention before the task-id test.

If task found:
```lets-tracker
show task=<task-id>          # returns {id,title,status,url,description}
comment-list task=<task-id>  # existing comments; absent -> continue with the description alone and say so
```

Load: title, description, existing comments, plus any further field the adapter's `show` declares in `returns:` (beads declares `design`).

**Idea input.** Look for an idea document on this task and, when one exists, Read it as input to Step 4:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
ls -t "$LETS_PROJECT_ROOT/.lets/plans/"*"-{task-id}-idea"*.md 2>/dev/null | head -1
```

If no task found, warn:
> "No active task detected. Every session needs a task. Create one (the `create-task` skill) or pick from the tracker's `ready` view."

Continue without waiting; the warning is the whole gate.

**Scope block.** `Skill(skill: "lets:scope-block", args: "task=<id or none> plan=none")` - built once here and reused by every later dispatch of this run (rebuilt per the skill's `## Reuse` rule). It asks nothing.

## Dispatch

Steps 3, 5 and 6 name the roles, the mode line and the prompt body; this section is how they run. Read `${CLAUDE_PLUGIN_ROOT}/protocol/agents.md` before the first dispatch unless its text is in your current context.

1. **Route.** `Skill(skill: "lets:member-run", args: "op=route command=plan roles=<the step's roles, bare> fallback=one-shot")` - `fallback=inline` under `--fast`; `--solo` adds `solo`; a later step passes `team=<c>`. A `member` or `spawn` line -> that member gets one brief with one item per focus area or question (`## Team mode`). An `inline` line -> this session does those items itself. `TEAM off` -> every role takes the fallback: a one-shot, or this session itself under `--fast`.
2. **Name the report files.** `Skill(skill: "lets:agent-report", args: "op=open command=plan task={task-id} names=<name>,...")` for the first dispatch of the run (task omitted when none), `op=add dir={REPORT_DIR} names=...` for every later one. A repeat dispatch of a role takes a fresh name (`skeptic-2`), never the old file.
3. **Send** every member brief and spawn first, then ALL one-shot Task calls in ONE message:

```
Task(
  subagent_type="lets:{role}",
  prompt="ultrathink

REPORT_FILE: {this agent's path}

{the step's mode line}

FEATURE GOAL: {goal}
PROJECT CONTEXT: {the stack, conventions and rules of the project's CLAUDE.md that bear on this feature - the agents do not load that file}
ANSWERS SO FAR: {the settled questions, each with who answered}

{the one slot of the step:}
{scope_block: advise}   (Step 3)
{scope_block: build}   (Step 5)
{scope_block: judge}   (Step 6)

{the step's body}"
)
```

   A slot renders the Step 2 block plus that audience's line. `ultrathink` is left out for the explorer.
4. **Collect.** One-shots with `op=collect dir={REPORT_DIR} names=...`, each member with `op=receive` - READ EVERY REPORT IN FULL. A `GAP` is named in the step's output and kept for the plan's `### Coverage gaps`; this session covers what it can itself and says so. A gap never reads as "no findings".

## Step 3: Read

Decide who reads and say it in one line: `Reading: the team's explorer`, `Reading: this session - {N} files` or `Reading: {N} explorers - {areas}`.

- In a team worktree the team's explorer maps every focus area (`roles=explorer`, one item per area).
- Elsewhere this session reads itself: the entry points, the modules the feature touches, the patterns it should follow. The area is large when it splits into parts that can be mapped separately and reading them all here would crowd out the design; then one explorer per part, names `explorer-1`, `explorer-2`, ...

Mode line: `{FOCUS AREA} EXPLORATION`. Body: what to find, as bullets for this area; "Return the structured exploration report as defined in your system prompt. Focus ONLY on {focus area} - other explorers cover other areas."

Print the result and go on - no checkpoint:

```
## Codebase Map

### {Area}
{key findings with file:line}

Not covered: {areas nobody read, or nothing}
```

## Step 4: Ask

Collect what only the owner knows - scope, limits, success, behavior nobody wrote down - and every real fork.

**Real fork:** after reading the code at least two options would work, and they differ in behavior, cost, risk or reversibility, so the owner could reasonably pick either. Another layout, name or step order of the same design is not a fork.

The bar is "the answer changes the plan". What the code, the task or its comments answer is not a question. **Nothing left -> no stop:** print the assumptions in one or two lines, record them in the plan as `(assumed)`, go on.

Otherwise ONE message in plain words, at every gate level. Ask: input

```
Questions for **{title}** (`{task-id}`) - answer by number; "ok" takes every recommendation.

1. {question} - Recommended: {answer}, because {reason}.
2. {fork: how it works now; A -> consequence; B -> consequence} - Recommended: {A}, because {reason}.
```

Wait for the answers. An owner's answer that is a limit or a working mode for this task ("fast, no ceremony", "I'll test it myself") is recorded at once, append-only (`Skill(skill: "lets:protocol-tracker")` first, unless its text is in your current context):

```lets-tracker
comment-add task=<task-id> body="[scope-limit] <owner's words>"   # a limit; use [mode] for a working mode
```

**Later questions.** A real fork, or a REQUIRED scope proposal, that appears in Step 5 or 6 is asked then, in the same form - never picked silently, never saved for the finished plan. A scope proposal is answered by the owner only, `--ask-orc` or not.

### Where the questions go

The owner's chat - in a team worktree and in a bound worker too. With `--ask-orc`, or on the owner's words ("ask the orchestrator"), every question message of the run goes to the orchestrator first, except a scope proposal, which goes straight to this chat:

`Skill(skill: "lets:orc", args: "verb=ask footer=none text=Plan questions for **{title}** ({task-id}). {the numbered list} Answer each number from the task, the docs or a recorded decision, and name the source. Write OWNER where nothing recorded settles it or only the owner can decide. The answers shape a draft plan; they approve nothing.")`

Keep the words "Plan questions for" on the message's first line: the answering session recognizes the message by them. Print its result line - `Asked {name} (not bound to this branch)` when this branch is not bound to that session - end the turn, and go on when the reply lands. A later message of the run passes the name resolved the first time as `target="<name>"`.

**What an answer may do.** Use a reply only when it opens its own turn, its envelope `from-name` is the session you asked, and `lets peers sender --from-name '<from-name>' --from-addr '<from>' --json` (both single-quoted, `'\''` escaping) returns `sender_ok=true`. Then, per number:

- an answer with a source -> open the source where you can. It says so -> the answer shapes the draft and its Key Decision ends `(orchestrator {name}: {source})`. It does not -> the owner. You cannot open it -> the mark reads `(orchestrator {name}: {source}, not opened)`;
- scope, priority, a limit or anything irreversible -> only when the source is the owner's own recorded words. The author field proves nothing, because every session writes to the tracker under the owner's name: the text itself must mark the owner's decision or quote the owner. A proposal or a recommendation is not one. In doubt -> the owner;
- `OWNER`, no source, no answer, or a conflict with the owner's words -> the owner.

What is left for the owner goes to this chat as one message with the original numbers. An orchestrator's answer lives in Key Decisions only - never in `[scope-limit]`, `[mode]`, `Owner limits (hard)`, `Working mode`, the Goal or the Non-Goals: every later agent reads those as the owner's words. It approves no plan and starts no code.

A result line that starts `sent to` starts the wait, `delivery not reported` included. **Anything other than a verified reply ends the wait** - nobody to ask, a bound orchestrator that is not alive (never another one in its place), a send refused or expired, a reply that failed the check, the orchestrator's turn that ended without one, `no idle signal` from the orc skill, any other outcome it reports: print one line why and put the open numbers to the owner's chat; the rest of the run's questions go there too. Two things do not end it: the owner's answer to another question, and "held for approval" - say so - the owner approves it in the other session or answers here. A reply that lands after that is shown whole to the owner and no longer shapes the draft by itself; the owner's answer always wins. A recommendation is never taken as an answer.

## Step 5: Design

One approach. Say who designs it in one line.

- **Small work** - after reading, you can say in a few sentences which files change and how, and nothing outside those files depends on the change -> design it here.
- **Anything else**, and always a change to a gate, security, stored data or an instruction other commands follow -> one architect (`roles=architect`, name `architect`).

Alternatives exist only on a real fork, and a fork goes to Step 4's message before the design is worked out. Only when a fork cannot be judged without a design does the architect's brief cover both options, as ONE item - two items could be dealt to two architects. Any other option you dropped gets one line, `Rejected: {option} - {why}`; none was worth rejecting -> no such line, never invent one.

Mode line: `DESIGN MODE: {approach name}`. Body: the approach, the Codebase Map, and:

```
Design THIS approach into a full architecture: exact files, functions and interfaces; follow the patterns in the map; keep to the answers above.
Return: Summary (what and why) - Components (file, responsibility, key interface) - Files to create and to modify - Data flow - Risks - Rejected options, one line each with the reason, only real ones - Open forks: options that differ in behavior, cost, risk or reversibility and that nobody has decided - Scope proposals: what goes beyond the scope, each with its size, or none.
```

No architect report -> design it here and say so. Show the design (summary, files, data flow, risks, `Rejected:` lines, scope proposals apart) and go on - no checkpoint.

## Step 6: Check the Design

Before any plan text: a design is cheap to change now. Pick the experts yourself - no card - and name them in one line, e.g. `Checking the design: skeptic, qa (team) + database (one-shot)`.

- always `skeptic`: it tries to refute the design's decisions and its claims about existing code;
- `pragmatist` when the work is not small;
- `security`, `database`, `backend`, `frontend`, `devops`, `qa` by what the change touches;
- in a team worktree the roster's domain roles always join, announced `<roles> join from the team` (`protocol/agents.md` `## Team mode` item 8);
- never `architect` - it does not judge its own design; `actor` only when the owner named a personality source (**actor-fetch-personality** skill; its text goes into the body as a `PERSONALITY:` block).

Mode line: `MODE: plan - evaluate a design`. Body: the design. The skeptic's body goes on with one numbered item per decision and per claim about existing code, each with the evidence behind it, and last: "Which real fork did this design decide without asking the owner?"

Print `## Design check` with each expert's verdict and key point, then settle every finding:

- a defect -> fix the design and say what changed. A fix that changes a decision or a contract goes back to the skeptic once (a fresh name). A defect you cannot fix is asked as a Step 4 question; none reaches the saved plan unnamed;
- an UNVERIFIABLE item -> get the missing evidence yourself (read, or one small check). Still open -> the claim goes to Key Decisions as `(assumed)` and into Plan Ready's `Assumed:` lines, never as a fact;
- a real fork or a REQUIRED scope proposal -> Step 4's message. An answer that changes the design -> redo that part as Step 5 says, and the changed decision goes to the skeptic once (a fresh name);
- a RECOMMENDED scope proposal -> one line with its size, not in the design.

Nothing open -> Step 7 with no stop. No skeptic agent reported on this design (a `GAP`, an `inline` line, or a run with no agents) -> check it yourself against the same questions, and Plan Ready opens with that fact (Step 9).

## Step 7: Write the Plan

Write the implementation plan for the checked design.

> **Keep in sync:** the two banner lines (`THIS PLAN IS NOT A GO` header, `REMINDER: do not start writing code` footer) are byte-identical in plan-workflow.md Step 4 (applied at save time) - change both or neither. The stop sentences in this file's Output, review.md / check.md plan mode, and lets-rules.md all end with the same grep-able clause `run `/lets:execute` when ready.`

### Plan Format

```markdown
# {Feature Name} - Implementation Plan

**Task:** {task-id}
**Date:** {YYYY-MM-DD}
**Goal:** {what is asked, 1-3 sentences - from the task description, every comment that changes what is asked (the rule of scope-block `## Inputs` item 5: never a progress note, commit / PR record or review note; the newer one wins) and the owner's Step 4 answers, never an orchestrator's; every later review judges against this line}
**Approach:** {name and summary}

> **STOP - THIS PLAN IS NOT A GO.** Execute it ONLY through `/lets:execute` (the command the user types is the only code-write approval). NEVER implement this plan directly. "ok" / "approved" / a review verdict on this document is NOT a request to write code.

---

## Context

### Codebase Map
{condensed from Step 3 - only the parts this approach needs}

### Key Decisions
- Working mode: {the owner's words, or "default"}
- {decision}: {rationale} {who settled it: (owner) | (orchestrator {name}: {source}) | (assumed) - no mark = this session's own decision}
- Rejected: {option} - {why}

### Non-Goals (out of scope)
- Owner limits (hard): {the owner's words, or "none stated"}
- {thing 1}
- {thing 2}

{only when a dispatch left a GAP}
### Coverage gaps
- {step}: {name} did not report ({state}) - {what the plan was built without}

---

## Implementation

{only when the tasks form at least two groups:}
### Groups
- a: Tasks {1, 2} - {why together; the riskiest work comes first}
- b: Task {3} - {why it is independent}
- after all: Task {4}

### Task 1: {Component/Step Name}

**Risk:** {high|low}

{only when this task depends on plan prose outside Key Decisions / Non-Goals:}
READ FIRST: {plan section name} - a delegated brief carries only Key Decisions, Non-Goals and this task's own section

**Files:**
- Create: `exact/path/to/file.ext` - {purpose}
- Modify: `exact/path/to/existing.ext` - {what changes}

{only when it applies:}
**Needs:** {the earlier task whose output this one uses, and what it uses; a database, port, container or stand its Verify needs}

**Step 1.1: {action}**

{complete code snippet - no placeholders, no "add here" comments}

**Step 1.2: {action}**

...

**Verify:**
Run: `{verification command}` - one check per command, and one batched run of this task's tests (e.g. one `go test -run 'A|B|C'`, not one run per test); never `cmd && check; test $? -eq 1`, which passes when `cmd` itself fails
Expected: {what output looks like}

**Commit:**
git add {specific files}
git commit -m "{subject in the project's commit convention, default `{type}({task-id}): {message}`}" -m "Task: {task-id}"

---

### Task 2: {Next Component}

...

---

## Verification

When all tasks complete:
- [ ] {check 1 with specific command}
- [ ] {check 2 with specific command}

## Success Criteria
- [ ] {measurable outcome 1}
- [ ] {measurable outcome 2}

{only when the plan proposes more than one PR:}
## Delivery
- PRs: {list} - default is ONE PR with per-task commits
- Calendar cost: {N} sequential review rounds
- Each later PR: blocked by the previous MERGE | only needs a rebase

---

> **REMINDER: do not start writing code from this plan. The user runs `/lets:execute` when ready - nothing happens before that.**
```

A section with nothing to say is left out, except what other commands read: the title block, both banner lines, `### Key Decisions` with `Working mode:`, `### Non-Goals (out of scope)` with `Owner limits (hard):`, and each task's `**Files:**`, `**Verify:**`, `**Commit:**` and `**Risk:**`.

**Groups.** Two tasks are in different groups only when all four hold: they share no file (tests, generated files and CHANGELOG included); neither uses what the other adds or changes; each one's Verify passes on the base without the other; their checks can run at the same time. In doubt -> one group. Work that touches what every task touches (CHANGELOG, docs) goes into one final task, `after all`. `/lets:execute` starts from the list and its own rules decide.

## Step 8: Self-check

### Plan Quality Gates

Before saving, verify the plan passes these gates and fix what fails:
- Every task is 15-60 minutes of work
- Every code snippet is complete (no `// TODO` or `// implement here`)
- Every task that touches existing code names exact files and functions
- Every task that creates new code shows the interface (signatures, types)
- Every task has a verification step with expected output
- Every logical unit has a commit point
- Every task that carries a commit point states `**Risk:** high|low` under its heading - `high` when it holds a gate, fail-closed logic, security logic or git-destructive logic, `low` otherwise; a missing Risk line is read as `high` (`/lets:execute` reviews by it). Keep in sync: the same rule is in `plan.workflow.js` (`planPrompt`, `planReviewPrompt`)
- File paths are exact and verified against the codebase map or your own reads
- The STOP banner (`THIS PLAN IS NOT A GO`) is the first thing after the title block and the REMINDER footer is the last line - a plan without them is not finished
- No Verify masks a failure: each check is its own command with its own Expected - `cmd && git grep -q X; test $? -eq 1` passes when `cmd` fails
- A task that depends on any prose section other than Key Decisions and Non-Goals opens with `READ FIRST: <section>` - `/lets:execute`'s delegated brief carries only those two sections and the task itself
- Every file a step names is in that task's **Files:** list; task order respects dependencies (no task uses what a later task creates); sample code agrees with its Verify (the command exercises the code shown and Expected matches it); a global config change names the tests it touches.
- Verify cost: per task one batched run of its tests; planted red/green defects only on `Risk: high` tasks, as few as prove the point.
- Non-Goals fit in 8 bullets - they ride every agent prompt through the SCOPE block.
- Groups are true by the four conditions of `**Groups.**` above
- Every question asked has its answer and who gave it in Key Decisions, every assumption is listed, every open defect of Step 6 is named

> **Keep in sync:** the first three bullets above also live in `skills/plan-workflow/plan.workflow.js` (`planPrompt`, and `planCheckPrompt`'s `[Feasibility]` for the first) and `commands/check.md` `--plan` `[Feasibility]` (the first).

- More than one PR -> a `## Delivery` section shows the calendar cost of sequential reviews, whether each later part is blocked by the previous MERGE or only needs a rebase, and keeps one PR with per-task commits as the default unless a merge dependency is real

## Step 9: Save and Stop

### Save Plan

Resolve the path via `Skill(skill: "lets:artifact-path", args: "kind=plan ext=md task={TASK_ID}")` (TASK_ID from Step 2; omit `task=` when none) and Write the plan to the echoed `ARTIFACT_FILE` VERBATIM. Shape: `.lets/plans/{date}-{HHMM}-{task-id}-plan[-vN].md`, e.g. `.lets/plans/2026-08-22-0210-lets-05c4s-plan.md`. The task id is the identity (branch slug not needed); a second plan in the same minute becomes `-v2` - never overwritten. `.lets/` is shared across worktrees, so NEVER hand-build the path (lets-05c4s).

### Record in the Tracker

If active task found:
```lets-tracker
comment-add task=<task-id> body="## Plan: {feature name}

Approach: {name}
Tasks: {N} implementation tasks
Key files: {top 3-5 files}
Plan: {saved plan path}
{when any GAP: Coverage gaps: {step}: {name} ({state}), ...}"
```

### Show Output

```
{when no skeptic agent reported on the design:}
**The design was not checked by the skeptic** ({GAP | inline | no agents}) - `/lets:check --plan` or `/lets:review --plan` reads the finished plan.

## Plan Ready: **{task title}** (`{task-id}`)

Saved: `{ARTIFACT_FILE}`
Built: {the roles that took part, team or one-shot | fast mode (no one-shot agents; team: <roles that took part>) | this session only}
{when any GAP: one line per gap - {step}: {name} did not report ({state})}

### Approach
{2 sentences}
{one line each, when there are any:}
Rejected: {option} - {why}
Assumed: {assumption}

### Tasks
1. {task 1 name}
2. {task 2 name}
...

### Key Decisions
- {decision}

{when an orchestrator answered a question:}
### Answered by {orchestrator name}, not by you
- {number}. {question} -> {answer} ({source})

**Plan saved. I will not write any code from it - run `/lets:execute` when ready.**

Want a clean context before executing? Run `/clear` then `/lets:execute` - the task stays active.
```

```
┌─ LETS ─────────────────────────────┐
│  Check plan?   /lets:check --plan  │
│  Review plan?  /lets:review --plan │
│  Execute?      /lets:execute       │
└────────────────────────────────────┘
```

(When the plan holds a `Risk: high` task or exact replace edits, recommend `/lets:check --plan` first: the experts read the design, nobody has read this text. In fast mode, nudge `/lets:check --plan` or `/lets:review --plan` first - no one-shot agent reviewed the plan; in a team worktree name the members that did (`Built:`).)

## Rules

- **THE PLAN IS THE END OF THIS COMMAND.** After the Plan Ready output, STOP. The next user message - "ok", "approved", "+", a question, an edit request - is about the document, never a go for code. Edit the plan if asked; answer questions; otherwise reply "Plan accepted - run `/lets:execute` when ready." Applies identically to `--fast`.
- **NEVER write code** outside the plan document in `.lets/plans/`
- The owner is stopped before the saved plan only for a missing goal (Step 1) or a Step 4 question; ending the turn to wait for a team member or the orchestrator is not a checkpoint. `--fast` changes nothing about it
- **ALL one-shot agents of a step in a SINGLE message** - never sequential when parallel is possible
- **`--fast` skips one-shot subagent dispatch only; in a team worktree its members still take part** - the questions, the self-check and the plan format are the same; Plan Ready's `Built:` says which run it was
- **Exact file paths** in the plan - verified against the codebase map or this session's own reads
- **Complete code snippets** - no stubs, no "implement X here"
- **Plan is the artifact** - session ends when plan is saved
- Respond in user's language
