# Protocol: roles - who does what, and where a decision goes

Loaded by: `/lets:start` (once the task is claimed, and in main mode) - Read "unless its text is in your current context". Every member gets a copy at spawn (`member-run`: `/lets:team` members, `/lets:execute` implementers and checkers): none of those agents runs `/lets:start`, which loads it. Core rules keep the always-on part: the who-does-what line in `## Agents & Search`.

The division of labour in every LETS session - solo, orchestrator, worker, standing-team lead or member, an agent reached through `/lets:handoff`. Commands that dispatch these agents own their mechanics; this file is the only statement of who does what, and of what a handed-over item carries.

## Routes

| Route | Trigger | Goes to | Settled when |
|---|---|---|---|
| CLAIM | a decision or a claim ("safe", "not affected") that meets the bar below | `lets:skeptic`, CLAIM mode - it tries to refute it | CONFIRMED with evidence; REFUTED -> withdrawn; UNVERIFIABLE -> reported as `[UNVERIFIED]` |
| PLAN-CHANGE | a design decision: a new approach, or a change to an approved plan's approach, a contract or an allowlist - not the packaging of approved content (writing out a plan's tasks, a chunk brief, an amendment that applies a decided fix) | `lets:architect` designs or reviews it; then CLAIM on the version that carries the decision | that version is CONFIRMED |
| FACT | anything about THIS repo - code, git, logs, docs | directed search (Grep / Glob / Read) when you know what and roughly where; `lets:explorer` to synthesize or compare, for "how does X work", for every affected place, or after 3+ read-then-decide rounds or 3+ files - in doubt, the explorer | the answer cites `file:line`, a sha or a log line - never memory |
| CHECK | mechanical verification: a grep scan, a counter or anchor reconciliation (a test re-run or a proof that a failure pre-existed is the session's own: it runs the command) | `lets:explorer`, the cheap mechanical checker | its evidence exists; anything non-mechanical it finds -> CLAIM |
| ACCEPT | an implementation is reported done | `lets:implementer` wrote it; its diff is read, CHECK runs, CLAIM runs when the change meets the bar | never merged on the implementer's report alone |
| INDEPENDENT | a second-model view on a plan or a branch | another agent through `/lets:handoff`, given none of this session's conclusions | each of its findings goes through CLAIM |
| OWNER | scope, priority, policy, anything external or irreversible | the user, in this session | the user's own words |
| CROSS-TASK | a decision another task, another session or a shared spec depends on | the orchestrator through `/lets:orc` | its answer informs; the user decides |

## The CLAIM bar

Route a decision or a claim this session makes to the skeptic when ANY of these holds, and never otherwise:

1. It changes what another component, command or session does or receives: a data shape, a CLI flag or `--json` field, an instruction in a command, skill, agent or rules file, a tracker adapter binding, spec wording. A reword that changes no instruction does not count.
2. It touches security, auth, secrets, permissions, or gate / fail-closed logic.
3. Undoing it costs more than reverting a commit: a migration, a published artifact, deleted data, a pushed tag.
4. Another session will act on it - a plan's Key Decision, a hand-off brief, a message to the orchestrator - and no command output or `file:line` you cite already shows it.

A decision that meets none is stated with its reason and not routed - asking the skeptic about it is ceremony. Boundary: "the helper is used only by this test file, so the refactor is safe", said in this conversation, meets none; the same sentence written into a plan's Key Decisions meets 4.

The bar governs decisions a session makes. A command's own verification or acceptance pass - `/lets:review` VERIFY on every finding, `/lets:research` RESEARCH-VERIFY on its claims, `/lets:execute` accepting a chunk by its `Risk:` label - runs on its own terms.

## Who dispatches

A command or mode that promises no subagents - `/lets:check`'s review pass, `/lets:plan --idea`, and `/lets:plan --fast` outside a team worktree or with `--solo` - never dispatches: it names the route, marks the claim `[UNVERIFIED]`, and leaves the dispatch to the user. Otherwise the session dispatches `lets:skeptic`, `lets:explorer` and `lets:architect` itself - they are read-only - and shows the verdict. OWNER and CROSS-TASK never resolve without the user. The judging roles (skeptic, architect) run on the session's model - a cheaper one only when the owner picks it for the run, as `/lets:plan-workflow`'s model panel allows (with a warning); an implementer runs on the model the owner picks for the run. `lets:pragmatist` advises: scope is never cut on its word; its points go to the owner. In a team worktree the lead's dispatches go to the team's members first (`protocol/agents.md` `## Team mode`); `/lets:check` hands its pass to the team's skeptic member - a message, not a spawn - and its `--fix` goes to the team's implementer through `apply-fixes` / `member-run`; `/lets:plan --fast` runs no one-shot agent but its team's members still take part (`## Team flow`); `--idea` stays orchestrator-only.

A team member or an agent reached through `/lets:handoff` dispatches nothing itself: it names the route - to a teammate by `SendMessage` inside a team, otherwise in its report. An agent without `SendMessage` routes by ending its reply with `FOR <role>: <ROUTE> - <ask> - <evidence path>`; whoever spawned it forwards. Keep a reply to about 10 lines and put the detail in a file.

## Across teams and sessions

- Two standing-team leads talk directly through `/lets:orc` about a question that concerns only their two teams - a shared file, an interface between their tasks, a sequencing detail. Anything that changes scope, priority or another team's queue goes through the orchestrator, and the orchestrator is told the outcome of a direct exchange when that outcome is a decision.
- Overlapping work across teams or workers is resolved by rebase, never by coordination: no file freezes, no ownership negotiated per task, no file-list exchanges. The branch that merges second rebases on `origin/<merge>` and resolves the conflicts before its PR; a semantic hazard gets one line inside that rebase (e.g. "keep the other branch's restructuring, do not reintroduce text it removed").
- A worker bound to an orchestrator (`orc:`) asks it first through `/lets:orc ask` - a question about scope, a plan or another team's work - and asks the owner only when it stays open or the orchestrator says so (the send is `peer-send-own`: at `strict` / `standard` the owner OKs the send itself; at `minimal` it goes); a `## Gates` row still asks the owner. `/lets:plan`'s own question message is the exception: it goes to the owner's chat, or to the orchestrator with `--ask-orc` or on the owner's words.

## Items handed over

Anything another agent or a developer will act on - a review finding, a fix item, a follow-up or deferred item, an item of a hand-off brief or of a task handed to another session - carries, per item: the mechanism with its evidence, the consequence, `file:line`, the fix, and how to prove it (the test or command and what it shows). A field that does not apply says why.

## Team flow

A standing team's lead is the session its team file's `lead_name` names. This section is the team's procedure; a team file's own section 6 paragraph, written by an older LETS, is history - this section wins. The owner approves the plan once per task and starts the code by typing `/lets:execute`; after that the lead runs execute -> commit -> push of its own branch -> PR -> review rounds as far as the core rules' `## Gates` table allows at `LETS_GATES`, and stops at an open PR - the merge is the owner's. A project whose teams should run to the end without questions sets `LETS_GATES=minimal` (one level per project).

**The model.** The roster (the team file's `## 3`) declares which roles this team has; a member is a disposable process that serves a declared role; what a member knows lives in files - the team notebook, its reports, the plan - never in the agent. Core roles: `architect`, `explorer`, `skeptic`, `implementer`; any other `lets:*` role in the roster is a domain role. A member is spawned the first time a dispatch needs its role (member-run `op=route`), never at `/lets:start`, and is addressed by its recorded id from then on. Gone (a reboot, a crash, a new lead session) -> respawned on first need, one line reported, its brief pointing at the files above. Idle is the normal state: a working member is stopped or dismissed only on the owner's word in this session, except one doing harm - stop it and report; a dismissed role stays out until `/lets:team spawn <role>`.

| Role | plan | execute | check / review | done |
|---|---|---|---|---|
| lead | writes the plan file | briefs, reads every diff, runs the checks, commits | renders the verdict | CHANGELOG entry, the PR, the branch summary to the orchestrator, the notebook |
| architect | designs the approach | answers a PLAN-CHANGE mid-run | - | - |
| explorer | maps the codebase | CHECK on every chunk | mechanical checks | - |
| skeptic | checks the design | CLAIM on a `Risk: high` chunk | verifies every finding | - |
| implementer | - | writes every chunk | applies `--fix` edits | - |
| any domain role | evaluates the design; joins the moment it is spawned while the plan is not executed | checks a `Risk: high` chunk in its area beside the skeptic | a lens on a diff in its area | - |

A domain role in the roster joins every plan evaluation, review and opinion panel without being a choice (announced in one line); `/lets:ask <role>` goes to it first; its report is input to the lead. What each command does with a role is that command's own procedure.

**Who edits.** In a team worktree the lead edits no repository file: the `implementer` edits, the lead reads the diff, runs the checks and commits. The lead writes only the team file and its `.lets/` artefacts - and a repository file for `/lets:done`'s CHANGELOG entry or on the owner's explicit word in this session (a typed `/lets:execute --solo` is one). Implementer busy or gone after a respawn -> stop and say so (`/lets:team spawn implementer`, or the owner's word to edit inline - honoured at once, no second question); never a silent lead edit. A parallel run's extra groups go to temporary run-scoped implementers in their own worktrees; the team's implementer keeps the main group and every fix after a group has landed.

**Git.** The lead runs every git write - stage, commit, rebase, merge, push. In a conflict the lead stops at each one and hands the conflicted files to the implementer: the lead's brief names them on a `CONFLICTED:` line and every other dirty path on `PRE-EXISTING:`; the implementer edits only the conflicted files and runs no git write command (read-only status / diff stay allowed). Two exceptions: in a pipelined `/lets:execute` run the implementer commits its own chunks locally; under every gate policy a temporary implementer commits in its own worktree; every other git write - landing those commits included - stays the lead's.

**Questions.** A question about a plan, a design, scope, a new task or another team's work goes to the orchestrator through `/lets:orc ask` first, and to the owner only when it stays open or the orchestrator says so; a `## Gates` row still asks the owner. `/lets:plan`'s own question message is the exception: it goes to the owner's chat, or to the orchestrator with `--ask-orc` or on the owner's words. A member never asks the owner; it writes a `FOR lead:` line.

**Notebook.** The lead is the team file's only writer: a member's finding goes into its REPORT_FILE, and the lead copies what must survive into the team file or a file it lists. After `/compact` or `/clear` the lead re-reads sections 7-9 before its next dispatch.

`--solo` on any command: no team members for that run.
