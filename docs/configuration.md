# Configuration

## `.lets/.env` — project settings

`/lets:init` creates `.lets/.env` with sensible defaults. Edit it to change behavior:

```env
# Default response language — write the English name, like every value here
# (English, Ukrainian, Russian, Japanese, ...)
LETS_LANGUAGE=English

# Target branch for merges and PR base
LETS_MERGE_BRANCH=main

# PR flow: github | bitbucket | local
LETS_PR_FLOW=github

# Task tracker adapter: beads | none
LETS_TRACKER=beads

# Worktree launcher: terminal | cmux | tmux | orca
LETS_LAUNCHER=terminal

# Where the workflow rules come from: project | user
LETS_RULES_SCOPE=project

# How the sessions LETS launches start: default | auto | all-in (empty = default)
LETS_LAUNCH_MODE=

# Which actions ask you first: strict | standard | minimal (empty = standard)
LETS_GATES=
```

| Key | Purpose |
|-----|---------|
| `LETS_LANGUAGE` | The language Claude responds in when it isn't clear from your message. An English language name (`English`, `Ukrainian`, `Japanese`, …) regardless of the script it's written in. It covers the conversation only. What the project stores - code, comments, commit messages, docs, task titles and comments, plans, PR titles and descriptions - is in English whatever this is set to; a reply to a person, such as an answer to a reviewer's comment, is written in the language that person used. |
| `LETS_MERGE_BRANCH` | The branch tasks merge into and PRs target. Used wherever LETS would otherwise assume `main`. |
| `LETS_PR_FLOW` | `github` — `/lets:done` pushes and opens a PR via `gh`. `bitbucket` — `/lets:done` pushes and opens a PR via `bbb`; the task stays open until the reviewer merges. `local` — no PR; `/lets:done` merges locally. |
| `LETS_TRACKER` | The task tracker **adapter**: `beads` (default) or `none`. Selects the `.claude/rules/tracker-<name>.md` that `lets init` installs; commands resolve verbs through it. See [trackers.md](trackers.md). |
| `LETS_LAUNCHER` | How `/lets:worktree create` opens a new worktree session: `terminal` (default — prints a `cd … && claude` command), `cmux` (a cmux workspace, macOS only), `tmux` (a tmux window/session, Linux + macOS), or `orca` (an [Orca](https://github.com/stablyai/orca) workspace). A preference, not a guarantee: each falls back to `terminal` when its binary/platform is absent (orca falls back to cmux, then terminal). `orca` is an opt-in addon and the one switch for everything Orca-related — the launcher, card status, `/lets:hub`, the team orca backend and `/lets:handoff --send`; with any other value LETS never looks for an Orca binary. `/lets:init` marks a launcher it finds installed as `(detected)` and never offers cmux on Linux. Picking `orca` makes `lets init` write `orca.yaml` (commit it). See [orca.md](orca.md). |
| `LETS_LAUNCH_MODE` | How the sessions LETS launches - a worker from `/lets:worktree create` or `/lets:team run`, a team's lead - start: `default` (plain `claude`; also what an empty value means), `auto` (`claude --permission-mode auto`) or `all-in` (`claude --permission-mode bypassPermissions` - no harness permission prompts in that session). A `--launch-mode <m>` / `--auto` / `--all-in` flag on the launch beats it. LETS never writes a value on its own (a regen keeps it empty), and `all-in` is only ever your explicit choice - never inferred, never a fallback, never the default; every all-in launch is announced in one line first, and LETS's own questions still follow `LETS_GATES` - a launch mode is never approval. Claude Code holds a message between two sessions when exactly one of them runs in the bypass class, and a session cannot read its own mode - so set this to the class your orchestrator runs in. `/lets:start --main` reminds you when it is unset. You can also set it in `~/.lets/.env` for every project. A session cannot read its own permission class (no env var, no registry field, nothing in SessionStart input - checked 2026-10-12), so LETS cannot detect a mismatch for you. |
| `LETS_GATES` | Which actions ask you first - LETS's own questions, a separate axis from `LETS_LAUNCH_MODE`. `strict`: every commit and confirmation asks, as before gate levels. `standard` (the default): what cannot be undone or leaves this machine for shared state, plus the forks a command asks about. `minimal`: runs to the end - only the rows that ask at every level, plus what only you know. A merge into the merge branch - a PR, a local merge, a trunk push - asks at every level. What each level asks, action by action, is the table in [workflow.md](workflow.md#what-asks-you-first---gate-levels). `/lets:init` asks; an empty or unknown value counts as `standard` (the SessionStart hook says so in a Notice for an unknown one) - never lower. LETS never writes it on its own (a regen keeps it empty, so a `~/.lets/.env` value can apply); a session that tries to lower it hits a hard stop, and a change applies from the next session. |
| `LETS_RULES_SCOPE` | Where this project's workflow rules come from: `project` (its own `.claude/rules/lets-rules.md` copy — the default) or `user` (deliberately no project copy; rules come from the global `~/.claude/rules/lets-rules.md`). Set automatically by `/lets:init` when you pick "Rely on global"; `/lets:update` then leaves the project copy uncreated (`delegated`) instead of restoring it. Any value other than `user` behaves as `project`. |

The first line of the file is `LETS_ENV_VERSION` — that's metadata (which `lets` version last wrote the file), not something you set. Keys you add yourself are preserved across `/lets:init` and `/lets:update`, kept under a `# User-added keys` separator.

> **Not for secrets.** The SessionStart hook injects the `LETS_*` values from this file into Claude's context every session, and the file is world-readable on disk. GitHub auth goes through `gh auth login`; other secrets belong in your OS keychain or a tool-specific credential file (for example `.beads/.env` for beads).

> **Migrating from `config.yaml`:** if a project still has `.lets/config.yaml` from an older version, `/lets:init` migrates it to `.lets/.env` and removes the yaml file (its values now live in `.lets/.env`).

## `~/.lets/.env` — user-level defaults

`lets init --user` (offered by `/lets:init` when the plugin is installed at user scope) writes a machine-global defaults file with the two genuinely personal keys:

| Key | Why it's user-level |
|-----|---------------------|
| `LETS_LANGUAGE` | You speak the same language in every project. |
| `LETS_LAUNCHER` | Terminal-vs-cmux-vs-tmux-vs-Orca is a machine preference, not a project property. (`orca.yaml` is written only when the *project* `.lets/.env` names orca.) |

Per-project keys (`LETS_MERGE_BRANCH`, `LETS_PR_FLOW`, `LETS_TRACKER`) are deliberately not managed here — a global `main` would be wrong in every `master`/`develop` repo. You *can* hand-add them: they're preserved under the `# User-added keys` separator and the hook injects them like any whitelisted key.

**Value resolution** (per key, first match wins):

1. project `.lets/.env`
2. user `~/.lets/.env`
3. `LETS_MERGE_BRANCH` only: the repo's origin default branch (derived by the hook), else `main`; `LETS_GATES` only: `standard` (also for an unknown value)
4. built-in default — applied downstream by the LETS rules/commands, not injected by the hook (the hook skips keys absent from both `.env` files; only `LETS_MERGE_BRANCH` and `LETS_GATES` are hard-defaulted at injection time, per step 3)

The same **not-for-secrets** warning applies — with a bigger blast radius: this file is injected in *every* project you open.

## Forges: GitHub, Bitbucket, local

`LETS_PR_FLOW` decides what `/lets:done` does; PR *review* picks its forge from the PR URL (a bare number uses `LETS_PR_FLOW`).

| | `github` | `bitbucket` | `local` |
|---|---|---|---|
| CLI | `gh` (`gh auth login`) | `bbb` ([bb-bash](https://github.com/restarter/bb-bash); run `bbb help` for its setup) | - |
| `/lets:done` | Push + PR, task stays open until merge | Push + PR, task stays open until the reviewer merges | Local merge, task closed |
| Merge & close after the PR | Yes | No - merged in Bitbucket | - |
| `/lets:review <PR>`, `/lets:check <PR>` | Yes | Yes - summary comment posted via `bbb` | - |
| `/lets:review <PR>` inline comments + approve / request changes | Yes | Yes - via `bbb` | - |
| `/lets:handoff <PR>` | Yes | Yes | - |

An unrecognized `LETS_PR_FLOW` value behaves as `local`, so a typo never leaves `/lets:done` with nowhere to go. Trunk-mode (working on the merge branch) pushes and closes without a PR on any flow. More in **[commands/done.md](commands/done.md)** and **[code-review.md](code-review.md)**.

## File layout

Everything LETS generates lives under `.lets/` (gitignored):

```
.lets/.env              Project settings (the keys above)
.lets/.env.example      Reference defaults (regenerated each `lets init`)
.lets/.env.bak          The previous .env, written before LETS rewrites it (one backup, overwritten each time)
.lets/sessions/         Session snapshots ({date}-{HHMM}-{task-id}-snapshot.md), per-branch task-state files (`.task-<slug>`), and PR-review restore state
.lets/reviews/          Saved review reports ({date}-{HHMM}-{task-id}-review-{local|branch|pr-N|plan}.md)
.lets/plans/            Implementation plans from /lets:plan ({date}-{HHMM}-{task-id}-plan.md) and idea documents from /lets:plan --idea (...-idea.md, never executed)
.lets/handoffs/         Hand-off briefs and the agents' reports - written only by /lets:handoff --codex / --send / --open
.lets/reports/          Reports of the agents a command dispatched, one directory per run
.lets/teams/            Standing-team files, one per callsign
.lets/hooks/            Your optional team-setup / team-teardown scripts
.lets/execution/        PR review state and team records
.lets/cache/            Usage stats and cached data
```

Every artifact name is task-scoped: with no active task the `{task-id}` part becomes `{branch}-{6hex}`, and a second file with the same name gets a `-vN` suffix instead of overwriting the first - `.lets/` is one directory shared by all worktrees of the repo.

Interactive worktrees live in `.worktrees/` at the project root (also gitignored).

The workflow rules are the exception — they live outside `.lets/` because they're part of Claude Code's project-instructions channel:

```
.claude/rules/lets-rules.md     Workflow rules — copied from the plugin by /lets:init, re-synced by /lets:update
.claude/rules/tracker-<name>.md        The active tracker adapter — installed by /lets:init, re-synced by /lets:update; managed, don't edit
.claude/rules/tracker-<name>.board.md  Your board profile for that tracker — yours: scaffolded once, never overwritten
orca.yaml                       Orca hooks (adopt on create, release on archive) — written only when LETS_LAUNCHER=orca
~/.claude/rules/lets-rules.md   Global rules (user-scope install) — first written by `lets init --user`, then kept current by the session hook
~/.lets/.env                    User-level defaults (language, launcher) — see above
```

Don't edit either `lets-rules.md` copy by hand — they're managed copies, rewritten on the next sync. The global copy is refreshed at every session start; a hand-edited global copy is saved to `lets-rules.md.bak[-N]` first, so put your own rules in a separate `.md` file. If you're customizing the plugin itself, edit `plugins/lets/rules/lets-rules.md` instead — see [`CONTRIBUTING.md`](../CONTRIBUTING.md).

## Setup order: `lets init`, then `bd init`

Run `/lets:init` first — it offers `bd init` if both `lets` and `bd` are on `$PATH`; you can also run `bd init` manually afterwards. The two tools touch different files:

- **`lets init`** writes only LETS-owned `.gitignore` entries that git does not already ignore (`.lets/`, `.worktrees/`, and `.mcp.json` unless git tracks it (then a warn step says so) — it can carry a tracker adapter's secret token), creates the `.lets/` layout and `.lets/.env`, copies `.claude/rules/lets-rules.md`, and sets the statusline in `.claude/settings.json` - or in your personal `.claude/settings.local.json` when git tracks `settings.json` or the local file already holds the statusline, so a shared file is never rewritten. When init changes a `.gitignore` git tracks, a warn step asks you to commit it.
- **`bd init`** adds its own `.gitignore` entries (`.beads/...`, `issues.jsonl`, `.beads-credential-key`), installs a project-scoped SessionStart + PreCompact hook block into `.claude/settings.json`, and creates `CLAUDE.md` / `AGENTS.md` if they don't exist yet.

> **Known quirk:** bd's project-scoped hooks run `bd prime` on SessionStart and PreCompact, beside the plugin's SessionStart hook. That output is beads' own workflow context, not the LETS rules - harmless.

For a shared task database across a team, `bd init --server --database=<name>` connects to a Dolt remote — see `scripts/remote/dolt/README.md` in this repo and the beads docs.

## Dependencies

| Dependency | Required | Purpose |
|------------|----------|---------|
| [Claude Code](https://claude.com/claude-code) | Yes | The AI coding agent LETS plugs into |
| [git](https://git-scm.com/) | Yes | Version control, branching, worktrees |
| [beads](https://github.com/steveyegge/beads) | Default tracker | Task tracking (Claude Code plugin / `bd` CLI); not needed with `LETS_TRACKER=none` or your own adapter |
| [gh](https://cli.github.com/) | Optional | GitHub PR workflow (`LETS_PR_FLOW=github`) and `/lets:review <PR>` posting |
| [bb-bash](https://github.com/restarter/bb-bash) (`bbb`) | Optional | Bitbucket PR workflow (`LETS_PR_FLOW=bitbucket`) and Bitbucket PR review |
| [Codex CLI](https://github.com/openai/codex) (`codex`) | Optional | `/lets:handoff --codex` |
| cmux / tmux / [Orca](https://github.com/stablyai/orca) | Optional | The worktree launcher you name in `LETS_LAUNCHER`; each falls back to the terminal when absent |

Installing the `lets` binary itself: see **[installation.md](installation.md)**.

## See also

- **[installation.md](installation.md)** — installing the binary and the plugin
- **[tasks.md](tasks.md)** — beads and the task workflow
- **[commands.md](commands.md)** — `/lets:init`, `/lets:update`
