# Plan → Execute

For anything bigger than a quick fix, LETS splits the work in two: **`/lets:plan`** works out *how* to build it, **`/lets:execute`** builds it — after one approval, at the pace you pick. You get a design you've reviewed before any code is written, and an implementation that doesn't surprise you.

> `/lets:start` sizes the task for you: for a medium or large one it offers `/lets:plan`, `/lets:plan --fast`, `/lets:plan-workflow` (PREVIEW) or working directly.
>
> Rule of thumb: quick fix → just do it. Medium task (a few hours) → `/lets:plan` then `/lets:execute`. Large task → `/lets:plan`, and break it into subtasks.

## `/lets:plan` — design the change

`/lets:plan` runs in stages:

1. **Read.** The code the change touches is mapped first — existing patterns, integration points, what's already there. Claude reads it itself and sends explorer agents only when the area is large enough to split; it says which in one line.
2. **Ask.** You get one numbered message with everything only you can answer and every real fork — options that differ in behavior, cost, risk or reversibility — each with a recommendation. "ok" takes them all. Nothing to ask means no stop: the plan lists what it assumed.
3. **Design.** One approach, by an architect agent when the work is not small. Options that were dropped get a line each with the reason; you never see alternatives invented to fill a list.
4. **Check.** Experts try to break the design before the plan is written: always the skeptic, the pragmatist on larger work, and security, database, qa and others by what the change touches. Claude picks them and names them. Defects are fixed in the design; a new fork comes back to you as a question.
5. **A written plan.** The result is saved to `.lets/plans/` — a step-by-step implementation plan you can read, edit, and hand to `/lets:execute`. Every plan opens with a STOP banner: approving the plan (or a plan review) approves the document, never the code — `/lets:execute` is the only way into implementation, and Claude will not start it on its own.

Independent tasks are cut into groups (`### Groups` in the plan), so `/lets:execute` can see what may run in parallel.

### `--fast` — skip the agents

`/lets:plan --fast` is the same flow without temporary agents: Claude reads, designs and checks the design itself, in the conversation. In a standing team's worktree the team's members still take part. When no skeptic read the design, the result says so first — run `/lets:check --plan` or `/lets:review --plan` on it.

Not to be confused with `/lets:plan-workflow --fast` — THAT keeps the off-context workflow but runs it lean (~7 agents).

### `--ask-orc` — questions to the orchestrator first

The questions come to your chat, in a team or a worker session too. With `--ask-orc` (or "ask the orchestrator" in your words) the same numbered message goes to the orchestrator session first. It answers from the task, the docs and recorded decisions, and names the source; what only you can decide comes back to you. The plan marks who answered each point, and the result lists the orchestrator's answers before you type `/lets:execute`. With no live orchestrator the questions simply come to you.

### `--idea` — capture the wish first

When it is too early to design anything, `/lets:plan --idea` writes a concept document instead of a plan: the problem, what exists today, the behaviour you want, what triggers it, constraints, open questions, and who takes it over. It asks about the wish, not the code, and never explores the codebase. The file lands in `.lets/plans/` as `…-<task-id>-idea.md` with an "IDEA BANK ENTRY - NOT A PLAN" header: `/lets:execute` refuses it, `/lets:check --plan` reviews it with concept lenses, and running `/lets:plan` on the same task later picks it up as input. `--fast`, `--solo` and `--ask-orc` do nothing together with `--idea`.

## `/lets:execute` — build it

`/lets:execute` loads the plan from `/lets:plan` and implements it - in this session, or by handing its commit-point chunks to implementer agents you review and correct. Typing `/lets:execute` is your approval: it asks no mode or start question, prints what it is going to do and starts. It still asks when something is unclear: the plan no longer fits the code, or the tree holds changes that are not the run's. Two choices shape a run, and both have a default.

**Who writes the code:**

| Writer | Flag | Default | What happens |
|--------|------|---------|--------------|
| This session | `--solo` | outside a team worktree | Claude runs every task here and commits at the plan's commit points, or after your Accept where `--gate` stops |
| Implementer agents | `--implementers` | in a standing team's worktree | A main implementer works through the chunks (without waiting for reviews unless the gate is `per-commit`), independent groups of chunks run beside it in isolated worktrees, and every chunk is checked |

**Where it stops for you:** `--gate`, the same for both writers (the table below). Everything else runs to the end. `--tests-at-end` leaves the tests to the end. In a team worktree the team's own implementer writes ([`protocol/roles.md` `## Team flow`](../plugins/lets/protocol/roles.md)); `--solo` makes the lead's session write there, and does not start while an implementer is still working in that tree; over an unfinished implementer run it stops too: finish that run with `/lets:execute`, or say "discard the run" - you see what is still open in it, and only its record is deleted. When the team's implementer is busy or you dismissed it, the run stops before Start and says so. `/lets:execute <task-id>` or `<plan-path>` picks the plan explicitly, and `--status` shows where the current plan stands.

The autonomous pipeline starts the same run unattended, see [autonomous.md](autonomous.md).

If reality diverges from the plan's approach mid-run — a tool behaving differently than assumed, a step that can't be done as written — Claude stops and asks instead of quietly re-planning in place (under `--auto` that is a hard stop). Use `/lets:commit` at natural commit points along the way.

### Delegated runs - review and correct

With **Implementers**, this session stops writing code and starts reviewing it. First you see how the plan splits: every task is either done here (steps that write no files, such as checks) or part of a *chunk* - the tasks up to the next commit point. The split is checked before anything starts: every path a task's steps touch must be in its `**Files:**` (a missing one refuses delegation, because the agent would have to step outside its allowlist), and a removed symbol still used later, a stale `file:line` anchor or a Verify path that does not exist shows as a warning. Each chunk carries a **Risk** - `high` when any of its tasks says `**Risk:** high` or its commit task says nothing (missing = high), else `low` - and the project's cheap per-chunk checks go into every brief.

**One persistent implementer per group.** The main group has one implementer (`impl-<RUN>`, or the team's own): it gets each next chunk as a new brief file, keeping everything it already knows. It runs on Sonnet unless the team's roster or your own words name another model; the launch plan prints which. Where `--gate` stops, you see the real diff under that agent's name and choose: accept it, send a correction (the same agent continues), or stop; elsewhere the team check does. Stopping an agent while it works ends it: the chunk then goes to a fresh agent that gets the brief and every correction so far, but not the first agent's memory. An agent's report is its claim and the diff is the fact: a plan step that leaves no trace in the diff or in a Verify output cannot be checked in review, so write delegated plans whose every step shows in one of them. Every implementer and member writes its report to a file the lead reads in full; a missing report is a loud gap, never an empty result. A delegated run starts only on a clean working tree, and an interrupted run resumes from its record the next time you run `/lets:execute`.

**The team check.** Before any gate, every clean report is checked: an explorer compares the patch with the brief (every step done, nothing beyond it, chunk-check output present and passing) on every chunk, and a skeptic tries to refute it when Risk is high or missing. In a standing team's worktree the team's own explorer and skeptic do it - a `Risk: low` chunk asks the explorer alone, so no skeptic is spawned for it - and on a `Risk: high` chunk a domain role of the roster whose area the chunk touches (a Dockerfile -> devops, an auth path -> security) checks it beside the skeptic; its verdict counts like the skeptic's. Otherwise the run spawns its own.

**The launch plan and the gate policy.** At the start `/lets:execute` prints how it runs THIS plan - how many implementers and which chunks each owns, which run isolated, the order chunks land in, whether to pipeline, and the gate policy - each with a one-line reason. It does not wait for an answer: say what you want in the message that types the command, or while it runs, and it applies to the chunks not sent yet. The **gate policy** decides where you stop. Its default follows `LETS_GATES`: `per-commit` at `strict`, `at-end` at `standard` / `minimal`; `--gate` overrides it:

| Policy | Flag | You stop | Who accepts a chunk |
|---|---|---|---|
| `per-commit` (default at `strict`) | `--gate per-commit` | at every chunk (your Review gate) | you |
| `high-only` | `--gate high-only` | at every Risk-high chunk | you on Risk high, the team check on Risk low |
| `at-end` (default at `standard` / `minimal`) | `--gate at-end` | at no chunk | the team check |

In every policy the explorer check always runs, the skeptic runs on Risk high, and a deviation, a blocked report, a failed tree check or a hard stop comes to you at once. The command you typed is your approval for the commits made without a gate; the record says, per chunk, who accepted and who committed. With `--solo` the same policies hold, but no agent checks the chunks. Every run ends in a printed **final summary** - status, head, commits with their verdicts, deviations, final checks, open points. Nothing is pushed. Ask for a change in words: it is added to the plan as a task of its own (`### Task F1`), and the writer that finished the run makes it - or the other one, with `--solo` or `--implementers`.

**Stop and resume.** A Stop discards nothing. In an implementer run `/lets:execute` reopens the same review; in a run of this session the diff stays uncommitted and `/lets:execute --solo` reopens it, whatever `--gate` you type then. On a resumed implementer run a typed `--gate` applies to the chunks not accepted yet. A task marked `[DONE]` in the plan is committed and never runs again; the run keeps its other marks there too (`Stopped for review`, `Deferred:`, `Final checks: settled on`).

**Parallel groups** (automatic where the plan allows it). The run splits the chunks into groups: chunks that share a file, build on each other, or whose tests cannot run at the same time stay together ("file-disjoint is not independence"). The main group runs in your tree; at most two more groups run beside it. A plan that does not split runs with one implementer and says so; ask for one implementer in words to turn this off. Landing needs git 2.45 or newer; with an older git the run uses one implementer and says so. Each extra group's implementer runs in its own harness-isolated worktree, switched to the task branch's HEAD once at spawn, and commits its chunk there. Each finished chunk lands in your tree through `lets integrate`, between two chunks of the main implementer: its commits are cherry-picked in a temporary worktree and applied here as ONE staged patch, verified against the picked tree - never a merge, never `reset --hard`; a conflict leaves your tree untouched and goes to the gate. A rejected, still uncommitted patch is taken back out with `lets integrate --revert`. At the end the extra groups' worktrees and branches are kept, and the summary names the commands that remove them.

**Pipelined** (automatic under `at-end` and `high-only`; a run started under `per-commit` never pipelines). The implementer commits each chunk locally and starts the next one before the previous is accepted. One thing waits: a chunk that builds on a Risk-high chunk starts only after that chunk's check is clean. Review reads each commit by its sha, and a correction waits until the implementer is free and comes back as a new commit with its own message under your commit convention. The command you typed is your approval for those local commits; nothing rewrites history afterwards.

Project-wide checks (full lint, the full suite, static analysis) run once on the final head, after the last task or chunk - never per chunk; the project's own rules on when checks run win. An implementer writes the whole chunk, then runs its tests once, and repeats only what failed. With `--tests-at-end` (or when you ask for it in words) no chunk runs tests: they run together on the final head (again after a fix), and the reports say "tests deferred", never "passed".

When a delegated run stops for you - a deviation, a gate, the final summary, or the same cause coming back after a correction - it sends one notification through `LETS_LAUNCHER`, so a run in another tab does not wait unnoticed. A run in this session does the same.

Nothing in a delegated run pushes, opens a PR or touches the tracker - that stays `/lets:done`'s job.

## The full loop

```
/lets:start ─── /lets:plan ─── (review the plan) ─── /lets:execute ─── /lets:commit ─── /lets:done ─── /lets:end
```

If you want to check a plan before executing it, `/lets:check --plan` is a fast inline pass; `/lets:review --plan` is the full multi-agent version, with agents selected from signals in the plan content.

## See also

- **[workflow.md](workflow.md)** — where plan → execute fits in the day-to-day loop
- **[parallel-work.md](parallel-work.md)** — `/lets:team run` gives each of several tasks its own session running this flow
- **[code-review.md](code-review.md)** — reviewing a plan with `--plan`
- **[commands.md](commands.md)** — `/lets:plan`, `/lets:execute` flags
