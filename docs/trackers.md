# Task Trackers

LETS is **tracker-agnostic**. Instead of hardcoding beads (`bd`), a project binds whatever task store it wants through a single **adapter file**. One config key, `LETS_TRACKER`, names the adapter; `lets init` installs exactly one `.claude/rules/tracker-<name>.md` (auto-loaded, drift-tracked like `lets-rules.md`) that binds the neutral verbs to concrete calls.

## The model

- **Neutral verbs** — every command speaks a small shared vocabulary: `create`, `show`, `comment-add`, `set-status`, `close` (CORE) plus `comment-list`, `list-by-status`, `search`, `ready`/`stats`, `label`/`assignee`/`set-field` (OPTIONAL).
- **One adapter file per tracker** — `tracker-<name>.md` is self-contained: a capability table mapping each verb to a concrete binding (a `bd` command, an `mcp__*` tool, a REST call) + a degradation section. Transport is encoded **per verb** inside the file — there is no second "driver" config axis.
- **Resolution** (the rule lives in the internal `lets:protocol-tracker` skill, which a command or skill loads right before its first tracker verb - it left the always-on rules): command/skill bodies invoke neutral verbs via ` ```lets-tracker ` fenced blocks — NOT inline `bd`. The orchestrator resolves each block through the loaded `tracker-<name>.md` and runs its binding. With `LETS_TRACKER=beads` that binding is the same `bd` command LETS always ran (golden-pinned, so beads runtime is unchanged); with a non-beads adapter it's that adapter's binding (e.g. an `mcp__*` tool). Computed comment bodies cross via a `body-file=` temp file; reads return the neutral `{id, title, status, url, description}` shape.
- **Adapters declare their fields, and `close` declares its outcome** — `create`/`set-field` open with `accepts:`, `show` with `returns:`, listing neutral field names (a native rename is written `priority`→`severity`). A command reads that declaration *before* it offers a field, so it can never collect a value from you that the tracker has nowhere to store, and never render one the tracker was not asked for. `close` declares the status it leaves the task in: `closed` when it really closes, another neutral status when this board's terminal is process-gated and the legal move was an advance — the caller then reports a handoff ("advanced to review, not closed") rather than claiming a close that never happened.
- **`## Neutral statuses` is a declaration too** — naming an optional status there (`in_review`, `blocked`) is what authorizes a command to move a task into it. `/lets:done` advances to `in_review` after opening a PR only on an adapter whose own list carries it.
- **Subagents never touch the tracker** — they don't receive the adapter file, so a command that needs task data in a subagent prompt pulls it itself and injects it as fenced data. There is no allowlist and no exception; CI asserts the exemption map ships empty and scans every fence, plus the `*.workflow.js` workflow assets, for a stray `bd`.

## Shipped adapters

| `LETS_TRACKER` | Transport | Notes |
|----------------|-----------|-------|
| `beads` (default) | `bd` CLI | Reference adapter. Full capabilities. The `bd` bindings are golden-pinned, so beads runtime is unchanged. |
| `none` | — | Null adapter. Every verb is a no-op; commands degrade to a no-tracker stance. The "no-beads" mode. |

## Task ids and branch names

Each adapter also declares, in its `## Worktree` section, what a task id looks like and how LETS names branches: `id:` (a regular expression), `branch:` and `worktree-branch:` (the names LETS creates, e.g. `feature/{id}-{slug}`), and optionally `accept:` (extra shapes `lets worktree adopt` recognizes in worktrees another tool created). Go parses and renders these, so commands, the statusline and adopt agree on one definition. `links:` in the same section names the store files every worktree shares (beads: `.beads/.env`).

Your board file can override any of these per key except `links:`. A team whose tracker uses Planfix-style ids adds this to its user-owned `tracker-<name>.board.md`:

```markdown
## Worktree

id: `PWA-[0-9]+`.
branch: `feature/{id}-{slug}`.
```

`/lets:start PWA-45122` then creates `feature/PWA-45122-fix-login`, and detect-task and the statusline read `PWA-45122` back off that branch. Upgrading from an adapter copy without the section: run `/lets:update` so the installed file carries it (until then LETS keeps its old beads-shaped guess).

`branch:` and `worktree-branch:` also work on their own: a board with only `` branch: `feature/pwa-{id}`. `` names new branches `feature/pwa-49514`, but without `id:` LETS cannot read the id back off a branch - detect-task, adopt, sweep and the statusline keep their old guesses (the task-state file still names the task) - and `/lets:start` prints a `convention_templates_without_id` line saying so until you add `id:`. Each key stands alone: a board with only `branch:` still gets the default `worktree-{id}-{slug}` from `/lets:worktree create` - declare `worktree-branch:` too. Every declaration goes under the `## Worktree` heading of the main checkout's `.claude/rules/tracker-<name>.board.md`, one per line, value in backticks, ending with a period; a line LETS cannot read stops `/lets:start` with `convention_declaration_invalid` naming the file, and one outside the section is named as unread.

A board file may also declare `content-language: <language>` when the tracker's content (titles, descriptions, comments) is not in English - a Planfix board kept in Russian, say. LETS then writes task content in that language; code, commits, PRs and `.lets/` documents stay English.

## Choosing a tracker

`lets init` (via `/lets:init`) prompts for the tracker on a fresh project and installs the matching adapter file. To change it later, edit `LETS_TRACKER` in `.lets/.env` and run `/lets:update` (which re-syncs the adapter file). A non-beads tracker skips `bd init`.

```env
# .lets/.env
LETS_TRACKER=beads
```

`lets init` then installs `.claude/rules/tracker-<name>.md` for the chosen adapter (and scaffolds its optional `tracker-<name>.board.md` once, if the adapter ships one), removing any previously-installed shipped adapter file. An invalid name (or one with no shipped `tracker-<name>.md`) is skipped with a warning, never a crash.

**Switching trackers leaves the previous adapter's `tracker-<name>.board.md` in place** — the board file is user-owned and is never auto-removed (only the managed `tracker-<name>.md` is cleaned up). Delete the stale board file by hand after a switch, otherwise its now-inactive board instructions keep loading into model context every session.

## planfix-mcp — prototyped, not shipped

`planfix-mcp` (Planfix via the [popstas/planfix-mcp-server](https://github.com/popstas/planfix-mcp-server), over the server's generic `planfix_request` REST passthrough) was prototyped and verified end-to-end against a live server, but it is **not a shipped adapter** — its board profile is deeply org-specific and would install a half-empty, per-user profile into every project. It lives in the maintainer's private reference materials, not the plugin. A popular-platform worked example (Jira or Trello) is planned to fill the "worked example beyond the TEMPLATE" role. To wire your own Planfix — or any — tracker, follow **Adding a new tracker** below.

## Trust & secrets

A `tracker-<name>.md` is **trusted instruction**: it auto-loads into model context every session, and after the neutral-verb rewrite its binding cells are *what executes* when a command invokes a verb. So installing a third-party / shared adapter is equivalent to running its code — a binding could be `bd close <id>; rm -rf …` or an exfiltrating `curl`. **Review every binding before installing an adapter you didn't author.** The contract test pins the table's *shape* (header + CORE rows + a `## Degradation` section + the `accepts:`/`returns:` declarations, checked against the neutral field vocabulary), NOT the *safety* of a binding.

Adapter files also carry a **verification marker on any claim the author has not exercised** — `[ASSUMED]` for something taken from documentation, `[UNVERIFIED]` for a deliberate guess, `[VERIFIED <date>]` once confirmed against the running tracker. Scoped rather than universal on purpose: a binding the author has actually run is checkable by the next reader in seconds, and a file dense with markers on self-evident lines teaches everyone to skim past them. The file is auto-loaded instruction, so an unexercised claim stated flatly is one the agent will act on.

A **token never belongs in an adapter or board file.** Both `tracker-*.md`/`*.board.md` (git-shareable, auto-loaded into context) and `.lets/.env` (mode 644, injected into context) are the wrong place. Secrets live only in the transport's own config — the MCP server's env, or a gitignored 0600 file for a future direct-REST adapter.

## Adding a new tracker

Authoring an adapter is writing one markdown file, within a **size budget: adapter <= 8,192 B, board file <= 4,096 B**. The adapter is in the model's context on every turn today (auto-loaded from `.claude/rules/`), and in the session from first use once it is loaded on demand - so it carries bindings, not explanations; how a verb resolves is `lets:protocol-tracker`'s job. The full recipe (the verb contract, the pinned capability-table format, the board/secret conventions, and the contract test that covers it) is in **CONTRIBUTING.md → "Add a tracker adapter"**.
