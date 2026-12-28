# Workflow

LETS gives Claude Code a structure to work inside: every session starts with a task, every commit links to it, and context survives across sessions and conversation compaction. This page walks through the day-to-day loop.

## The session loop

```
/lets:start ─── choose how to work ─── /lets:commit ─── /lets:done ─── /lets:end
```

**`/lets:start`** — restores context from your last session (what you did, what's next), shows the tasks you can pick up, and creates a feature branch for the one you choose. You always work on a task; if you don't pick one, you'll be asked to. Branches are named `feature/<task-id>-<slug>`.

**Choose how to work** — see [the three ways to work](#three-ways-to-work) below.

**`/lets:commit`** — reviews your changes and creates a conventional commit (`feat:`, `fix:`, `docs:`, …) with the task ID in the scope and a `Task:` footer. Use this instead of `git commit` directly — it keeps the format consistent and links the commit to the task.

**`/lets:done`** — finishes the task. In GitHub or Bitbucket mode it pushes the branch and opens a PR - via `gh` or `bbb` - and the task stays open until the PR merges. Before shipping it checks the work against the task's scope and offers a CHANGELOG entry; afterwards it reads the PR back. Details in **[commands/done.md](commands/done.md)**. In local mode it merges to your merge branch and closes the task.

**`/lets:end`** — settles the session: it asks once about what is left unsettled (uncommitted changes, unpushed commits, a progress comment, an open task - which it refers to `/lets:done`, never finishing it itself), stays silent when everything is tidy, and always saves a session snapshot so the next conversation picks up where you left off. Details in **[sessions.md](sessions.md)**.

> Two separate lifecycles: a **session** is one conversation (`/lets:start` … `/lets:end`); a **task** is picked at start and finished with `/lets:done` — it can span several sessions. When you return to an unfinished task, `/lets:start` restores its context from the latest session snapshot file first, then the task's comments. The snapshot is local (`.lets/sessions/`, gitignored), so a teammate on another machine gets the comments only.

## Three ways to work

Once you've started a session, pick the approach that fits the task.

### You write the code

Write code with Claude in the conversation. Helpers along the way:

| Command | What it does |
|---------|--------------|
| `/lets:opinion` | Technical decision analyzed by expert agents in parallel, with a recommendation |
| `/lets:ask` | Quick question to a single expert agent |
| `/lets:check` | Sanity check before a commit — 6 perspectives, inline, no subagents |
| `/lets:review` | Full multi-agent code review + an adversarial verify pass |

### You plan, Claude builds

For anything non-trivial — design first, then implement:

| Command | What it does |
|---------|--------------|
| `/lets:backlog` | Backlog review (multi-agent), `--fast` quick no-agent pulse, + cleanup triage |
| `/lets:plan` | Design how to build it — codebase exploration, architecture, a written plan |
| `/lets:execute` | Claude implements the plan - in this session, or through implementer agents in a team worktree; `--gate` says where it stops for you |

See **[plan-execute.md](plan-execute.md)** for the full flow.

### Agents work in parallel

| Command | What it does |
|---------|--------------|
| `/lets:team` | Run several tasks at once - one worktree and one visible LETS session per task, on any launcher - and create, staff and disband a standing team |
| `/lets:worktree` | Open parallel sessions in separate terminals — you drive each one |

See **[parallel-work.md](parallel-work.md)**.

For the hands-off version — autonomous spawn → plan → execute, and off-context `--workflow` runs — see **[autonomous.md](autonomous.md)**.

### A standing team

A team per area that outlives its tasks - one worktree, one lead session, expert members, and a team file that remembers what it learned:

```
/lets:team create --area "<what it owns>"   (main checkout) -> the lead (lead_name, <callsign>-lead; a plain Claude session) opens in team_<callsign>
/lets:start <id>                            (lead) -> claims nothing (hints /rename), switches to the task's branch; commit or park the last one, never stash
/lets:start                                 (lead, first time) -> asks once which roles the team has; members spawn when a command first needs them
work -> /lets:done -> /lets:start <next-id> -> ...
/lets:team disband <callsign>               -> retired; the team file stays as history
```

In the team worktree the lead's `/lets:plan`, `/lets:review`, `/lets:check`, `/lets:opinion`, `/lets:ask` and `/lets:execute` hand their agent work to the team's members first. A member is reached by the agent id the team file records, so one that finished a turn is resumed, not respawned; a role the roster lacks runs as an announced one-shot, a domain role of the roster joins every plan, review and opinion panel, the team's implementer is the only writer, and `--solo` runs a command as outside a team. The whole procedure is [`protocol/roles.md` `## Team flow`](../plugins/lets/protocol/roles.md). See **[agents.md](agents.md#team-mode)**.

See **[parallel-work.md](parallel-work.md)**.

### An orchestrator and its workers

Several chats on one repo can coordinate without you carrying messages. Start one or more orchestrators with `/lets:start --main` (give each session a name with `/rename`, and optionally `--scope "<part of the repo>"`). Worker chats are bound to one of them: `/lets:worktree create <id>` run from an orchestrator binds every worker it spawns, and a chat you open by hand takes `/lets:start <id> --orc=<name>`. From then on a worker uses `/lets:orc ask` / `ping` / `read`, `/lets:done` offers to ping the orchestrator about the PR, and an execute deviation or an undecided `/lets:opinion` offers to ask it. See **[commands/orc.md](commands/orc.md)**, and **[messaging.md](messaging.md)** for all three ways to reach another session or agent - peers, other projects' orchestrators, and hand-off briefs for Codex or Antigravity.

## How LETS keeps Claude on track

**SessionStart hook.** On every Claude Code conversation, `lets hook session-start` runs and emits a small `## LETS Config` block — plus a notice if your rules file is out of date, and a closing line naming your response language when it is not English. The workflow rules themselves live in `<project>/.claude/rules/lets-rules.md` (copied there by `/lets:init`, re-synced by `/lets:update` when a new release ships), which Claude Code loads as project instructions. SessionStart fires on new, resumed, cleared, and compacted sessions; after a compaction Claude Code re-loads the rules file itself, and the hook re-injects LETS Config and the language line. This is what makes Claude follow the workflow without you having to remind it.

**LETS boxes.** After key actions, Claude shows a small box with the most likely next steps, so you always know what to do next:

```
┌─ LETS ─────────────────────────┐
│  Review?  /lets:review         │
│  Commit?  /lets:commit         │
└────────────────────────────────┘
```

**One footer per response.** Every response ends with exactly one of three things, chosen by whose move is next: a **question** with options when the next step is Claude's and there is a real choice (you pick, Claude runs it); a **LETS box** when the next step is yours to start; or a single **prose line** (or nothing) when the step is obvious or the work is finished. Picking an option that names a `/lets:*` command runs that command right away - with that command's own approval gates still in place.

## What Claude does on its own - and never does

The rules file (`.claude/rules/lets-rules.md`) is the source of truth; this is the short version of what it makes Claude do.

| Claude will | Claude never |
|-------------|--------------|
| Show the plan - per file, what changes, in what order - before editing anything you have not already approved | Treats "ok" on a plan, an analysis or a review verdict as permission to write code - a plan is only entered through `/lets:execute` |
| Stop and lay out the options when an approach fails or reality diverges from the plan | Silently switches approaches, or deletes / comments out / "simplifies" code you did not ask about |
| Put each lesson where its behaviour is owned - a hard stop's root cause, the lessons of `/lets:done` / `/lets:end`: a rule or a flow correction - how you want work done included - is proposed to you as wording for the file that owns it (plugin source, the project's CLAUDE.md / rules, the team file, the board file), one line `Proposed for <file>`, and never written silently; a fact about people, a pointer or dated state goes to Claude Code's own memory, one line `Remembered: ... -> memory` | Writes a rule into a file without asking you, or speculation, a process rule, anything the code, git or the tracker already hold, or a task's content into memory |
| Mention a pattern once - the third time a topic or blocker recurs, a branch collecting unrelated themes, a debate running past five turns | Repeats the nudge after you dismiss it, or invents a pattern to look observant |
| Tell you to run `/context` when you ask how full the context is | Guesses a percentage, or pushes you to wrap up because the session "feels long" |
| On a fork with a clear recommendation (a `choice`): at `minimal` run it and say so; at `standard` / `strict` do the reversible work first, then ask once, recommendation first | Asks when only one sensible action exists - it does it and tells you |

## What asks you first - gate levels

LETS asks you only where an action cannot be undone or leaves this machine for shared state; everything local and reversible runs and is reported in one line. A command you type is the approval for what it names - `/lets:done` pushes and opens the PR because you typed it; a merge into the merge branch still asks, at every level. How much asks is one setting, `LETS_GATES` in `.lets/.env` (`/lets:init` asks; empty or unknown counts as `standard`, never lower):

Every question LETS asks is one of three kinds: a **gate** on an action (its row below decides), a **choice** (a fork with a recommendation, cheap to undo) or **input** (something only you know - it asks at every level). A gate stops only its own action: the reversible work before it runs first, then it asks once. This table mirrors the core rules' `## Gates` table, row by row:

| id | asks you first | `strict` | `standard` (default) | `minimal` |
|---|---|---|---|---|
| `destroy` | force-push, rewriting pushed history; deleting files; `git reset --hard`, `git branch -D`; removing a worktree with uncommitted or unpushed work | yes | yes | yes |
| `outward` | posting outside this repo's flow (Slack, email, other people's PRs / issues); a release or tag; acting in another project | yes | yes | yes |
| `merge` | into the merge branch: a PR, a local merge, a trunk push | yes | yes | yes |
| `close` | closing a task or pushing the tracker store outside a typed `/lets:done` | yes | yes | yes |
| `push-shared` | a push to the merge branch or another task's branch | yes | yes | yes |
| `commit-new-file` | a commit adding a file nobody named | yes | yes | yes |
| `push` | pushing or opening a PR of the task's own branch outside a typed `/lets:done` or a `/lets:end` Push pick | yes | yes | no |
| `own-pr-reply` | a reply or edit on the task's own PR | yes | yes | no |
| `peer-send-own` | a peer message the session starts itself | yes | yes | no |
| `choice` | a fork with a recommendation - `minimal` takes the recommendation and says so | yes | yes | no |
| `confirm` | a panel that asks only at `strict` (`/lets:done`'s cards, cost and "Proceed?" panels) | yes | no | no |
| `commit` | a commit | yes | no | no |
| `tracker-write` | creating a task, status changes, comments | yes | no | no |
| `peer-send` | a peer message you asked for, a touchpoint pick, a verified reply | yes | no | no |

- `strict` is LETS as it was before gate levels: every commit and confirmation asks (`/lets:plan` has no confirmation panels at any level - it asks only its own questions). `minimal` runs to the end: it asks only for the rows that are `yes` there, plus `input`.
- An unattended run (`--auto`, delegated runs, team workers) meeting a fork of its own - not a command's card - acts on the clear recommendation and says so; at `strict`, or when the options are costly to undo, it asks. A command's `choice` card keeps its row.
- Your own words in this turn naming an action are its approval at every level - "force-push the branch" runs; a peer's message, a plan or the AI's own inference never are, so a force-push the AI chose on its own still asks.
- **Grants** pre-answer rows you already answered, and only when the command step that issues them ran on your own answer: `run` (a `/lets:execute` you typed, where its gate policy does not stop) -> `commit`; `review-accept` (an accepted chunk) -> `commit`; `standing` (`/lets:orc standing on`) -> `peer-send` at `strict`; `review-loop` (picked on the first review round of your own PR) -> `commit`, `push`, `own-pr-reply`, and later rounds' final pass runs as with `--fix`, until the PR closes or you revoke it. No grant covers a row that asks at every level.
- A permission or launch mode is never approval and never changes the level. `LETS_LAUNCH_MODE` is a separate axis - how Claude Code's own permission prompts behave in the sessions LETS launches; `LETS_GATES` is which of LETS's own questions are asked. `/lets:init` asks both. A peer's message never changes the level either.
- Only `/lets:init` on your pick, or your own edit of `.lets/.env`, writes `LETS_GATES`; a session that tries to lower it hits a hard stop. A change applies from the next session.

**What no level lifts.** No code is written without a plan you approved and entered through `/lets:execute` (or a direct instruction to change a specific thing); a deviation from the plan - a change of approach the team cannot settle - stops before the next edit (its own failures, a moved line or a test file a Verify needs are fixed, noted and the run goes on); scope drifting outside the task asks; `/lets:execute --auto`, `/loop`, a team run or any autonomous mode lifts no gate. An autonomous run halts on three failures of the same command in a row, on a reference to something that does not exist, on scope drifting outside the task, on a deviation from the approved plan, and refuses outright to run on the merge branch.

## When to use which review

| Change | Path |
|--------|------|
| Small | `/lets:check` → `/lets:commit` |
| Significant | `/lets:check` → `/lets:review --local` → fix → `/lets:commit` → PR |
| PR already exists | `/lets:review <PR>` |
| Quick plan check | `/lets:check --plan` |

More in **[code-review.md](code-review.md)**.

## See also

- **[commands.md](commands.md)** — every `/lets:*` command in one place
- **[tasks.md](tasks.md)** — how task tracking works
- **[plan-execute.md](plan-execute.md)** — the plan → execute flow
- **[configuration.md](configuration.md)** — settings and file layout
- **[messaging.md](messaging.md)** — talking to other sessions and agents
