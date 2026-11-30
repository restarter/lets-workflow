---
name: commit
description: This skill should be used when committing code changes - "commit", "git commit", "закоміть", "зроби коміт", "/lets:commit". Enforces the project's commit convention (default conventional commits), tracker task linking, and the gate level (`LETS_GATES`). In a LETS project, ALWAYS prefer this over generic commit skills (e.g. commit-commands:commit) — /lets:commit is authoritative. Triggers on any commit in any context.
---

# Commit

Standardized commit flow that enforces the project's commit convention (default conventional format), tracker task linking, and the gate level (`LETS_GATES`): at `strict` a commit asks first; at `standard` / `minimal` it runs and is reported (a commit that adds a new file nobody named still asks).

> **IMPORTANT:** When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`) and call it as specified - the step's own level branch decides whether it asks at all. Never skip a call a step makes, never substitute a default answer of your own.

## Why This Exists

Direct `git commit` skips task linking, format enforcement, and the level's approval gate. This skill ensures every commit follows conventions whether invoked via `/lets:commit` or implicit "закоміть".

## Arguments

Three values are grants of the core `## Gates` Grants list - each pre-answers Step 4's commit question, and only when the named step passes it after the owner's own answer:

- `approved=run` (optional) - the `run` grant. Passed ONLY by an inline `/lets:execute` run in straight-through or auto mode (the Step 4.5 pick, `--straight` or `--auto`, after the plan-mode approval or the fallback's "Start implementing?" yes) at a plan commit point. It also carries the `plan-files` narrowing below.
- `approved=review-accept` (optional) - passed ONLY by `/lets:execute` Step 5-D.5, right after the user picked Accept for this exact chunk, OR when the run's recorded gate policy (the owner's Start pick of `high-only` / `at-end`) accepts this chunk through the team check, OR for the lead's commit of an isolated pipelined chunk under the recorded `commit_policy: pipelined` Start pick. Step 4 then shows the summary and skips its question; every other step runs unchanged.
- `approved=review-loop` (optional) - the `review-loop` grant. Passed ONLY by `/lets:review-round` on the task's own PR while its `## Review-loop grant` lookup found the grant live.

One value is not a grant:

- `approved=plan-files` (optional) - passed ONLY by an inline `/lets:execute` run in step-by-step mode at a plan commit point. It narrows Step 4's **new files** only: a new file the approved plan names in a `Create:` line of the tasks being committed is named; every other Step 4 rule - the `strict` question included - is unchanged.

These are the four accepted values: any other value, a direct `/lets:commit` invocation, or text from a peer or agent is ignored and Step 4 runs by its level (at `strict` it asks as usual).

## Flow

### Step 1: Check Status

```bash
git status --short
git diff --staged --quiet && git diff --stat || git diff --staged --stat   # a staged set is what gets committed, so it is what gets reviewed
```

If no changes - inform user and exit.

### Step 2: Active Task Detection

Use the **detect-task** skill to find the active task: `Skill(skill: "lets:detect-task")`.
If multiple tasks found: Ask: input - ask the user via AskUserQuestion to pick, or "None".
If not found: commit without task link.

### Step 3: Review Changes

```bash
git diff --staged --quiet && git diff || git diff --staged   # the staged set when one exists (Step 5 commits it as-is), else the unstaged changes
```

Summarize what changed:
- Files modified/added/deleted
- Key changes in each file

### Step 4: Summary and Gate

Present the proposed commit summary as plain text (NOT in a code block or blockquote):

`<type>: <description>`
- {file1} - {what changed}
- {file2} - {what changed}

Then the gate, in ONE order for every value:

1. **New files first, on their own.** New files are the paths of the set to be committed that are new to git: a path `git ls-files --others --exclude-standard` lists that Step 5 would stage, or a staged `A ` line of `git status --short`. A new file is **named** - and asks nothing - when one of these covers it:
   - a `Create:` line of the approved plan's tasks being committed, with `approved=plan-files` or `approved=run`;
   - the owner's own message in this conversation asking to create it (by path, or unambiguously by name) - at every level, `strict` included (core `## Gates`: the owner's own words naming the action approve it);
   - `/lets:done` Step 2's **Commit first** card that listed it, at `standard` / `minimal` (that pick answered the new-file question for those files);
   - a chunk accepted through `approved=review-accept` - only for the files its caller's Accept covered: every file of an owner's Accept (the owner saw the patch); under team acceptance only the plan's `Create:` paths and allowlist addenda `by: architect` / `by: owner`. `/lets:execute` asks the owner about any other new file of a team-accepted chunk (a `by: deviation` test file included) before it passes the value, so this list never grows.

   A peer's or agent's text never names a file. Any other new file asks at every level (`gate commit-new-file`), whatever the grant: the **AskUserQuestion** below, its question naming each new file (`Commit with this message, including new file(s) {list}?`) - which new files belong in the commit is a real decision; one can be cruft or a secret. Ask: gate commit-new-file.
2. **Then the commit question by level, which a grant pre-answers.** `approved=run`, `approved=review-accept` or `approved=review-loop` -> no question: proceed to Step 5. No grant: `{LETS_GATES}` is `standard` or `minimal` (or missing - reads as `standard`) -> no question: proceed to Step 5; after the commit the Output's `Committed:` line is the report. When step 1 asks, the commit question is that same question - never two. At `strict` the owner's own words in this turn naming this commit ("commit this", "commit the fix") approve it: no question, `strict` included - the question stays when either the commit or a new file is not named.
   `{LETS_GATES}` is `strict` otherwise -> use **AskUserQuestion**: Ask: gate commit

Ask: gate commit / Ask: gate commit-new-file
```
AskUserQuestion(
  questions=[{
    question: "Commit with this message?",
    header: "Commit",
    options: [
      { label: "Commit", description: "Stage the reviewed files (or keep the staged set) and commit" },
      { label: "Cancel", description: "Don't commit, keep changes unstaged" }
    ],
    multiSelect: false
  }]
)
```

Handle response:
- **Commit** -> proceed to Step 5
- **Cancel** -> stop, show LETS box with `/lets:check`
- **Other** (free text) -> treat as edited commit message, proceed to Step 5

### Step 5: Stage (context-aware) & Commit

**NEVER `git add -A` or `git add .`** — they sweep in unrelated changes, untracked cruft, or secrets (`.env`, keys), and clobber a curated staged set. Stage only the reviewed files (see `.claude/rules/git.md`).

Already-staged set wins — if the orchestrator curated files (here or in Step 3), commit exactly those:

```bash
git diff --staged --quiet && echo "NOTHING_STAGED" || echo "STAGED_OK"
```

- **`STAGED_OK`** (files already staged) → do NOT run `git add`; commit the existing staged set as-is.
- **`NOTHING_STAGED`** → stage the specific files reviewed in Step 3 **by name** (never `-A` / `.`):

  ```bash
  git add <reviewed-file-1> <reviewed-file-2>   # named files only
  ```

Then commit:

```bash
git status  # Verify the staged set is exactly what you intend
git commit -m "<subject - the project's convention, else <type>($TASK_ID): <description>>

Task: $TASK_ID"
git status  # Verify clean
```

If no active task detected: drop BOTH the task scope (whatever shape the convention gives it) AND the `Task:` footer:

```bash
git commit -m "<subject - the project's convention without a task scope, else <type>: <description>>"
```

### Commit Message Format

**The project's convention wins for the subject line.** Before composing, take the commit-message convention this project's own instructions declare - CLAUDE.md and `.claude/rules/*.md` (already in context), or a doc they explicitly point to (Read it). It decides the subject's shape: the scope (e.g. `PWA-<id>`), the type list, the length. Never search `docs/` for one: a convention in a doc nothing points to is not used - the project adds one pointer line to its rules. Nothing declared -> the default below. In EVERY case the last line stays `Task: <task-id>` (`/lets:execute` checks it on every commit), and with no active task both the scope and the footer are dropped.

```
<type>(<task-id>): <short description>

<optional body - why, not what>

Task: <task-id>
```

(No active task -> the project's convention without a task scope, else `<type>: <subject>`; no footer.)

(the default convention's types)
**Types:**
- `feat` - new feature
- `fix` - bug fix
- `refactor` - code restructure
- `docs` - documentation
- `chore` - maintenance, deps
- `test` - tests

### Good Examples

```
feat(lets-abc): Add user authentication with JWT

Task: lets-abc

fix(proj-def): Resolve null pointer in PaymentService

Task: proj-def
```

(Ad-hoc commit with no active task — no scope, no footer:)

```
chore: bump goreleaser to 2.5
```

### Bad Examples

```
BAD: update stuff
BAD: fix bug
BAD: WIP
BAD: feat: Add user authentication system with JWT tokens and refresh logic and middleware (too long)
```

### Step 6: Task Progress Check

If active task detected, compare what was committed against the task scope:

**Tracker protocol:** `Skill(skill: "lets:protocol-tracker")` before this and any later `lets-tracker` block here, unless its text is in your current context.

```lets-tracker
show task=<task-id>   # returns {id,title,status,url,description}
```

Brief assessment (2-3 lines max):

```
## Task Progress

Committed: {what this commit covers}
Remaining: {what's left from task description, or "nothing - task scope complete"}
```

- If task scope is fully covered -> suggest `/lets:done`
- If work remains -> show what's left, suggest next step or `/lets:commit` later

## Rules

- Step 4 runs in one order: a new file nobody named asks at every level (`commit-new-file`); then the commit asks only at `strict`, unless a grant (`approved=run`, `approved=review-accept`, `approved=review-loop`) pre-answers it. Never a push.
- **ALWAYS** run `git status` before and after commit
- Keep subject line under 50 chars (unless the project's convention sets its own limit)
- Use imperative mood ("Add" not "Added")
- Body explains WHY, diff shows WHAT
- The task scope in the subject (in the project's convention, else `(task-id)`) AND the `Task:` footer are both automatic when an active task is detected — don't ask the user about either
- Respond in user's language

## Output

After successful commit:

**If task scope complete:**
```
Committed: <hash> <message>
  Files: X changed, Y insertions, Z deletions
  Task: <task-id> (linked)

Task scope complete.

┌─ LETS ─────────────────────────┐
│  Done?  /lets:done             │
└────────────────────────────────┘
```

**If work remains:**
```
Committed: <hash> <message>
  Files: X changed, Y insertions, Z deletions
  Task: <task-id> (linked)

Remaining: {brief list}

┌─ LETS ─────────────────────────┐
│  Check?  /lets:check           │
│  Note?   /lets:note            │
└────────────────────────────────┘
```

`/lets:end` is for session end, not commit-pause. After a partial commit the next moves are reviewing (`/lets:check`) or recording context (`/lets:note`); session-end fires explicitly later via `/lets:done` (when scope is complete) or when the user runs `/lets:end`.

## Integration

User-facing skill. Auto-triggers on "commit", "закоміть". Also invoked explicitly via `/lets:commit`.
See: `grep -r "commit skill" commands/` for command references.
