# Expert agents

LETS ships 15 specialized agents. You don't have to pick them — the commands that use agents (`/lets:review`, `/lets:opinion`, `/lets:ask`, `/lets:plan`, `/lets:backlog`, `/lets:research`) analyze the situation and select only the ones that fit; a standing team's lead spawns its members by role with `/lets:team spawn <role>`. The one place you name an expert yourself is `/lets:ask <expert> <question>`.

| Agent | Expertise | Example trigger |
|-------|-----------|-----------------|
| architect | System design, patterns, SOLID | Structural changes over ~50 lines |
| backend | APIs, business logic, error handling | Controllers, services, routes |
| frontend | UI components, state, accessibility | JS / TS / CSS changes |
| security | Vulnerabilities, auth, crypto | Auth code, tokens, encryption |
| database | Schema, migrations, query optimization | Migrations, ORM, raw queries |
| devops | Docker, CI/CD, deployment | Dockerfiles, CI configs, shell scripts |
| qa | Test strategy, coverage, assertions | Test files, testing patterns |
| compliance | Project standards, conventions | Always included in reviews |
| docs | Documentation sync, README accuracy | Always included in reviews |
| pragmatist | ROI analysis, overengineering detection, scope guardian (anchored on the task's SCOPE block) | Large changes (over ~200 lines); plan reviews; the scope check at the end of a delegated `at-end` / `high-only` execute run |
| git-historian | Blame analysis, change patterns | Changes to existing code |
| explorer | Codebase mapping, pattern discovery | Used during `/lets:plan` |
| implementer | Full-stack implementation | Used by `/lets:execute` delegated runs and a standing team's `/lets:team spawn implementer` |
| skeptic | Verifier: tries to refute findings or a claim against the code / sources, each judged on its own | The `/lets:review` verify pass, the `/lets:research` cross-check, a session decision that meets the CLAIM bar, the design check of `/lets:plan` (not under `--fast` without a team), and a standing team's `/lets:check`; never picked as a `/lets:review` lens |
| actor | Any personality from a URL or file | On explicit request |

## How agents work

**Dynamic selection.** Commands analyze the change (or the plan, or the question) and select only the relevant experts. The security agent won't review a docs-only PR; the database agent won't review CSS.

**Everyone judges against the task's scope.** Every agent a command dispatches gets one SCOPE block - the ask, the plan's Non-Goals, the owner's limits, the working mode - built once by the internal `scope-block` skill, plus a detail file it can Read (the inline ask is a summary, not the whole description). The ask is the plan's Goal when a plan exists, else the task description, plus any newer comment that changes it. Reviewers file a *defect* (something the change gets wrong or breaks, with a concrete failing case) or a *scope proposal* (REQUIRED with a named consequence, or RECOMMENDED with its size); only you change the scope. A new defect that shares a cause with an earlier, already patched review round of the task is marked *recurring cause* and comes with the fix at the owning boundary (one still present where the round found it is still open, not recurring; the round being worked on is left out); the skeptic ignores earlier rounds. The skeptic gets a narrower version, because its only lever is real / not real. Commands that judge something outside the task (backlog, research) say so with a `SCOPE-EXEMPT` line, and a soft test keeps every dispatch honest.

**Tiered scoring.** Findings are `[BLOCKER]` (must fix), `[SUGGESTION]` (should fix), or `[NIT]` (nice to have). Agents are tuned to skip the obvious and focus on what matters — no noise.

**Multiple modes.** Each agent behaves differently depending on context: *review* mode for code review, *opinion* mode for technical decisions, *plan* mode for evaluating an architecture, *brainstorm* mode for ideation, *ask* mode for a direct question.

**Read-only by default.** Agents analyze; they never modify code. The one exception is `implementer`, which has write access: `/lets:execute` hands it plan chunks you review and correct. It works in one of three modes, named by its brief: **pipelined** (the default, except under `--gate per-commit`) - in your task worktree, taking chunk after chunk and committing each one locally once its checks are green; **solo** - the same without commits (the lead commits after the chunk is accepted); **isolated** - an extra parallel group, in its own harness worktree switched once to the task branch's HEAD, committing each chunk there for `lets integrate` to land in your tree. Every implementer and every standing-team member is spawned, messaged and dismissed through one path (the `member-run` skill); the run record or the team file keeps each member's agent id and dismissal, and a member is reached by that id - the harness's `ListAgents` only shows who is busy. Each agent writes its report to a file under `.lets/reports/` that the command reads in full, so a long report is never cut and a report that never arrives is shown as a gap, not as a clean result; the only file an analyst writes is that report.

**Agents respond in English.** Commands localize their output to your language (set by `LETS_LANGUAGE` — see [configuration.md](configuration.md)); the agents themselves always work in English.

**Which model they run on.** Agents use the model of your session - no agent is pinned to a named model, so a newer model in your session is a newer model everywhere. There are two exceptions. `explorer` is pinned *down* to Sonnet: mapping a codebase is mechanical work, and a cheaper model there costs nothing in quality. `implementer` in a delegated `/lets:execute` run runs on Sonnet unless the team's roster or your own words name another model. The verifier (`skeptic`) deliberately stays on the session model - a weaker verifier tends to answer "not real" when it cannot follow a deep finding, and that would drop genuine `[BLOCKER]`s.

**`CLAUDE_CODE_SUBAGENT_MODEL`.** Claude Code's own environment variable sets the model of every subagent that has no model of its own - LETS adds no key for it. A live test (an Opus session with `CLAUDE_CODE_SUBAGENT_MODEL=haiku`) showed it applies to an agent without a frontmatter pin - `skeptic` ran on Haiku, not the session's Opus - while an agent's own pin wins over it: `explorer` stayed on Sonnet. So setting it moves the verifier off the session model too, with the risk described above. A model passed explicitly on the call - the implementer model the launch plan names for a delegated `/lets:execute` run - is expected to win as well, but that case was not tested.

**Asking one expert.** `/lets:ask <expert> <question>` goes straight to the agent you name (`security`, `architect`, `docs`, `pragmatist`, ...); bare `/lets:ask` offers the four most relevant to the conversation.

## Team mode

In a standing team's worktree, the lead's `/lets:plan`, `/lets:review`, `/lets:check`, `/lets:opinion`, `/lets:ask` and `/lets:execute` hand their agent work to the team's members first, instead of starting fresh one-shot agents. The team's whole procedure - which role does what in each phase, who edits, who is asked - is one section, [`protocol/roles.md` `## Team flow`](../plugins/lets/protocol/roles.md); this page summarizes it.

- **Members by id.** Every member the lead spawns is recorded in the team file as `Member: <name> = <agentId> lets:<role> (lead <session6>)`. Commands reach a member by that id, so a member that finished its turn is resumed with its whole history, not respawned cold.
- **Which member.** A role the team's roster defines goes to its member, one brief per phase. A role the roster lacks (review's security or qa lens, say) runs as a one-shot agent, announced in one line - `security: one-shot - not in the roster`. A busy member never gets a new brief; its work goes to a one-shot instead. A roster role with no live member is spawned the first time a command needs it, with that command's brief as its first round; a member that is gone (a reboot, a crash, a new lead session) is respawned the same way and the command says so in one line. A member you dismissed stays out until `/lets:team spawn <role>`.
- **Two exceptions.** `/lets:check` hands its whole pass - the lenses and the check of its own findings - to the team's skeptic; PR mode and `--json` stay inline. `/lets:review --plan` keeps the architect lens a one-shot: the plan's designer does not review its own plan.
- **Domain roles join the panels.** A role in the roster beyond the four core ones (architect, explorer, skeptic, implementer) - devops, security, qa, ... - takes part in every plan evaluation, review and opinion panel without being picked, announced in one line (`devops, security join from the team`), and checks a `Risk: high` execute chunk in its area beside the skeptic. A role a command picks that the roster lacks runs as a one-shot, with a one-line hint that `/lets:team spawn <role>` keeps it for the task. `/lets:plan --fast` runs no one-shot agent but still uses the team's members.
- **One writer.** In a team worktree the lead edits no repository file: the team's implementer writes, `--fix` edits of `/lets:check`, `/lets:review`, `/lets:handoff` and `/lets:review-round --fix`'s final pass included, and the lead reads the diff, runs the checks and commits. When the implementer is busy, dismissed or missing from an older roster, the command stops and names the remedy (`/lets:team spawn implementer`, or your word to edit inline) instead of editing silently; a `--fix` whose files are already changed in the tree stops the same way (commit them first, or your word to edit inline), since the implementer would stop on them.
- **`--solo`** on any of the six commands runs it as outside a team - for `/lets:execute` this session writes the code. `--workflow` runs its own agents, not the team's.
- A phase whose member has not reported yet ends the turn with `waiting for <c>-<name>: <report path>`; the member's report picks the command up again.

## The actor agent

`actor` is a meta-agent: give it a personality — a URL or a local file — and it adopts that persona, then operates with LETS's structured output. Want a senior iOS developer's take on your Swift code? A UX designer reviewing your components? Point it at their personality and get their domain-specific analysis.

It's never auto-selected — it needs an explicit request and a personality source. You confirm each personality before it's loaded.

## See also

- **[code-review.md](code-review.md)** — agents in `/lets:review`
- **[plan-execute.md](plan-execute.md)** — explorer and expert agents in `/lets:plan`, the `implementer` agent in delegated `/lets:execute` runs
- **[parallel-work.md](parallel-work.md)** — parallel implementers inside one task, and a standing team's members
- **[commands.md](commands.md)** — `/lets:opinion` and `/lets:ask` for decisions and questions
