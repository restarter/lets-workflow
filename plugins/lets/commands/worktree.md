---
description: Worktree lifecycle management - create, list, remove, info on interactive worktrees
argument-hint: "[create <name|task-id> [--branch <ref>] [--attach|--new-branch] [--flow plan|plan-workflow] [--launch-mode default|auto|all-in] [--auto] [--all-in] [--orca|--cmux|--tmux]|create --team [<callsign>] --area <a> [--lead-name <n>] [--launch-mode default|auto|all-in] [--auto] [--all-in] [--orca|--cmux|--tmux]|list|info|remove <name>]"
---

# Worktree Management

Thin dispatcher for interactive parallel worktrees. All filesystem/git work lives in the Go subcommand `lets worktree` (`cli/internal/worktreecmd/`); this skill captures user intent via `AskUserQuestion`, shells out with `--json`, and renders the result.

**Interactive worktrees only.** Agent worktrees (`isolation: worktree`) use native Claude Code behavior — not this command.

> **IMPORTANT:** When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`) and call it as specified - the step's own level branch decides whether it asks at all. Never skip a call a step makes, never substitute a default answer of your own.

## Step 1: Determine Subcommand

**If argument provided** (e.g., `/lets:worktree create auth-feature`), parse it:
- `create --team [<callsign>] --area <a>` -> go to **Create a team** (a standing team's worktree and its lead). Strip `--team`, the optional `<callsign>`, `--area <a>`, `--lead-name <n>` (the lead's session name, carried to T1 and T3), the launcher overrides (`--orca` / `--no-orca` / `--cmux` / `--no-cmux` / `--tmux` / `--no-tmux`) and the launch-mode flags (`--launch-mode <m>` / `--auto` / `--all-in` - the lead's **Launch mode** below). **Refused** with one line, then stop: together with `--flow` (a team's lead starts interactively, on no flow), and from inside a worktree.
- `create <name>` -> go to Create. **First strip any `--orca` / `--no-orca` / `--cmux` / `--no-cmux` / `--tmux` / `--no-tmux` / `--launch-mode <m>` / `--auto` / `--all-in` / `--flow <value>` / `--branch <ref>` / `--title-file <path>` token** out of the argument and carry them as overrides (`--orca`/`--no-orca` = the Orca launcher, Step C0; `--cmux`/`--no-cmux`/`--tmux`/`--no-tmux` = launcher; `--launch-mode` / `--auto` / `--all-in` = the **Launch mode** below; `--flow plan|plan-workflow` = which command the launch lands in — all for Steps C0 / C3.5; `--branch <ref>` decouples the attached/created branch from the dir name — Step C2; `--title-file <path>` = a file holding the task title, passed by `take-task` so the branch name is derived in Go — Step C1). Bind the remainder as `<name>` (so `create auth --flow plan-workflow --auto` => name `auth`, not the flags; `create pwa-46696 --branch feature/pwa-46696` => name `pwa-46696`, branch `feature/pwa-46696`). A `<name>` that is a bare task id (it passes the detect-task id gate and `take-task` sent it) means **From task** in Step C1 with that id.
- `list` -> go to List
- `remove <name>` -> go to Remove
- `info` -> go to Info

**If no argument**, Ask: input - use **AskUserQuestion**:

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "What do you want to do with worktrees?",
    header: "Action",
    options: [
      { label: "Create", description: "Create a new worktree for parallel work" },
      { label: "List", description: "Show all active worktrees" },
      { label: "Remove", description: "Remove a worktree and clean up" },
      { label: "Info", description: "Show current worktree status" }
    ],
    multiSelect: false
  }]
)
```

---

## Create

Create an interactive worktree. The Go subcommand owns the guard, name validation, `.gitignore` ensure, `git worktree add`, symlinks (`.lets/` and the tracker adapter's declared store links), verify, and rollback. The skill drives the user choices.

Optional launcher override on the argument: `--orca` / `--no-orca` / `--cmux` / `--no-cmux` / `--tmux` / `--no-tmux` force the launcher for this run (otherwise `$LETS_LAUNCHER` decides — Orca in Step C0, the others in Step C3.5).

**Launch mode** (lets-d3wu3). How every session this command launches starts - `{launch_cmd}` below is `claude` rendered for it:

| mode | `{launch_cmd}` |
|---|---|
| `default` | `claude` |
| `auto` | `claude --permission-mode auto` (auto-approves low-risk work; LETS AUTO MODE rules still gate push / PR / close / external) |
| `all-in` | `claude --permission-mode bypassPermissions` (no harness permission prompts in that session) |

Resolve it once: a flag the user typed in this turn - `--launch-mode <m>`, `--auto` (= `auto`) or `--all-in` (= `all-in`) - beats `LETS_LAUNCH_MODE`, read through Go: `lets worktree info --json` -> `launch_mode` (`value`, `source` = `project` | `user` | `unset`, `valid`); neither set -> `default`. With no launch-mode flag typed in this turn, `launch_mode.valid=false` (a hand-edited value outside default | auto | all-in) -> `default`, plus one line "LETS_LAUNCH_MODE=<value> is not default | auto | all-in; launching in default"; with a typed flag the flag's mode applies and the invalid value is only named: "LETS_LAUNCH_MODE=<value> is not default | auto | all-in; ignored for the typed flag". The mode's **source** is the flag (`--all-in flag`, `--auto flag`, `--launch-mode flag`) or the file: `LETS_LAUNCH_MODE in .lets/.env` (`source=project`), `LETS_LAUNCH_MODE in ~/.lets/.env` (`source=user`). `all-in` is explicit only: such a flag, or `LETS_LAUNCH_MODE=all-in` the owner set - never inferred, never a fallback, never the default. Before EVERY `all-in` launch, print one line, then launch: "launching <name> with all-in (bypassPermissions; source: <source>): no harness permission prompts in that session; LETS gates (push, PR, merge, close, peer sends) still ask" (`<name>` = the session, slug or worktree being opened; `<source>` = the mode's source, or, for a team's lead on Reopen, the key T5 launches: `team file orca_agent` on the orca launcher, `team file agent_command` otherwise). The LETS gates are prompt discipline and are unchanged; `crossSessionInbound` is never written. The harness holds a cross-session message only when exactly ONE side runs in the bypass class (`default` and `auto` are one class, `all-in` the other), and a session cannot read its own class (a Bash call's env and its registry row carry no permission mode), so the rule is: set `LETS_LAUNCH_MODE` to the class your orchestrator runs in. Applies to the launcher paths in Step C3.5 / C4 and to a team's lead (Step T3).

Optional `--flow plan|plan-workflow`: which `/lets:*` command the spawned session lands in. `--flow` ONLY swaps the launch `--command` string — all other steering stays in the tracker task (the launch stays uniform/reproducible). Default (no `--flow`) → `/lets:start <id>` (today's behavior). `--flow plan` → `/lets:plan <id>` (interactive planning in the worktree; the human drives). `--flow plan-workflow` → `/lets:plan-workflow <id>` (autonomous planning). Because only the command string changes, `--flow` is **launcher-agnostic** — the cmux (C3.5) and terminal (C4) paths both inherit it (so does the future tmux launcher). Composes orthogonally with `--auto`. Requires a known task id; on a **taskless** worktree, ignore `--flow` with a one-line note (and `taskless + --flow + --auto` collapses to the existing taskless `--auto` path, `claude --permission-mode auto`). **plan-workflow is PREVIEW** (needs Claude Code ≥ 2.1.154 / paid / Dynamic Workflows) — the launch string can't probe that, so the launched `/lets:plan-workflow` is responsible: if the Workflow tool is unavailable it prints the standard PREVIEW-unavailable message and the operator re-runs `--flow plan`.

**Orchestrator binding.** When this session is an orchestrator, every worker it spawns is bound to it and named so it can be addressed. Before building a launch command (C0's terminal `--command`, C3.5's cmux / tmux `--command`, C4's printed terminal command), run `lets peers orchestrator --session "$CLAUDE_CODE_SESSION_ID" --json` and `lets peers who --json`. When the orchestrator envelope carries a non-null `self_record` (this session's own recorded name - not `source`, which answers whom this session's messages go to):
- **Binding.** Append ` --orc="<self_record.name>"` to the slash command of the first line - `/lets:start <id> --orc="<name>"`, and the `--flow` forms `/lets:plan <id> --orc="<name>"` / `/lets:plan-workflow <id> --orc="<name>"` (the spawned command strips it before its task-id test). The name comes from the registry through Go, so it already passed the name grammar; inside the single-quoted launch string it stays double-quoted.
- **Worker name.** The launched `claude` also gets `--name '<repo_slug>-<task-id>'` (`repo_slug` from the `who` envelope), the address the orchestrator sends to - e.g. `claude --name 'lets-workflow-lets-abc' --permission-mode auto '/lets:plan-workflow lets-abc --orc="MAIN PWA"'`. It goes into the C0 Call 3 terminal command, the C3.5 cmux / tmux `--command` and the C4 printed command. A name that fails the peer-name grammar (words of letters, digits, `.`, `_`, `-`, single spaces, at most 64) -> no `--name`, one line naming it.

A null `self_record`, a taskless worktree, or no binary -> the launch command is unchanged.

### Step C1: Get Name

If name not provided via argument, Ask: input - use **AskUserQuestion**:

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Name for the worktree? (lowercase, no spaces - used for directory and branch)",
    header: "NameMode",
    options: [
      { label: "From task", description: "Auto-generate from the current or a selected tracker task" },
      { label: "Custom", description: "Enter a custom name" }
    ],
    multiSelect: false
  }]
)
```

**From task:** Show the tracker's `ready` view (top 5) and let user pick a task or use the current in-progress task (skipped when `take-task` already passed the id). The id goes through the detect-task id gate. Go derives the names, markdown never slugifies by eye: write the task title with the Write tool to `.lets/cache/title-<session6>.txt` (6 = first chars of `$CLAUDE_CODE_SESSION_ID`; reuse a passed `--title-file`), then

```bash
lets worktree branch-name --task '<task-id>' --title-file '<title-file>' --worktree --plugin-root "${CLAUDE_PLUGIN_ROOT}" --json
```

Take `branch` (the adapter's `worktree-branch:` shape, default `worktree-<task-id>-<slug>`) as `$BRANCH_REF` and the `dir` field as the dir `<name>` (e.g. `lets-hpi.3-worktree-start`) - never hand-built from the id and `slug`: Go lowers and hash-suffixes an id that is not a valid worktree name (an uppercase id). With the default templates these are exactly today's names. Print each `warn` step's `message` from `steps[]` as one line. On `ok=false` surface `error.message` and stop.

**Custom:** Use provided text. Slugify: lowercase, spaces to hyphens, remove special chars, max 50 chars (the Go validator allows up to 64; the skill pre-truncates to 50 to leave headroom for `worktree-` prefixes and tmux pane labels). `lets worktree create` will reject invalid names with exit 2.

**Slash branch (git-flow / Bitbucket refs).** The dir NAME must not contain `/` (it's a directory + the validator forbids it). If the user names a branch ref that contains `/` (e.g. `feature/pwa-46696`, `bugfix/x`) — or passed `--branch <ref>` on the argument — **decouple the two**: derive a slash-free dir name (replace `/` with `-`, e.g. `feature/pwa-46696` -> `feature-pwa-46696`, or just the trailing segment `pwa-46696`) and pass the original ref via `--branch` in Step C2. The Go subcommand attaches to (or creates) that ref verbatim while the worktree dir keeps the sanitized name (lets-x5ucf).

### Step C0: Orca launcher (after C1, before C2)

Resolve the launcher: an explicit `--orca` / `--no-orca` override, else `$LETS_LAUNCHER`. Anything but orca -> go to C2 unchanged.

**orca** (`$LETS_LAUNCHER=orca` or `--orca`): Orca creates the worktree, LETS adopts it, then Orca opens Claude in a terminal there - so this session never moves into it - do NOT ask Step C3; "Switch to worktree" would behave exactly like "Stay on current branch". Three calls, in order; no agent runs before the worktree is linked.

- **Name.** Orca turns `/` into `-` in `--name` and has no branch option (spike 1.0), so pass the `/`-free `<task-id>-<slug>` (same `lets worktree branch-name` call as C1, without `--worktree`; use its `slug`, print its `warn` steps as in C1). Say in one line: "Orca names the branch after the worktree: `<task-id>-<slug>`; `lets worktree adopt` recognizes that shape". Adopt runs here, so Orca's setup hook is not needed (`--setup skip`); the `orca.yaml` archive hook (`lets worktree release`) and the Orca card phase updates keep working - the worktree is Orca's. Taskless: the custom `<name>`.
- **Slash command.** `/lets:start <task-id>`; `--flow plan` -> `/lets:plan <task-id>`, `--flow plan-workflow` -> `/lets:plan-workflow <task-id>`; an orchestrator's binding appends ` --orc="<name>"` (Orchestrator binding above). Taskless: `/lets:start`.

**Call 1 - Orca creates the worktree, no agent:**

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
lets orca open --repo "$LETS_PROJECT_ROOT" --name '<task-id>-<slug>' --no-agent --json
```

- `ok=false` with `error.kind` `create_ambiguous` or `agent_terminal_present` -> print `error.message` and stop: no fallback, no adopt, no terminal (the worktree, if any, stays at `{launch.path}` for the user to inspect - a fallback would make a second checkout or a second agent).
- `launched=true` -> Call 2.
- `reason=already_open` -> an Orca worktree with this name is already open at `{launch.path}`: tell the user to switch to its card in Orca (or re-run with `--force` on `lets orca open`) and stop.
- any other `reason` (`orca_not_found`, `orca_app_not_running`, `orca_capability_missing`, `orca_error`, ...) -> one line naming it, then continue at C2 with the non-orca chain: C3.5 uses **cmux** when `uname -s` is `Darwin` and `command -v cmux` succeeds, else **terminal**.

**Call 2 - LETS links it:**

```bash
lets worktree adopt --dir "{launch.path}" --plugin-root "${CLAUDE_PLUGIN_ROOT}" --task '<task-id>' --json
```

Taskless: no `--task`. Print each `warn` step's `message` as one line (store links, `.worktreeinclude`, adapter advice). `ok=false` -> print `error.kind` and `error.remediation` and stop - the Orca worktree stays; never fall back to a second worktree. Call 1 passed `--setup skip`, so a project-owned setup script did not run either: when `$LETS_PROJECT_ROOT/orca.yaml` exists and its first line is not the LETS marker (`# lets:managed orca.yaml ...`), print one line - its setup script did not run for this worktree; run it there by hand.

**Call 3 - Claude in an Orca terminal there**, the command crossing through a quoted heredoc as the team lead launch does:

```bash
CMD=$(cat <<'EOF'
{launch_cmd} '<slash command>'
EOF
)
lets orca terminal --worktree "{launch.path}" --title '<task-id>' --command "$CMD" --json
```

The launch mode applies through `{launch_cmd}` (an `all-in` launch prints the announce line first). An orchestrator's spawn adds the worker name and the binding (Orchestrator binding above) - e.g. `{launch_cmd} --name '<repo_slug>-<task-id>' '/lets:start <task-id> --orc="<name>"'`. Taskless: `--title '<name>'`. `terminal.launched=true` -> Step C4 "orca" block. Done - no C2, C3 or C3.5. `launched=false` -> print its `fallback_command` for the user, prefixed with one line naming `reason` - never a second worktree.

`--no-orca` (the `fallback_command` Call 1 returns) skips this step and uses the same cmux-else-terminal chain.

> **Keep in sync:** the three calls mirror `orcacmd.Open` (`cli/internal/orcacmd/open.go`, `--no-agent`), `worktreecmd.Adopt` and `orcacmd.OpenTerminal`. Render whatever each envelope reports; only `create_ambiguous` / `agent_terminal_present` and a failed adopt stop without a fallback.

### Step C2: Create

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
cd "$LETS_PROJECT_ROOT"
lets worktree create "$NAME" --plugin-root "${CLAUDE_PLUGIN_ROOT}" --json
# From task (C1) or a slash branch ref decoupled from the dir name (Step C1 "Slash branch"):
#   lets worktree create "$DIR_NAME" --branch "$BRANCH_REF" --plugin-root "${CLAUDE_PLUGIN_ROOT}" --json
```

The Go subcommand auto-detects attach vs new-branch: if `refs/heads/<NAME>` exists, attaches to it; otherwise creates `worktree-<NAME>` from the base Go resolves: `<remote>/{LETS_MERGE_BRANCH}` after a bounded fetch when a remote is configured (never the local one then), the local `{LETS_MERGE_BRANCH}` with a notice when none is; `--base <ref>` is used exactly as given. A base refusal is `ok=false` with exit 31 (`no_remote_base`, `remote_ambiguous`) or 13 `base_ref_missing` when no remote is configured and there is no local `{LETS_MERGE_BRANCH}`, and its remediation. Pass `--attach` or `--new-branch` to force a mode. **Pass `--branch <ref>`** to attach/create a branch whose ref differs from the dir `<NAME>` — required for git-flow refs containing `/` (e.g. `feature/x`) and for the C1 task branch; the ref is used verbatim (no `worktree-` prefix) while the dir keeps `<NAME>`. Pass `--switch-main-if-needed` to auto-switch main when attaching its current branch (refuses on dirty/mid-rebase tree). Pass `--no-symlink-lets` or `--no-store-links` to skip `.lets` or the declared store links. `--plugin-root` lets Go read the tracker adapter from the plugin when the installed copy predates its `## Worktree` section.

Parse the JSON. On `ok=false`, surface `error.message` and `error.remediation` to the user; if `rollback.residual` is non-empty, list the paths so the user can clean up.

### Step C3: Ask Where to Continue

Ask: choice
```
AskUserQuestion(
  questions=[{
    question: "Worktree created. Where do you want to continue?",
    header: "Continue",
    options: [
      { label: "Stay on current branch (Recommended)", description: "Keep working here. Open worktree in a new terminal." },
      { label: "Switch to worktree", description: "Continue in this session inside the worktree" }
    ],
    multiSelect: false
  }]
)
```

**Stay on current branch:** open the worktree elsewhere via the launcher (Step C3.5).
**Switch to worktree:** Stay in worktree dir, then suggest `/lets:start`.

### Step C3.5: Launcher (Stay-on-current-branch only)

Decide how to open the worktree. Resolve in this order:

1. Explicit override on the command argument: `--cmux`/`--tmux` force that launcher, `--no-cmux`/`--no-tmux` force terminal.
2. Else `$LETS_LAUNCHER` from injected LETS Config (`terminal` default | `cmux` | `tmux` | `orca`).
3. `orca` reaches this step only after Step C0 fell back (or `--no-orca`): use `cmux` when `uname -s` is `Darwin` and `command -v cmux` succeeds, else `terminal`.
4. An unrecognized `$LETS_LAUNCHER` value → use `terminal` and print one line naming the bad value (`lets init --launcher` rejects these, but `.lets/.env` is hand-editable).

**terminal** (default / `--no-cmux` / `--no-tmux`): print the new-terminal command (Step C4 "terminal" block) — unchanged behavior.

**cmux** (`$LETS_LAUNCHER=cmux` or `--cmux`): derive the workspace **slug** from the task title **per the `/rename` slug rule in `/lets:start` Step 7** — that spec is the single source of truth; don't re-paraphrase it here (e.g. **Integrate cmux as parallel-worktree launcher** → `cmux-launcher`). Also stamp the workspace **description** with `{task-id} · {task-title}` (the FULL task title — the description/tooltip has no width budget like the `--name` slug does), so each running session self-identifies which task it belongs to. Then:

```bash
lets cmux open "{worktree.path}" --name "{slug}" --description "{task-id} · {task-title}" --command "claude '/lets:start {task-id}'" --json
```

**Launch mode:** the launched `claude` is `{launch_cmd}` — e.g. `auto` -> `--command "claude --permission-mode auto '/lets:start {task-id}'"`, `all-in` -> `--command "claude --permission-mode bypassPermissions '/lets:start {task-id}'"`, after the all-in announce line. `default` leaves the command as shown.

**`--flow`:** when a `--flow` override was passed, the `/lets:start {task-id}` inside the `--command` is replaced by the flow's command — `--flow plan` → `'/lets:plan {task-id}'`, `--flow plan-workflow` → `'/lets:plan-workflow {task-id}'` — composing with the launch mode (e.g. `--command "claude --permission-mode auto '/lets:plan-workflow {task-id}'"`). Only the command string changes; the `lets cmux open` flags are otherwise identical. Requires a task id (a taskless worktree has no `{task-id}` to plan — ignore `--flow` and keep the taskless `--command "{launch_cmd} '/lets:start'"`).

**Taskless worktree** (custom name, no tracker task): the launch lands in a bare `/lets:start` — use `--command "{launch_cmd} '/lets:start'"` and derive `{slug}` from the worktree name; **also drop `--description`** (no task id to stamp — the `--name` slug is identity enough). Only emit `/lets:start {task-id}` and `--description` when a task id is actually known.

Parse the `launch` block:
- `launched=true` → "Opened cmux workspace **{workspace_name}**" (Step C4 "cmux" block).
- `launched=false`, `reason=already_open` → a cmux workspace (**{existing_ref} {existing_title}**) already targets this worktree. Don't spawn a duplicate (one live session per worktree) — tell the user to switch to it, or re-run with `--force` to override.
- `launched=false`, other `reason` (cmux not found / not macOS / cmux error) → render `fallback_command` with a one-line note naming `reason` — same as the terminal block but prefixed with the reason.

> **Keep in sync:** the slug rule is sourced from `/lets:start` Step 7 by pointer (not copied — one authoritative definition); the description-stamp + launched/fallback contract mirrors `cmuxcmd.Open` (`cli/internal/cmuxcmd/open.go`). The Go layer never hard-fails — always render whatever `launch` reports.

**tmux** (`$LETS_LAUNCHER=tmux` or `--tmux`): derive the **slug** from the task title **per the `/rename` slug rule in `/lets:start` Step 7** (single source of truth). Then:

```bash
lets tmux open "{worktree.path}" --name "{slug}" --description "{task-id} · {task-title}" --command "claude '/lets:start {task-id}'" --json
```

The launch mode and `--flow` compose exactly as in the cmux branch — they only change the `--command` string; an `all-in` launch prints the announce line first.

**`--description` is stored, not displayed** (unlike cmux, where it shows in `workspace list --json`). tmux has no tooltip and its window name IS the status line, so the description is stamped into the `@lets_task` window option; the window name stays the short slug. Don't promise the user a visible label for it.

**Taskless worktree:** `--command "{launch_cmd} '/lets:start'"`, slug from the worktree name, and drop `--description`.

Parse the `launch` block:
- `launched=true`, `in_existing_session=true` (called from inside tmux) → "Opened tmux window **{target}**" — no attach needed.
- `launched=true`, `in_existing_session=false` → "Created detached tmux session **{workspace_name}** ({target})" + `attach_command`.
- `launched=false`, `reason=already_open` → a tmux pane (**{existing_target} {existing_title}**) already lives at this worktree. Don't spawn a duplicate; tell the user to switch to it, or re-run with `--force`.
- `launched=false`, other `reason` (`tmux_not_found` / `tmux_error`) → render `fallback_command` prefixed with a one-line note naming `reason`.

> **Keep in sync:** the launched/fallback contract mirrors `tmuxcmd.Open` (`cli/internal/tmuxcmd/open.go`); the slug rule is sourced from `/lets:start` Step 7 by pointer.

**Launch-mode scope (where it does NOT apply):** the launch mode only affects the **stay-on-current-branch launcher paths** (this Step C3.5 cmux / tmux call + the Step C4 terminal block) — the paths that emit a `claude` launch command. If the user picked **"Switch to worktree"** (Step C3 option 2), there is no launch command (the session continues in-place and only suggests `/lets:start`); when a launch-mode flag was passed with that choice, surface one line — "the launch mode applies only when opening the worktree in a separate session — re-launch with `{launch_cmd}` if you want it here." Do NOT silently drop it.

### Step C4: Output

Use the JSON envelope's `worktree` block (`path`, `branch`, `branch_mode`, `lets_symlinked`, `store_linked`, `store_links[]` - each `{path, linked}`). Render `store_links[]` paths after `store=`; an adapter that declares no links (e.g. `none`) shows `store=-`.

**If staying on current branch (terminal launcher):**

```
Worktree created: {worktree.path}
Branch: {worktree.branch} ({worktree.branch_mode})
Symlinks: lets={worktree.lets_symlinked} store={worktree.store_linked} ({store_links[].path})

Open a new terminal for the worktree:

```bash
cd {worktree.path} && claude
```

┌─ LETS ──────────────────────────┐
│  Continue?  /lets:start         │
│  List?      /lets:worktree list │
└─────────────────────────────────┘
```

(The printed command is `cd {worktree.path} && {launch_cmd}` - `claude` in the `default` mode; an `all-in` one is preceded by the announce line. When `--flow` was passed, the launched command carries the flow's slash command — e.g. `cd {worktree.path} && claude --permission-mode auto '/lets:plan-workflow {task-id}'` — same string the cmux path uses, since `--flow` only swaps the command. An orchestrator's spawn adds the worker name and the binding (the Orchestrator binding above) - e.g. `cd {worktree.path} && {launch_cmd} --name '<repo_slug>-{task-id}' '/lets:start {task-id} --orc="<name>"'`. Taskless: `cd {worktree.path} && {launch_cmd} '/lets:start'`.)

**If staying on current branch (cmux launcher, `launched=true`):**

```
Worktree created: {worktree.path}
Branch: {worktree.branch} ({worktree.branch_mode})
Symlinks: lets={worktree.lets_symlinked} store={worktree.store_linked} ({store_links[].path})

Opened cmux workspace {launch.workspace_name} → it's running `claude '/lets:start {task-id}'`.

┌─ LETS ──────────────────────────┐
│  List?  /lets:worktree list     │
└─────────────────────────────────┘
```

On `launched=false` (cmux absent / not macOS / cmux error), fall back to the terminal block above, prefixed with a one-line `{launch.reason}` note and the `{launch.fallback_command}`.

**If staying on current branch (tmux launcher, `launched=true`):**

```
Worktree created: {worktree.path}
Branch: {worktree.branch} ({worktree.branch_mode})
Symlinks: lets={worktree.lets_symlinked} store={worktree.store_linked} ({store_links[].path})

Opened tmux session {launch.workspace_name} ({launch.target}) → running `claude '/lets:start {task-id}'`.
Attach from a terminal:  {launch.attach_command}
(Launched from inside tmux? It's a new window {launch.target} in your current session — no attach needed.)

┌─ LETS ──────────────────────────┐
│  List?  /lets:worktree list     │
└─────────────────────────────────┘
```

On `launched=false` (tmux absent / tmux error), fall back to the terminal block above, prefixed with a one-line `{launch.reason}` note and `{launch.fallback_command}`.

Recommended scripted idiom (e.g. tmux composition):

```bash
WT=$(lets worktree create my-feature --print-cd) || exit 1
cd "$WT" && claude
```

**Orca launcher (Step C0, all three calls succeeded):**

```
Orca worktree created: {launch.path}
Branch: {launch.branch}

LETS linked `.lets` and the tracker store (`lets worktree adopt`), then Orca opened Claude there in terminal {terminal.handle} with `{slash command}`.

┌─ LETS ──────────────────────────┐
│  List?  /lets:worktree list     │
└─────────────────────────────────┘
```

**If switching to worktree:**

```
Worktree created: {worktree.path}
Branch: {worktree.branch} ({worktree.branch_mode})
Symlinks: lets={worktree.lets_symlinked} store={worktree.store_linked} ({store_links[].path})

┌─ LETS ──────────────────────────┐
│  Start?  /lets:start            │
│  Info?   /lets:worktree info    │
└─────────────────────────────────┘
```

---

## Create a team

A standing team's worktree `team_<c>` on branch `team_<c>` (`<c>` = the callsign), its team file `.lets/teams/<c>.md`, and ONE session: the lead, named `<lead_name>` - `<c>-lead` for a new team, `<repo>-<c>-lead` when a live session or another team file of this repo already holds that name, or the owner's `--lead-name` - which the team file records as its `lead_name`. On the orca launcher with Orca running, Orca creates the worktree (so Orca registers it) and opens the lead's terminal (Step T2-orca); every other launcher, and orca when Orca is not running, gets the worktree from Go (Step T2) and a launcher only opens the lead. Members are spawned later by the lead (`/lets:team spawn`).

### Step T1: Callsign

A `<callsign>` on the argument is used as given. Otherwise:

```bash
lets worktree team-init --suggest-callsign --json
```

Offer its `callsign` and its `lead_name`; the owner accepts it or types another (a callsign is `[a-z0-9-]`, 1-40 characters, not `run-*`). `--area <a>` is required: missing -> Ask: input - ask in words for one line on what the team owns.

Before anything is created, check the callsign - a given one and a suggested one alike; it writes nothing:

```bash
lets worktree team-init --check --callsign '<c>' --lead-name '<n>' --json
```

`--lead-name '<n>'` only when the owner gave `--lead-name` - leave it out otherwise (single-quoted, a `'` inside written `'\''`). `team_exists` (27) -> the callsign has a team file: its worktree is on disk -> "Reopen a team" below; otherwise (a disbanded team keeps its file as history) pick another callsign. `callsign_live` (34) or a usage error (2) -> pick another callsign. `lead_name_live` / `lead_name_taken` (34) -> the given lead name is held by a live session / recorded by another team file: pick another lead name or drop `--lead-name`. `lead_name_invalid` (2) -> show the message and ask for another lead name. Only an `ok=true` goes on to T2; read its `lead_name` (and print its `warn` step - it names the fallback to the repo-prefixed name) - `<lead_name>` below.

### Step T2-orca: Create the worktree through Orca

Only when the launcher resolves to orca (as in Step C3.5); T1's `--check` already passed. Then, from the main checkout:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
cd "$LETS_PROJECT_ROOT"
lets orca team-create --name "team_<c>" --json
```

By `team.state`:

- `not_attempted` (Orca absent or not running, or its ps failed, or the base did not resolve - `team.reason` `no_remote_base` / `remote_ambiguous` / `base_ref_missing`, which Step T2 then reports with its fix) -> one line with `team.reason`, then Step T2 (Go); T5 then resolves the lead's launcher as C3.5's orca fallback (cmux, else terminal).
- `already_exists` -> "Reopen a team" below.
- `created` -> first link it, the step Orca's `orca.yaml` would have run (the `team_` prefix keeps adopt from deriving a task id):

  ```bash
  lets worktree adopt --dir "<team.path>" --plugin-root "${CLAUDE_PLUGIN_ROOT}" --json
  ```

  `ok=false` -> stop. Show `team.terminals[]` titles in one line ("Orca opened: <titles>; a command a repo default starts there runs before the setup hook"), then Step T3 with `<path>` = `team.path`; T5 uses `lets orca terminal`.
- `create_ambiguous` (11) / `create_failed` (12) -> stop: show `error.message` and the path if any, and name the check - `orca worktree ps` and `git worktree list`. NEVER Step T2 after this - a create was attempted; retrying with `--no-orca` is the owner's choice.
- `team_worktree_mismatch` (13) / `agent_terminal_present` (14) -> stop: show expected vs actual, or the terminal, and say the worktree stays; `/lets:team disband <c>` (or `lets orca team-remove`) removes it through Orca.

### Step T2: Create the worktree (Go)

Go resolves the base: `<remote>/{LETS_MERGE_BRANCH}` after a bounded fetch when a remote is configured, the local `{LETS_MERGE_BRANCH}` with a notice when none is; a base refusal (31 `no_remote_base` / `remote_ambiguous`, 13 `base_ref_missing`) is `ok=false` below. Then:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
cd "$LETS_PROJECT_ROOT"
lets worktree create "team_<c>" --branch "team_<c>" --new-branch --plugin-root "${CLAUDE_PLUGIN_ROOT}" --json
```

`ok=false` -> surface `error.message` and `error.remediation`, and stop. Assert, then go on: `worktree.path` ends in `/team_<c>`, and `git -C "<path>" branch --show-current` prints `team_<c>`; anything else -> stop and show both.

### Step T3: Team file

```bash
lets worktree team-init --callsign '<c>' --area '<a>' --worktree "<path>" --launch-mode '<mode>' --lead-name '<n>' --plugin-root "${CLAUDE_PLUGIN_ROOT}" --json
```

`--lead-name '<n>'` exactly as in T1. `team_exists` (27), `callsign_live` or `lead_name_live` / `lead_name_taken` (34) here means another writer took the callsign or the lead name after the T1 check (a race): say so and stop, and name the cleanup of the worktree T2 created - `/lets:worktree remove team_<c>`. `<mode>` is the resolved **Launch mode** (above): team-init renders it into `agent_command` and `orca_agent` (`default` -> `claude`, `auto` / `all-in` -> `claude --permission-mode auto` / `bypassPermissions`); an owner who later edits `agent_command` by hand keeps that value. Read `agent_command` and `orca_agent` from the written file's frontmatter; `<lead_name>` is the envelope's `lead_name` (the file records the same). Go classifies what it wrote: `launch_class` / `launch_warnings` for `agent_command`, `orca_launch_class` / `orca_launch_warnings` for `orca_agent` - T5 announces from them.

### Step T4: Setup hook

The hook point is `.lets/hooks/team-setup` in the main checkout. Absent, or not executable -> one line naming the hook point, and go on to T5.

Present -> show its path and the whole hook when it is 40 lines or fewer; a longer one shows its first 20 lines and "{N} more lines", and the gate adds "Show the rest" - approving lines nobody saw defeats the gate:

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Run the team setup hook {hook path} in {path}?",
    header: "Setup hook",
    options: [
      { label: "Run it (Recommended)", description: "Runs in the team worktree; its output fills the team file's Workspace" },
      { label: "Show the rest", description: "Print the whole hook, then ask this again" },  /* only when the hook was cut */
      { label: "Skip", description: "Launch the lead without it; Workspace stays unfilled" }
    ],
    multiSelect: false
  }]
)
```

The hook runs only after that yes: cwd = the team worktree, env `TEAM_CALLSIGN=<c>`, `TEAM_WORKTREE=<path>`, `TEAM_FILE=<team file>`. Record what it prints - the docker prefix, the compose project, the port block - in the team file's `## 2. Workspace` section. **A hook that fails stops here, before the lead is launched:** the worktree and the team file stay, its output is shown, and the "Reopen a team" gate below offers to run it again (on the user's yes) before any launch.

### Step T5: Launch the lead

The launcher resolves as in Step C3.5 (an override, else `$LETS_LAUNCHER`). Go's class decides the announce, never a substring test of the command: when the lead's command is in the `bypass` class - after T3 the envelope's `launch_class` (orca: `orca_launch_class`), on Reopen `team_launch.class` (orca: `team_launch.orca_class`) - print the all-in announce line (**Launch mode** above, `<name>` = `<lead_name>`) before the launch below. Print each warning before it too, one line apiece: `launch_warnings` / `team_launch.warnings` as `agent_command: <warning>` (orca: `orca_launch_warnings` / `team_launch.orca_warnings` as `orca_agent: <warning>`) - `settings_override` (a `--settings` can set a permission mode the class does not show), `cross_session_inbound` (the command names `crossSessionInbound`, which LETS never writes). The lead's command is `{agent_command} --name '<lead_name>' '/lets:start'` - a plain session, so Claude Code's default system prompt and native memory stay (a `--agent` session agent would replace both); its role comes from `protocol/roles.md` and its team file, which `/lets:start` loads. The orca path uses `{orca_agent}` in its place. When this session is an orchestrator - the same test as **Orchestrator binding** above: the `lets peers orchestrator --session "$CLAUDE_CODE_SESSION_ID" --json` envelope carries a non-null `self_record` (this session's own recorded name - not `source`, which answers whom this session's messages go to) - the slash command becomes `'/lets:start --orc="<self_record.name>"'` in every form below (the lead's task branches carry that `orc:` across `lets worktree switch`). `agent_command` / `orca_agent` come from the shared, writable team file, so they never go inside a double-quoted argument of this session's own Bash call (a `$(...)`, a backtick or a `"` there would expand here): they cross through a quoted heredoc.

- **cmux / tmux** (`<launcher>`):

  ```bash
  CMD=$(cat <<'EOF'
  {agent_command} --name '<lead_name>' '/lets:start'
  EOF
  )
  lets <launcher> open "<path>" --name "<lead_name>" --command "$CMD" --json
  ```

- **terminal:** print, for the human to run in a new terminal: `cd "<path>" && {agent_command} --name '<lead_name>' '/lets:start'`
- **orca** (a worktree from T2-orca): the lead's terminal opens in the Orca worktree T2-orca created (now attachable):

  ```bash
  CMD=$(cat <<'EOF'
  {orca_agent} --name '<lead_name>' '/lets:start'
  EOF
  )
  lets orca terminal --worktree "<path>" --title '<lead_name>' --command "$CMD" --json
  ```

  `terminal.launched=true` -> record `terminal.handle` in the team file's Workspace section (`Orca lead terminal: <handle>`). `launched=false` (Orca absent, not running or refusing) -> print its `fallback_command` for a terminal, prefixed with one line naming `reason` - never a worktree create.

cmux / tmux `launched=false` -> print their `fallback_command` the same way. A second lead from an ambiguous success shares the name; the session guard keeps the boundary with whichever recorded it first.

### Reopen a team

`/lets:worktree create --team <c>` for a team whose file exists (T3 `team_exists`, or `.lets/teams/<c>.md` present with its worktree on disk) reopens it instead: run `lets worktree info --dir "<path>" --json` and take `team_launch` (`agent_command` / `orca_agent` with their classes and warnings) and `team_lead.name` as `<lead_name>` (a team file without `lead_name` -> `<c>-lead`); no `team_launch` (a warn step names the unreadable launch key) -> say so and stop. Show the T5 command for the resolved launcher verbatim, with its class and the T5 warning lines, and run it - through the same quoted heredoc - only after the user's yes.

On orca the T5 orca command applies when `lets orca team-create`'s ps check (or `orca worktree ps`) lists `team_<c>`; a team worktree Orca does not list (created by Go) gets the printed command. The gate:

Ask: choice
```
AskUserQuestion(
  questions=[{
    question: "Reopen team <c>: launch its lead with the command above?",
    header: "Reopen",
    options: [
      { label: "Launch the lead (Recommended)", description: "Runs exactly the command shown, in the team worktree" },
      { label: "Run the setup hook first", description: "Run .lets/hooks/team-setup again, then show this gate again" },
      { label: "Cancel", description: "Launch nothing" }
    ],
    multiSelect: false
  }]
)
```

A last T4 run that failed makes "Run the setup hook first" the recommended option; that pick goes through T4's display and gate, so the hook still runs only on its own yes.

> **Keep in sync:** `--name '<lead_name>'` is the session name `lets worktree info` (`team_lead`) and `/lets:team` read as the team's lead; `team-init` derives it, or takes `--lead-name`; `lets orca terminal` mirrors `orcacmd.OpenTerminal` (`cli/internal/orcacmd/terminal.go`) and never creates a worktree; `lets orca team-create` mirrors `orcacmd.TeamCreate` (`teamcreate.go`) and is the only Orca create in the team flow. No lead or worker launch carries `--agent`: the lead is a plain session with `--name '<lead_name>'`, and `/lets:team run` launches workers with the bare `agent_command`.

---

## List

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
lets worktree list --json --quiet
```

Parse the JSON envelope's `worktrees[]` and `main` blocks. Each row exposes: `name`, `path`, `branch`, `kind` (`interactive` | `agent` | `other`), `lets_symlinked`, `store_linked`, `store_links[]`, `changes_clean`, `changes_modified`, `changes_untracked`, optional `task`, `locked` / `prunable` / `detached`.

### Output

```
## Worktrees

| Path | Branch | Kind | LETS | Store | Changes |
|------|--------|------|------|-------|---------|
| {worktrees[i].path} | {worktrees[i].branch} | {worktrees[i].kind} | {symlinked / -} | {linked / - (none declared)} | clean / N modified / M untracked |

{count} worktrees (main: {main.branch})

┌─ LETS ──────────────────────────┐
│  Create?  /lets:worktree create │
│  Remove?  /lets:worktree remove │
└─────────────────────────────────┘
```

`.claude/worktrees/` rows are agent worktrees (native Claude Code) — surface with `kind=agent`. `.worktrees/` rows are interactive — `kind=interactive`. A worktree Orca or a teammate created elsewhere is `kind=other`; `lets worktree adopt` inside it links it without moving it. `kind` is the location only, for display: who created a worktree is its `creator` (`go` | `orca` | `unknown`, read from its creator record) - Orca may create worktrees in `.worktrees/` too, and every removal decision reads `creator`, never `kind`.

---

## Remove

Two-call flow because branch cleanup is a separate user decision after worktree removal:

### Step R1: Identify

If name not provided, list candidates with `lets worktree list --json --quiet` (filter `kind=interactive`) and ask user to pick. If a single interactive worktree exists, confirm it.

### Step R2: Remove Worktree

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
cd "$LETS_PROJECT_ROOT"
lets worktree remove "$NAME" --json
```

Parse JSON. On `error.kind=dirty_worktree` (exit 14) ask:

Ask: gate destroy
```
AskUserQuestion(
  questions=[{
    question: "Worktree has uncommitted changes. Remove anyway?",
    header: "Cleanup",
    options: [
      { label: "Force remove", description: "Delete worktree and discard changes" },
      { label: "Cancel", description: "Keep the worktree - commit or stash first" }
    ],
    multiSelect: false
  }]
)
```

On `error.kind=unpushed_commits` (exit 21) ask separately — these are commits, not just dirty files:

Ask: gate destroy
```
AskUserQuestion(
  questions=[{
    question: "{error.message}. Remove anyway?",
    header: "Unpushed",
    options: [
      { label: "Force remove", description: "Discard the unpushed commits along with the worktree" },
      { label: "Cancel", description: "Push the branch first, then retry" }
    ],
    multiSelect: false
  }]
)
```

On either **Force remove**, retry with `--force`. On `error.kind=worktree_not_found`, exit cleanly. On `error.kind=worktree_external`, the worktree lives outside `.worktrees/` (an Orca workspace): tell the user to archive it in Orca (which runs `lets worktree release`) or run `lets worktree release` inside it, and stop.

Removal is routed by the worktree's creator record (`lets worktree creator`), checked before the nets and before `--force`:

- `error.kind=orca_created` (exit 38) -> Orca created it; LETS never removes it with git. On the owner's yes, remove it through Orca with its own nets - the path is the one in `error.message` / `error.remediation`:

  ```bash
  lets orca remove --path "<path>" --json
  ```

  By `team.state` / `error.kind`: `removed` -> confirm `git worktree list` no longer shows the path, then R3 (the branch is `team.branch`); `dirty_worktree` (15) / `unpushed_commits` (16) / `archive_hook_failed` (17) / `remove_ambiguous` (18) / `not_listed` (19) -> show it and stop - nothing is forced; `not_attempted` -> "start Orca, then remove again" - Go never removes an Orca worktree; `go_created` (21) / `creator_unknown` (22) -> the record changed: re-read it with `lets worktree creator --path "<path>" --json` and take its route.
- `error.kind=creator_unknown` (exit 39) -> no record of who created it. Ask, at every `LETS_GATES` level - a wrong route could lose work:

  ```
  AskUserQuestion: question "Who created {path}?"
    - label: "Go (lets worktree create)"
    - label: "Orca"
    - label: "Cancel"
  ```

  `Go` / `Orca` -> `lets worktree creator --path "<path>" --set go --json` (or `--set orca`), then retry `lets worktree remove "$NAME" --json` (go) or `lets orca remove --path "<path>" --json` (orca) - their nets still apply. `creator_conflict` (36) -> the record exists: re-read it and take its route; `creator_unreadable` (37) -> show the file it names and stop. `Cancel` -> stop.
- `error.kind=worktree_ambiguous` (exit 40) -> several worktrees of that name under `.worktrees/` and no single Go-recorded one: list the paths with their creators from `error.message` and stop - an orca one goes through `lets orca remove --path <p>`, an unknown one gets `lets worktree creator --path <p> --set go|orca` first.

When the success envelope carries `removed.already_gone=true`, say one line - "worktree already gone - finishing the branch step" - and continue. Capture `removed.branch` from the success envelope for R3.

### Step R3: Branch Cleanup (optional)

Ask:

Ask: gate destroy
```
AskUserQuestion(
  questions=[{
    question: "Delete branch {removed.branch} too?",
    header: "Branch",
    options: [
      { label: "Delete", description: "Branch deletion (merged into {LETS_MERGE_BRANCH} - its remote copy first, else the local one - is detected; squash merges need force)" },
      { label: "Keep", description: "Keep the branch for reference" }
    ],
    multiSelect: false
  }]
)
```

On **Delete**, follow up with `--branch-only` (the worktree is already gone — second `remove` would fail with `worktree_not_found`):

```bash
lets worktree remove "$NAME" --branch-only --branch "$BRANCH" --delete-branch --json
```

If response is `error.kind=branch_unmerged` (exit 15), ask user to confirm force delete; retry with `--force-branch`.

### Step R5: Sweep merged branches (optional)

Offer to clean up other task branches that are already merged. Run `lets worktree sweep --json` (a dry run: it lists `merged` and `unmerged`, deletes nothing). When `merged` is non-empty, list them and ask:

Ask: gate destroy
```
AskUserQuestion(
  questions=[{
    question: "{N} task branches are already merged into {LETS_MERGE_BRANCH}. Delete them?",
    header: "Sweep",
    options: [
      { label: "Delete merged", description: "Delete the listed merged branches; unmerged ones stay" },
      { label: "Keep", description: "Leave every branch as it is" }
    ],
    multiSelect: false
  }]
)
```

**Delete merged** -> `lets worktree sweep --apply --json`, then report `deleted`. `unmerged` branches are shown as "unmerged (maybe squashed)" and never deleted here - a squash merge is not detectable, so they need `--force-branch` one by one. With `merged` empty, say nothing.

### Step R4: Output

```
Worktree removed: {removed.path}
Branch: {removed.branch} ({deleted / kept})

┌─ LETS ──────────────────────────┐
│  List?  /lets:worktree list     │
└─────────────────────────────────┘
```

---

## Info

```bash
lets worktree info --json --quiet
```

Parse JSON. `in_worktree=true` means cwd is inside a worktree; `main_root` is the main repo path; `worktree` block has the worktree's data.

### Output

**If in a worktree** (`in_worktree=true`):

```
## Worktree Info

Location: {worktree.path}
Main repo: {main_root}
Branch: {worktree.branch}
LETS: {symlinked / local}
Store: {linked / local / - (none declared)}
Changes: {clean / N modified, M untracked}

┌─ LETS ──────────────────────────┐
│  List?    /lets:worktree list   │
│  Remove?  /lets:worktree remove │
└─────────────────────────────────┘
```

**If in main repo** (`in_worktree=false`):

```
## Worktree Info

You are in the main repository (not a worktree).
Path: {main_root}

┌─ LETS ──────────────────────────┐
│  Create?  /lets:worktree create │
│  List?    /lets:worktree list   │
└─────────────────────────────────┘
```

On `error.kind=not_in_repo` (exit 10), surface "not inside a git repository" plainly — no LETS box.

---

## Migration recipe (from legacy bd-worktree state)

If a worktree was created with `bd worktree create` (pre-lets-rqep4), it has `.beads/redirect` instead of `.beads/.env` symlink. Two-step migration:

```bash
# 1. Remove the legacy worktree (force because random .beads/ files).
lets worktree remove <name> --force

# 2. Recreate with current mechanism.
lets worktree create <name>
```

The new worktree gets the LETS-managed `.lets/` symlink and (if the main has `.beads/.env`) a targeted `.beads/.env` symlink with chmod 0o600 / parent 0o700.

---

## Rules

- **Interactive worktrees only.** Agent worktrees (`isolation: worktree`) use native Claude Code behavior.
- **Location:** `.worktrees/` at project root is where lets creates worktrees (NOT `.claude/worktrees/` — that's for agents). LETS decides who created a worktree from its creator record (`lets worktree creator`), never from its path: Orca may create worktrees in `.worktrees/` too (flat or `<repo>/<name>`). An Orca worktree is adopted where it lives (`orca.yaml` setup hook, which records `orca`, or `/lets:start` self-heal), never moved, and removed through Orca (`lets orca remove --path <p>`, whose archive hook runs `lets worktree release`); `remove` refuses an `orca` record (`orca_created`) and a worktree outside `.worktrees/` (`worktree_external`).
- **`.gitignore` invariants:** `lets worktree create` calls `initcmd.EnsureGitignore` (race-safe via flock + integrity check). Both `.worktrees/` and `.lets` (no slash — matches dir AND symlink) are appended if absent.
- **Worktree-effective ignores (`info/exclude`, lets-x5ucf):** the tracked `.gitignore` lives on a branch — a fresh worktree checks out its branch's committed copy, which can lack the LETS entry (or carry only a dir-only `/.lets/` that misses the `.lets` symlink), so `.lets` and the declared store links (beads: `.beads/.env`) would show as untracked inside the worktree. `create` and `adopt` therefore also write the narrow entries `.lets`, `.lets.pre-adopt*` and each linked store path to the shared `.git/info/exclude` (common git dir → effective in main + every worktree, untracked, never pushed). Only the actually-linked paths are added, and the patterns are narrow so other untracked store content (e.g. the rest of `.beads/`) still surfaces in `git status`.
- **Branch lifecycle:** worktrees attach to existing branches by default; new branches are prefixed `worktree-<name>`. Refuses to attach the branch currently checked out in main (override with `--switch-main-if-needed` + clean tree). **`--branch <ref>` decouples the branch from the dir name** — the dir keeps the slash-free `<name>` while the ref (which may contain `/`, e.g. `feature/x`) is attached/created verbatim with no `worktree-` prefix (lets-x5ucf).
- **Never force-remove without user approval.** Ask: gate destroy - `--force` and `--force-branch` always pass through an AskUserQuestion gate.
- **Each worktree = separate terminal = separate Claude Code session.**
- **Credential threat model:** the tracker adapter's declared store links (beads: `.beads/.env`) share the same credential across all worktrees. Don't store cross-context secrets there; each link target is `chmod 0o600` and missing parents are created `0o700` (hardened by Create and adopt).
- Respond in user's language.
