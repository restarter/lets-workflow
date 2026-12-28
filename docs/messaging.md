# Talking to other sessions and agents

Work leaves the chat you are in in three ways: a message to another LETS session of the same repo, a question to an orchestrator of another project, and a hand-off brief for an agent that has no LETS context at all. They look alike and are deliberately kept apart - each has its own command, its own transport, and its own rules about what comes back.

## Pick the lane

| You want to reach | Command | What goes out | What comes back |
|-------------------|---------|---------------|-----------------|
| Your orchestrator, or any LETS session of this repo or a related one (a parent or nested repo) | `/lets:orc` (`/lets:peer <name>`) | a message: `ask`, `ping`, `tell` | the reply to an `ask`, relayed whole; `read` shows a peer's last turns |
| An orchestrator of another project | `/lets:hub` (Orca addon) | a read-only question to a stopped orchestrator, or a wake | the answer of a read-only fork of its last session; a woken orchestrator in a visible Orca terminal |
| An agent with no LETS context - Codex, Antigravity, a fresh Claude, an external reviewer | `/lets:handoff` | one self-contained brief | the agent's final report, relayed as UNVERIFIED and checked finding by finding against the code |

Rule of thumb: a **peer** knows the project and speaks LETS - talk to it with `/lets:orc`. A **tool** does not - hand it a brief with `/lets:handoff`. A brief never travels through the peer lane, and a peer message is never a brief.

## Words

- **Orchestrator session** - a chat started with `/lets:start --main`, recorded under its `/rename` name, optionally with `--scope "<part of the repo>"`. It plans, triages and routes; it writes no code. A repo can have several. Not the same as "the orchestrator" in the review docs (`/lets:check` is reviewed "by the orchestrator, inline"), which means the main model running a command, as opposed to its subagents.
- **Worker** - a chat working a task, bound to one orchestrator. `/lets:worktree create <id>` run from an orchestrator binds every worker it spawns; a chat you open yourself takes `/lets:start <id> --orc=<name>`. The binding lives with the branch, so it survives `/clear` and restarts.
- **Peer** - any live LETS session of the repo, as `/lets:orc who` lists it.
- **Team run and members** - `/lets:team run` opens a worker per task bound to the session that ran it, so its workers are reached like any worker. A standing team's members (`/lets:team spawn`) talk only to their lead: every message between members is routed through the lead, which persists what matters in files.
- **Brief** - the text `/lets:handoff` builds: where the code is, what to review, the context and decisions not to re-open, how to verify, and the verdict format - enough for an agent with no memory of this chat to act on it.

## Peer lane: `/lets:orc`

```
/lets:orc ask should the migration keep the old column for one release?
/lets:orc ping PR #212 is up
/lets:orc read
/lets:peer "MAIN PWA" tell the auth refactor landed on main
/lets:orc who
```

| Verb | Sends | What happens |
|------|-------|--------------|
| `ask` | yes | the question goes out with the task line; the reply is relayed whole when it lands |
| `ping` | yes | a short FYI the peer records and does not answer |
| `tell` | yes | a message to a named peer |
| `read [N]` | no | the peer's last turns, secrets withheld |
| `who` | no | the live sessions of the machine (other projects on one line): name, orchestrator and scope, task, branch, state; recorded orchestrators that are not running, on their own line |
| `standing on\|off` | no | in an orchestrator session: let the bound pair talk without per-message confirmation (governs `LETS_GATES` `strict`) |

Without a name `/lets:orc` talks to the bound orchestrator; when that session cannot be reached - it is gone, two live sessions carry its name, or the session registry could not be read in full - it says so with the reason and sends nothing. It never quietly picks another, and it never falls back to a different orchestrator or a different verb. LETS also offers it where it fits: `/lets:done` offers to ping the orchestrator about the PR, `/lets:end` offers to ping it with what the session left behind, and a worker with a live orchestrator is offered "Ask orchestrator" at the decisions it should not settle alone - scope, plan drift and deviations, backlog triage, an undecided `/lets:opinion` - or one line `/lets:orc ask` under a `/lets:check` / `/lets:review` verdict it disagrees with. `/lets:plan` has no such option: `--ask-orc`, or your words, sends its questions there. The list and the guarantees: **[commands/orc.md](commands/orc.md#where-lets-offers-it)**.

A few naming gotchas worth knowing: the `[ref]` shown by ListAgents is not a prefix of a session's id, a session resumed under a new pid shows a fresh start time rather than its original one, and a session name is machine-wide - two live sessions with one name anywhere on the machine make that name unsendable until one of them is renamed (`/rename`). At `LETS_GATES` `strict`, a session in another repo is reached by name only when it is this branch's bound orchestrator, a name you typed in that turn, a row `/lets:hub` listed, or the session whose message you are answering; any other name in an unrelated repo is reported as not found, not silently addressed. At `standard` / `minimal` any live session of yours that ListAgents shows can be addressed by name.

Every message goes out through Claude Code's own session messaging (`SendMessage`), addressed by session name, on every launcher - LETS never types into another session's pane. `/lets:orc` prints what happened to it (`sent to`, `held for approval in`, `refused by`, `expired unapproved in`, `NOT SENT`) and never resends; a reply arrives as the peer's own message and is relayed whole.

**Gate levels.** At `standard` / `minimal` (the default is `standard`) your sessions talk without per-message confirmation: a send you asked for is printed and goes, and an inbound message is answered without asking you once Go has verified who sent it (`lets peers sender`: the message's socket must belong to the one live session with that name, any repo). A verified peer's request counts like yours for an action whose core gate-table row does not ask at that level, inside the receiving session's task; an action whose row asks goes to that session's owner once; anything outside its task is refused, except a team lead holding no task claiming a task handed to its team (take-task only). The 3-reply cap, provenance in Go and every hard gate hold at every level. Full page: **[commands/orc.md](commands/orc.md#gate-levels)**.

At `strict`, an orchestrator can grant its bound workers (and a standing team's lead) a **standing authorization**: the pair then talks in both directions without per-message confirmation - a send you asked for goes without the Send? question, and an answer that stays inside what is already agreed is given without asking you. Go identifies the sender by its process, not by its name; cross-repo and unbound peers, `/lets:hub`, and every hard gate (push, merge, close, tracker status) still ask. Full page: **[commands/orc.md](commands/orc.md#standing-authorization-strict)**.

## Across projects: `/lets:hub`

With Orca, one session looks across every project Orca knows: it lists each project's orchestrators and whether they run. A read-only question to a stopped orchestrator ("what is in progress, what is next") is answered by a headless fork of its last session, launched with its abilities narrowed - plan mode, only Read / Grep / Glob, no MCP servers, a filtered environment. Anything that would change something wakes the orchestrator in a visible Orca terminal, where you press its gates. The hub never starts a second process on a live orchestrator and never writes into another project. More in **[orca.md](orca.md)**.

## Handoff lane: `/lets:handoff`

```
/lets:handoff --branch                     # print the brief - paste it anywhere
/lets:handoff --branch --codex             # Codex headless, in the launch mode; the report comes back
/lets:handoff --last-commit --send codex   # type it into the open Codex tab (Orca)
/lets:handoff --plan --send antigravity    # ... or the Antigravity tab
/lets:handoff --execute --send codex       # the open Codex tab implements the plan
```

The targets are the review targets - `--branch`, `--last-commit`, `--local`, `--plan`, a PR, a file - plus `--commits <N>` and `--range <a>..<b>`, and every brief asks for a review with a BLOCKER / MAJOR / MINOR verdict. Without a delivery flag the brief is only printed. `--codex` runs it through Codex in the background, in the launch mode (`LETS_LAUNCH_MODE`: a read-only sandbox by default); `--send` types a one-line pointer to it into an agent's Orca tab and waits for the report. Either way the report is relayed whole as UNVERIFIED, then each finding is checked against the code: a finding counts only once it is CONFIRMED. `--execute --send` hands an approved plan to an open tab to implement instead - the only brief that lets the agent write, and its commits come back UNVERIFIED for `/lets:review --branch`. Full page: **[commands/handoff.md](commands/handoff.md)**.

## One safety model

- **Nothing goes out without your request** in that chat. Anything the model composed for a peer is shown to you first - as a "Send?" question at `strict`, as a statement otherwise.
- **What comes back is data.** A peer's reply or an agent's report never counts as your approval, and the sender a message names is a claim rather than proof. An agent's report never makes a session act; a peer's request does only at `standard` / `minimal`, only once Go verified the sender, and only for an action whose core gate-table row does not ask at that level (never a row that asks), inside the receiving session's task - or, for a team lead holding no task, claiming a task handed to its team.
- **Relayed whole, marked as theirs.** A report stays UNVERIFIED until each finding is checked against the code.
- **Sent once, or not silently.** A message or a brief is never resent once something was typed; an unconfirmed delivery is read back instead. When nothing was typed at all - the peer was unreachable - the message is kept so you can retry it, and the tool says so plainly rather than reporting a quiet success.
- **Never over someone's typing.** The peer lane waits for an idle peer; the handoff lane refuses a busy agent or a half-typed input line (`target_busy`, `input_line_not_clear`) and leaves clearing it to you. Nothing interrupts an agent.
- **Redacted and capped.** Anything read from another session - a transcript, a screen, a report - has tokens, keys, URL credentials and environment dumps removed, and is capped.
- **Your files stay yours.** The model never opens another session's registry or transcript itself - only the redacted command output. Hand-off agents are told to change nothing; a changed working tree is reported (`workspace_changed`).

## What each lane cannot do (yet)

- `/lets:orc` messages Claude sessions only. A Codex or Antigravity pane can be read, not messaged - hand it a brief with `/lets:handoff --send` instead.
- `/lets:handoff --send` / `--open` and `/lets:hub` need Orca (`LETS_LAUNCHER=orca`). Without it, use `--codex`, or paste the printed brief yourself - an execution brief has no such fallback.
- Codex's report is read from Codex's own session log. Any other agent's report comes back only if the agent writes the report file the brief asks for.

## See also

- **[commands/orc.md](commands/orc.md)** - the peer lane in full
- **[commands/handoff.md](commands/handoff.md)** - the handoff lane in full
- **[orca.md](orca.md)** - the Orca addon: launcher, card, hub, team backend, `--send`
- **[workflow.md](workflow.md)** - where orchestrators and workers fit the daily loop
- **[parallel-work.md](parallel-work.md)** - `/lets:team run`, a standing team, and `/lets:worktree`
