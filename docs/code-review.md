# Code review

LETS has three levels of review, separated by who does the looking - the orchestrator alone (the Claude session you are talking to), a band of expert agents, or a full PR lifecycle.

| Need | Command | Who reviews | What happens |
|------|---------|-------------|--------------|
| Quick pre-commit check | `/lets:check` | The orchestrator, inline | 6-lens review: bugs, security, performance, quality, project conventions, docs. No subagents. |
| Full code review | `/lets:review` | Expert subagents, then a verify pass | Dynamic agent selection — only the experts relevant to your changes — and every finding refuted before it is reported. |
| Full PR lifecycle (GitHub) | `/lets:github-pr <PR>` | Review's agents, then you | Analyze, discuss, post inline comments, follow up on fixes, approve. |

Both `/lets:check` and `/lets:review` accept the same targets: working tree (default), staged changes, last commit, the full branch vs the merge branch (`--branch` — three-dot diff against `origin/<merge-branch>`, or the local merge branch when there is no origin copy - the same shape GitHub renders for a PR), a PR, a specific file (`--file <path>`), or a plan (`--plan`).

**Rule of thumb:** small change → `/lets:check` → commit. Significant change → `/lets:check` → `/lets:review --local` → fix → commit → PR. Multi-commit branch heading for a push → add `/lets:review --branch` for a final PR-equivalent pass before pushing. PR already open → `/lets:review <PR>`, or the full `/lets:github-pr` lifecycle.

## `/lets:check` — quick sanity check

An inline pass before you commit, done by the orchestrator itself. Six perspectives — bugs, security, performance, quality, project conventions, docs — no subagents. It's the lighter version of `/lets:review`, with the same target flags. Run it before any commit, or as a first pass on a PR.

## `/lets:review` — full code review

A deep multi-agent review. The command analyzes what actually changed and brings in only the relevant experts — the security agent for auth code, the database agent for migrations, the architect for structural changes. A pure docs update gets docs + compliance and skips the rest; a full-stack feature can pull in up to 12 agents, each focused on its domain.

Findings come back tiered:

- `[BLOCKER]` — must fix
- `[SUGGESTION]` — should fix
- `[NIT]` — nice to have

Agents are tuned to skip the obvious and focus on what matters — the goal is signal, not a wall of nitpicks.

For plan reviews (`/lets:review --plan`), agents are selected from signals in the plan content (mentions of migrations, API endpoints, Docker configs, …).

See **[agents.md](agents.md)** for the agent roster and how selection works.

### The verify pass

Before anything is reported, every `[BLOCKER]` and `[SUGGESTION]` goes to `skeptic` agents whose only job is to refute it against the real code. The drop rule is deliberately asymmetric, so a real bug is hard to lose:

| Finding | What the skeptics say | Result |
|---------|-----------------------|--------|
| `[SUGGESTION]` | a simple majority says "not real" | dropped |
| `[BLOCKER]` | all say "not real", or a majority at high confidence | dropped |
| `[BLOCKER]` | a simple majority says "not real" | downgraded to `[SUGGESTION]` |
| `[BLOCKER]` | confirmed, or split | stays a `[BLOCKER]` |

In the standard mode the pass checks every `[BLOCKER]` plus the top 5 `[SUGGESTION]`s (with more than ten findings the orchestrator re-checks them inline instead of spawning an agent per finding), and says so when the cap cut verification short. A finding the skeptics could not verify is kept and flagged, never treated as clean. The report shows how many findings the pass refuted.

`--workflow` runs the same fan-out and the same verify pass off-context in a Dynamic Workflow - same verified findings, only the intermediate agent output stays out of your conversation (and the cap is not needed there). See **[autonomous.md](autonomous.md)**.

### Every finding carries a remedy at the right place

`/lets:check` and `/lets:review` hold every finding to the same REMEDY QUALITY rule: separate the symptom from its root cause, and propose the fix at the component that owns the behavior - not a workaround in whichever consumer happened to notice.

### The reviewers know what you were building

Both `/lets:check` and `/lets:review` build one SCOPE block for the task - the ask, the plan's Non-Goals, the limits you stated, the working mode - and put it in front of every reviewer, with a detail file (the full description, the comments and the task's newest earlier review rounds - none when the spec is a file you pass) they Read before calling something unrequested; the ask in the block is a summary, so agents read the file most of the time, not always. They put that ask - the plan's Goal when a plan exists, else the task description, plus newer comments - in front of the reviewers — the expert agents for `/lets:review`, the inline pass for `/lets:check`. Without it a reviewer sees code that nothing calls yet and confidently reports it as dead — when the wiring may simply be the next PR. Work the spec describes is planned work, not scope creep. When no spec can be resolved the review still runs and says so on any scope finding — but it does **not** downgrade that finding. A missing spec is missing information about intent, not evidence that the code is fine, so the severity stays whatever the reviewer judges it to be. That matters most if you work without a task tracker at all: your reviews are exactly as sharp as everyone else's.

**`/lets:review` asks where it is.** Once, before the agents start, in the same prompt as the PR-branch question — so it's one interruption, not two. The options name what it actually found rather than asking you to type a path: your task by id and title, the newest plan file of this task (of this branch, when no task is known), or **no spec**. "Other" takes a task id or any path you like.

"No spec" is a real answer, not a failure — pick it and the review runs with no spec block and no caveat about running without one. That's for projects that genuinely don't keep specs; being reminded on every single review would be noise. A lookup that *failed* is different: there the review says so, because something may exist that it couldn't read.

`--spec <path>`, `--spec none` or `--spec <task-id>` answers it up front and skips the question — useful when your specs always live in the same place. It's also how `/lets:check` gets the same control: check never asks, because you fire it repeatedly while writing code; review asks, because it's the considered checkpoint you run once or twice.

**A PR description is never treated as the spec.** It's the author's account of what they built, which is a different thing from what was supposed to be built — so it goes in its own block, honestly labelled, and a PR with no resolvable task simply has no spec. The reviewers still read the description and judge for themselves; they just aren't told "this was planned, don't report it" on the author's say-so.

Where the spec comes from by default depends on the command and the target. `/lets:review` uses your branch's active task locally, and on a PR the task behind the PR's own branch. `/lets:check` uses your branch's active task locally and has no spec on a PR unless you pass `--spec` — resolving a task from a PR branch is `/lets:review`'s job, so that rule lives in one place. `--file` reviews get the spec too: a file is often exactly the task, and with acceptance criteria in hand ("a CSV of every US state, skip none") the review becomes a completeness check rather than a taste test.

### On a PR, the reviewers also read the PR itself

Three different things reach a reviewer and only one of them is the spec. The spec says what was *supposed* to be built. The PR description says what the author *claims* they built. The discussion says what people have *already said* about it. `/lets:review <PR>` now hands over all three — previously the description arrived only when no spec could be found, and the discussion never arrived at all.

`/lets:check <PR>` gets the same two blocks - it has no verification pass to withhold them from, and the description was already being fetched there anyway. The only difference is that check never asks how much discussion to load: it takes the anchored parts plus recent comments and leaves the rest, since asking is the thing check does not do.

The discussion is the one that saves you re-reading the same objection twice. If a thread on `foo.go:42` already says "raised → fixed in abc1234 → verified", a reviewer that can see it says so instead of filing the finding again. Gathering it takes three separate calls on GitHub: comments under the PR, review summaries, and the inline comments anchored to lines — the last of which appear in none of the obvious ones. On a busy PR you're asked whether to load the whole thread history or just the anchored parts.

None of it reaches the adversarial verification pass. Everything in that block is written by the author of the code being judged, or by people commenting on it, and a verifier can only answer "real or not" — so one "we agreed to ignore this" in a thread would delete a finding outright. Reviewers can weigh it and still report; a verifier can't.

**Defects and scope proposals.** A reviewer files a *defect* - something the change gets wrong or breaks, wherever it lands, with a concrete failing case and an `If we skip it:` consequence; a missing required part and work that breaks your limits or a Non-Goal count too - or a *scope proposal*, work the task does not ask for. A REQUIRED proposal names its consequence and the smallest scope change and stops the loop for your decision (`REQUIRED (lead-checked, not verified)`: no skeptic filters what reaches you); a RECOMMENDED one is a single line with its size, listed once at the end. Findings are numbered across tiers, proposals continue the numbering, so "fix 2 and 5" names one thing. The verdict covers defects only (an open REQUIRED appends ` - owner decision`), `--fix` never turns a proposal into an edit, and READY means no defect left and no open REQUIRED proposal. A new defect that shares a cause or area with an earlier, already patched round is marked *recurring cause* (a finding still present where the round found it is still open, and the round being worked on is left out), listed first and carries the structural fix; with `--fix` it waits for you to pick restructure or patch. `/lets:check` and `/lets:review --plan` use the same split, and `/lets:review-round` treats an item that asks for work outside the scope, with no failure the change caused, as a proposal, never as something to accept.

The scope decides two things: whether a finding of the shape "dead / unrelated / cut this" is planned work, and whether the change lacks a part the task requires or breaks one of your limits. It never softens a correctness, security, or logic finding, and the adversarial verification pass gets a deliberately narrower version of it — a verifier that can only answer "real or not" must not be handed a rule about severity. On a PR the verifiers get no spec at all: whatever it came from, it is the PR author's own task or their own plan file, so it is their account of their work either way.

### Reviewing a PR

`/lets:review <PR>` asks once whether to switch your checkout to the PR's branch:

- **Switch** — checks out the PR at a detached HEAD, and the review is then exactly like a local one: agents read the PR's real files, so cross-file checks and the adversarial verification pass judge the actual code. If your tree is dirty you're asked to stash or commit first. **Your branch is restored when the review ends**, and a stash is popped only after that switch back succeeds. Project rules (`CLAUDE.md`) are still read from your merge branch, not from the PR — the PR's own edits to them show up in the diff, where a reviewer judges them instead of obeying them.

  If a session dies mid-review, the return trip is `git checkout <your branch>` (the review prints that command when it switches) plus `git stash pop` if it stashed. The next `/lets:review <PR>` and the next `/lets:start` both notice the leftover and tell you.
- **Review from diff** — nothing on disk changes. The reviewers work from the diff alone and are told plainly that the files on disk are the base branch, so they don't mistake old file contents for the PR's.

It **never creates a worktree** — where you review is your call. Run it from your main checkout or from any worktree; the question is the same in both. `--json` never touches your working tree at all.

### Bitbucket PRs

`/lets:review <bitbucket-PR-url>` works the same way through `bbb`: it fetches the PR, diffs it, reads the discussion (general and inline comments arrive in one call) and posts the summary comment to the PR. A bare PR number resolves against the forge your project is configured for. What stays GitHub-only is the `/lets:github-pr` lifecycle - inline comments, follow-up, approve, merge. A PR from a fork (on either forge) cannot be checked out, so it is reviewed from the diff and the review says so.

### Applying the fixes: `--fix`

`/lets:check --fix`, `/lets:review --fix` and `/lets:handoff --fix` go one step further than a report: when every finding is verified and nothing needs deciding, the session applies the fixes to your working tree. Typing the flag is the permission - for editing the reviewed files, never for a commit: the changes wait for `/lets:check` and `/lets:commit`.

Two conditions, judged over all findings before the first edit. **Verified** - review's skeptics confirmed it, check re-read the code for it (a self-check, weaker than review's), handoff checked the agent's claim against the code; a refuted finding is skipped, one that could not be verified stops the run. **Nothing to decide** - each finding has one concrete remedy, inside the files the review covered, with no open question, no alternative left open, and nothing added that the finding does not need. Between them the session groups the findings by cause and designs one fix per cause at the boundary that owns it - a patch that only makes one instance pass is not a fix; for many or heavy fixes it offers an architect first (`/lets:check` flags instead). If anything fails, nothing is applied and you get the list of what needs your call - `/lets:review-round` works through it, and its final pass, run with `--fix`, applies your decisions through these same two conditions. The remedy is always written by the session from the code it read, never copied from a report.

Not with `--json`; on a PR only when your checkout already is the PR head; with `--plan` the fixes go into the plan document.

## `/lets:github-pr` — the PR lifecycle

This is where LETS shines: reviewing a PR from the terminal with expert agents instead of in a browser. The inline-comment / approve / merge lifecycle is GitHub only. A Bitbucket PR still gets a full review through `/lets:review <bitbucket-PR>` (see [Bitbucket PRs](#bitbucket-prs) above); the local flow has no PR at all.

```
/lets:github-pr https://github.com/owner/repo/pull/42
```

1. **Analyze** — agents review the PR based on what changed (security agent for auth code, database for migrations, …).
2. **Discuss** — you see each finding with its code context and decide what to do with it: post it as an inline comment, fold it into the summary, or drop it.
3. **Post** — batch-posts the inline comments to the exact lines on GitHub, with a review summary.
4. **Follow up** — after the author pushes fixes, `/lets:github-pr --follow-up` checks each finding: fixed, not fixed, or needs discussion.
5. **Approve** — `/lets:github-pr --approve` when it's ready, or request changes.

### Responding to a review

If you're the PR author, `/lets:review-round <PR>` works through the comments on your PR; `--watch` keeps watching it and wakes your session on new comments, check results or a merge; a wake on a new comment offers `/lets:review-round <PR> --fix`. `/lets:github-pr --respond` now points there.

**Received a whole review round** - an annotated copy of your spec, a review file, a saved review or hand-off report, a PR with many threads? `/lets:review-round` triages every comment first, records each decision on the task it belongs to, keeps the artifact frozen, applies all edits in one final pass when run with `--fix` - through the team's implementer in a team worktree - and then drafts the replies, posting them only after you confirm the batch.

## Handing the review to another agent - `/lets:handoff`

When you want a second, independent reader - Codex, Antigravity, a fresh Claude session, a teammate's agent - `/lets:handoff` builds one self-contained brief for it with the same targets as `/lets:review` (`--branch`, `--last-commit`, `--plan`, a PR, ...), plus `--commits <N>` and `--range <a>..<b>` for the commits that answer a review round. On its own it prints the brief to paste. `--codex` runs it through Codex headless in the launch mode (`LETS_LAUNCH_MODE`: a read-only sandbox by default), and `--send` types it into an agent's Orca tab; either way the agent's report comes back UNVERIFIED and every finding is checked against the code before it counts. The brief ranks findings on its own scale (BLOCKER / MAJOR / MINOR, not this page's `[BLOCKER]` / `[SUGGESTION]` / `[NIT]`); what it shares with every LETS review is the REMEDY QUALITY ask - separate the symptom from its root cause and fix at the component that owns the behavior. More in **[commands/handoff.md](commands/handoff.md)**.

## Dynamic agent selection

Agents aren't hardcoded into a review. Each command looks at your changes and picks only the relevant experts:

- Changed auth code? Security + backend + architect join.
- Pure docs update? Docs + compliance, nothing else.
- Full-stack feature? Up to 12 agents, each on their domain.

The same idea applies to plan reviews — agents are chosen from signals in the plan text.

## See also

- **[agents.md](agents.md)** — the 15 agents and what triggers each
- **[plan-execute.md](plan-execute.md)** — reviewing a plan before executing it
- **[commands.md](commands.md)** — `/lets:check`, `/lets:review`, `/lets:github-pr` flags
- **[commands/handoff.md](commands/handoff.md)** — hand the review to another agent and get its report back verified
