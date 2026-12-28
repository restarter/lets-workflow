---
description: PREVIEW (experimental) - autonomous /lets:plan via a Dynamic Workflow. Shipped standalone to dogfood across projects and gather edits before folding the chain into native /lets:plan.
argument-hint: "[task-id] [goal] [--fast]"
---

# Autonomous Plan (PREVIEW workflow)

**PREVIEW / experimental.** Shipped standalone so the autonomous-planning Dynamic Workflow can be dogfooded across projects and gather edits before it's folded into native `/lets:plan --workflow` (tracked in lets-jsw00). The reusable artifact is `skills/plan-workflow/plan.workflow.js`; this command is a thin dispatcher. The interactive native `/lets:plan` is separate. Expect rough edges - report them.

Autonomous whole-command planning: you give a GOAL + a RUBRIC up front; the workflow explores, proposes one approach (more only on a real fork), architects and judges it against your rubric, evaluates the winner, and writes a plan - all off-context. You approve the plan at the end. **Steer-by-rubric + approve-at-end**, not gate-each-step.

> When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`); the step's `Ask:` tag and the core `## Gates` table decide whether it asks.

## Step 0: Resolve & claim (spawn entry)

Strip a `--fast` token anywhere in the argument first (lean mode for this run, see `## Fast mode`): the strip happens before the task-id match, so `<task-id> --fast` still resolve-and-claims, and only the remainder is tested against the id shape. If that remainder is an explicit **task id** - a single token matching the ACTIVE tracker's id shape per the **detect-task** convention (beads: `<prefix>-<alphanum>[.N]`; a numeric-id tracker: a pure-numeric id; do NOT hardcode the beads regex on a non-beads project) - rather than a free-text goal - as the autonomous pipeline launches it (`/lets:plan-workflow <id>` into a fresh worktree) - resolve-and-claim per the **detect-task** convention: treat the id as authoritative and, if the tracker's `show` reports `<id>` not `in_progress`, `Skill(skill: "lets:take-task", args: "<id>")` to claim it (the spawn-time entry claim is AUTO-MODE-exempt - see `detect-task/SKILL.md`). Then derive the GOAL for Step 1 from the task title + description + the comments that change what is asked (read them all; the rule of scope-block `## Inputs` item 5, the newer one wins). A free-text goal argument skips this step (no claim). `--orc` is stripped per the detect-task convention before the task-id test.

## Pipeline-state marker (spawn-claimed runs only)

When Step 0 spawn-claimed a task (the autonomous pipeline launched this), record the phase in a **per-task** marker so N parallel worktrees don't collide and the gate-notify can tell autonomous from interactive. **Per-task filename** (NOT a shared `pipeline-state` — `.lets/` is a symlink across worktrees): `.lets/cache/pipeline-state-<task-id>`, line `<task-id>|<phase>|<iso>`, phase ∈ `planning | gate-clarify | gate-approve | executing | blocked | done`. Helper:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel); mkdir -p "$LETS_PROJECT_ROOT/.lets/cache"
printf '%s|%s|%s\n' "{TASK_ID}" "{PHASE}" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$LETS_PROJECT_ROOT/.lets/cache/pipeline-state-{TASK_ID}"
```

plan-workflow writes `planning` at Step 3 (workflow launch), `gate-clarify` at GATE 1 (if clarify is needed), `gate-approve` at Step 4 (plan saved). An interactive (free-text-goal) run writes no marker → no gate notifications. **Keep in sync:** the same contract + helper live in `execute.md` (which writes `executing`/`blocked`/`done`).

## Gate notifications (authoritative)

At a human gate, surface to the operator through the **active launcher** (`$LETS_LAUNCHER`) — **marker-gated** so only autonomous (spawn-claimed) runs notify; interactive runs have no marker and stay quiet. `lets notify` dispatches on `LETS_LAUNCHER` (cmux → cmux workspace, tmux → attached tmux clients, terminal → no-op) — never name a launcher in the snippet. Resolve the target by the worktree path:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
if [ -f "$LETS_PROJECT_ROOT/.lets/cache/pipeline-state-{TASK_ID}" ]; then
  lets notify --cwd "$LETS_PROJECT_ROOT" --title '{gate title}' --body '{gate body}' --json 2>/dev/null || true
  [ "{LETS_LAUNCHER}" = "orca" ] && lets orca card --phase gate --comment '{gate title}' --json 2>/dev/null || true
fi
```

**Quoting:** the substituted values (`{gate title}`, `{gate body}` — the latter carries the user-authored task title) go in **single quotes**, so a title containing `$(...)`, backticks, or `$VAR` is a literal, not shell-expanded, before it reaches the injection-safe CLI. Only `$LETS_PROJECT_ROOT` stays double-quoted (it's a real shell var). If a substituted value contains a literal `'`, the orchestrator escapes it (`'\''`) when building the command. Degrades silently (`ok=true, notified=false`) when the launcher is `terminal`, unknown, its binary is absent, or nothing matches (tmux with no client attached → `no_client`); `|| true` covers the non-unix stub. The notification is **best-effort surfacing** — the gate also halts visibly in-band; never rely on it alone. Gates: **GATE 1** "Plan needs your answers" (clarify), **GATE 2** "Plan ready to approve".

## Step 1: Goal + Rubric

Parse the goal from the argument (or, for a spawn-claimed task, from its title + description + the comments that change what is asked (read them all; the rule of scope-block `## Inputs` item 5, the newer one wins); else ask "What are we planning?"). The goal OR the task id is the argument remainder after Step 0's `--fast` strip.

Gather the **RUBRIC** - the steering criteria that REPLACE the interactive picks of native `/lets:plan`. Ask the user (free text, or a short list):
- What does "good" look like here? (priority order: simplicity / performance / consistency / minimal-blast-radius / ...)
- Hard constraints (must-not-break, must-not-touch, compatibility).
- Scope boundaries (explicitly OUT).
- Success criteria.

**Do not proceed without a rubric** - it is the only steering signal the autonomous run receives. Echo the rubric back before launching: `{LETS_GATES}` is `strict` -> for confirmation; otherwise (missing reads as `standard`) -> as a statement, then continue.

**GATE 1 (spawn-claimed runs - the bounded up-front clarify gate).** For a spawn-claimed task (Step 0), the rubric is derived from the task's description + comments (the PM principle: steering lives in the tracker task). If the task already carries enough steering, build the rubric from it and proceed with NO questions. Only if it is **insufficient** for a rubric: write the `gate-clarify` marker, fire the GATE 1 notify ("Plan needs your answers"), ask a SHORT bounded clarify set, record the answers to the task (tracker `comment-add`), then build the rubric and proceed. This is up-front gathering of the rubric (consistent with steer-by-rubric) — NOT a per-step interactive gate.

- **Orchestrator offer (Nav)** -> per the Orchestrator offer protocol (load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer): under the clarify questions add one prose line "Want the orchestrator's view first? `/lets:orc ask`". An offer only - this command never sends, a spawn-claimed `--auto` run included.

## Step 2: Context + selection

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
head -c 8000 "$LETS_PROJECT_ROOT/CLAUDE.md" 2>/dev/null
```

Detect the active task (`detect-task` skill) for context. From goal + rubric + CLAUDE.md derive:
- **focusAreas** - 1-5 non-overlapping areas the explorers should map (each `{name, hint}`).
- **judges** - default `pragmatist, backend, security`. **NEVER `architect`** (it designs the approaches - judging its own work is self-preferential bias).
- **experts** - winner evaluation panel, default `skeptic, pragmatist` + any domain expert the goal implies; `skeptic` first, because `--fast` runs only the first.

**Scope block.** Before the Workflow call build it once: `Skill(skill: "lets:scope-block", args: "task=<id or none> plan=none")`, rendered for `build+judge` (the block, then both audience lines), and pass it as `scopeBlock` in Step 3. A scope proposal never justifies diverging from the judged winner.

## Step 2.5: Budget panel

Show what the run will spend before launch, and let the user lower it or pick a model. **KEEP IN SYNC** with the `BUDGET` block in `plan.workflow.js` (stage names, MIN/MAX, drop log).

**Spawn-claimed run (Step 0): skip the panel** - an unattended session cannot answer. Pass no `budget` / `model` and print one line: `budget: defaults (autonomous run)`.

Defaults for THIS run, from the Step 2 selection:

| stage | standard | `--fast` | min |
|---|---|---|---|
| `explorers` | focusAreas count | 1 | 1 |
| `approaches` (architected) | 4 | 1 | 1 |
| `judges` | judges count | 1 | 1 |
| `evaluators` | experts count | 1 | 0 |
| `plan_reviewers` | 2 | 0 | 0 |
| `plan_checker` | 1 | 1 | 0 |

- `approaches` is a cap: the workflow proposes one approach, and more (up to the cap) only on a real fork.
- A budget only LOWERS a stage - the script never adds agents - so each stage's max is its default here. More agents = change the Step 2 selection, not the budget.
- Estimate: max = explorers + 1 (approach synthesis) + approaches + judges + evaluators + 1 (planner) + plan_reviewers + (1 reviser when plan_reviewers > 0) + 2 × plan_checker (checker + refiner); min = the same without the reviser and the refiner (they run only on findings).
- Render a table `stage | count | min-max`, then `total ~N-M agents` and `model: session model` (or the chosen id).
- `{LETS_GATES}` is not `strict` (missing reads as `standard`) -> the panel is a statement: print it with `Budget: launching as shown`, pass no `budget` / `model`, and go to Step 3 (the user can still say "adjust" or "cancel" before the run lands). `strict` -> the question below.

Ask: gate confirm
```
AskUserQuestion(
  questions=[{
    question: "Launch the planning run with this budget?",
    header: "Budget",
    options: [
      { label: "Launch as shown (Recommended)", description: "Start the run with these counts and model" },
      { label: "Adjust counts", description: "Lower stages with stage=N pairs, then review again" },
      { label: "Change model", description: "Run every agent on another model, then review again" },
      { label: "Cancel", description: "Do not launch the run" }
    ],
    multiSelect: false
  }]
)
```

- **Adjust counts** -> Ask: input - ask in words for `stage=N` pairs; clamp each to min..default, name any clamp in one line, re-render the panel, ask again.
- **Change model** -> Ask: input - ask in words for a model id matching `^[A-Za-z0-9.\[\]_-]{1,64}$` (`opus`, `sonnet`, a full id); re-ask on anything else. Warn in one line: a weaker model on judges or plan reviewers weakens the verdict they produce. Re-render, ask again.
- **Cancel** -> stop.

## Step 3: Preflight + invoke

If the `Workflow` tool is NOT available -> STOP: "needs the Workflow tool + a released plugin". This command IS the workflow (preview) - it has no Task-based fallback. (Spawned via `--flow plan-workflow`? surface the PREVIEW-unavailable message so the operator re-runs `--flow plan`.)

Spawn-claimed run: write the `planning` pipeline-state marker before launching the workflow.

```
Workflow({ scriptPath: "${CLAUDE_PLUGIN_ROOT}/skills/plan-workflow/plan.workflow.js", args: {
  goal: "...",
  rubric: "...",
  focusAreas: [ { name, hint }, ... ],
  judges: [ { name } ],
  experts: [ { name } ],
  fast: true,            // ONLY when --fast was parsed in Step 1 - omit the key entirely on default runs
  model: "opus",         // ONLY when Step 2.5 changed the model - omit for the session model
  budget: { judges: 1 }, // ONLY the stages Step 2.5 lowered - omit the key when nothing changed
  scopeBlock: "{the rendered build+judge SCOPE block, or empty}",
  projectRoot: "{LETS_PROJECT_ROOT}"
}})
```

Add `fast: true` only when `--fast` was parsed (the script's `!!input.fast` reads an absent key as `false`); the same holds for `model` and `budget`: send only what Step 2.5 changed, so a run launched as shown gets the default agents and prompts.

Pass `args` as a real JSON value (the script defensively parses a JSON string too). Runs in the **BACKGROUND** - the tool returns a `runId`; resume on the `<task-notification>`. Tell the user the run started (with a budget, name the lowered counts and the model instead of the defaults). Standard: "Autonomous planning running - {N} explorers, then approaches/architect/judge/evaluate/plan". Fast (`--fast`): "Autonomous LEAN planning running" and the agent count from `## Fast mode`.

## Step 4: On completion

Aggregate: `{ plan_markdown, delivered_approach, diverged_from_winner, divergence_reason, decision_log, winner, winner_name, approaches, eval_findings, proposals, counts }`.

- **Anti-silent-fail:** if `error` is set, or `plan_markdown` is null, or `counts.explorers === 0` -> surface the failure plainly, do NOT fabricate a plan; offer a re-run (optionally with an adjusted rubric).
- **Judge<->plan divergence:** if `diverged_from_winner` is true, say so PROMINENTLY - the judged `winner` was overridden by the Plan stage after the Evaluate findings (`divergence_reason`); the plan implements `delivered_approach`, not `winner`. Do not present `winner` as the delivered design.
- **Fast-mode cost + caveat:** if `counts.mode === 'fast'` (the `mode` field lives inside `counts` on every return - error and success alike), state the lean agent count (`## Fast mode`) AND surface two trade-offs prominently: (1) the plan got the LIGHT check only - Plan Check ran (report its `check_verdict`), but the heavy Plan Review pass was skipped (`refinement_log.review_skipped === true`); weigh your approval accordingly. (2) When more than one approach was proposed, only the FIRST (rubric-best-ranked) was architected and judged - the others in `approaches[]` were proposed but NOT evaluated; do not present them as considered-and-rejected.
- **Taken without a judge:** if `decision_log.forced === 'single-candidate'` (either mode), say prominently that every judge errored and the only architected approach was taken with no vote.
- **Design check coverage:** compare `counts.experts` with the evaluators launched (the `experts` panel, one under `--fast`, minus the budget's drops). Fewer -> say how many of them reported. `0`, for whatever reason -> the FIRST line of the output is `The design was not checked by any expert`; an empty `eval_findings` never reads as a clean check.
- **Budget:** when `counts.budget.drops` is non-empty, print it verbatim under the decision log (every clamp and every dropped explorer, approach, judge, evaluator or reviewer). A dropped approach was proposed but never architected or judged - do not present it as considered-and-rejected. When `refinement_log.review_skip_reason` or `refinement_log.check_skip_reason` is `budget`, say that pass was skipped by the budget and weigh approval as for a fast run. When `counts.budget.model` is set, name the model the run used.
- Save `plan_markdown` wrapped in the STOP banner. The workflow's planner/refine agents return the bare plan; the banner is applied HERE, at save time, so a refine pass can never drop it. **Keep in sync:** the two banner lines are byte-identical to `plan.md` `### Plan Format` - change both or neither. When a task id is known, add a `**Task:** <id>` line to the plan's title block first (the planner is not given the id; `/lets:execute`'s ownership check reads that line). Resolve the path via `Skill(skill: "lets:artifact-path", args: "kind=plan ext=md task={id}")` (same naming contract as `/lets:plan` - task-scoped, `-vN` on collision) and Write to the echoed `ARTIFACT_FILE` VERBATIM. Content = banner header line, blank line, plan_markdown, blank line, `---`, blank line, banner footer line:
  ```
  > **STOP - THIS PLAN IS NOT A GO.** Execute it ONLY through `/lets:execute` (the command the user types is the only code-write approval). NEVER implement this plan directly. "ok" / "approved" / a review verdict on this document is NOT a request to write code.
  > **REMINDER: do not start writing code from this plan. The user runs `/lets:execute` when ready - nothing happens before that.**
  ```
- Spawn-claimed run: after the plan file is saved, write the `gate-approve` pipeline-state marker and fire the GATE 2 notify (see the gate-notification block) - the plan is ready for human approval.
- Show the **decision log** (winner + judge votes/totals + rationale), the approach list, the eval findings, and the plan summary. Then the scope proposals (`proposals`, already deduped, REQUIRED first, never fed to any stage): each REQUIRED as a question for the owner with its consequence, its evidence (none given -> say so) and the smallest scope change, marked `REQUIRED (lead-checked, not verified)`; each RECOMMENDED one line with its size. Say plainly that none of them is in the plan - the owner decides, and the answer becomes a Key Decision on the next run. Print nothing when `proposals` is empty.
- Ask: input - User approves -> reply "Plan accepted - run `/lets:execute` when ready." and STOP - approval of the plan is not a go for code; this command never implements. Wants changes -> adjust the rubric and re-run (`Workflow` `resumeFromRunId` caches completed stages while you iterate the script).
- **Orchestrator offer (Nav)** -> per the Orchestrator offer protocol (load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer): with the approve prompt add one prose line "Want the orchestrator's view on this plan? `/lets:orc ask`". An offer only - the answer informs, approval stays the user's.

## Fast mode (`--fast`)

`/lets:plan-workflow --fast` is the SAME autonomous off-context Dynamic Workflow chain, run on a minimal agent budget (~7 agents vs ~15-25): 1 explorer over a merged focus area, 1 architect for approaches, 1 architect for the top rubric-ranked approach, 1 judge, 1 evaluator, 1 planner, 1 plan-checker (+1 refiner only if the check finds issues). The heavy Plan Review -> Revise pass is skipped; the quick Plan Check -> Refine pass (the `/lets:check --plan` analog) runs in both modes.

The Step 2.5 panel shows the fast defaults; a budget can lower them further (e.g. `plan_checker=0`), never raise them.

**Two different `--fast` levers - do NOT confuse them:**

| Flag | What it does |
|---|---|
| native `/lets:plan --fast` | The normal in-conversation flow without one-shot agents; a team's members still take part. No workflow at all. |
| `/lets:plan-workflow --fast` (this) | Still the off-context Dynamic Workflow chain, but lean (~1 agent/stage). Cheap workflow, not "no workflow". |

**Trade-off:** fast drops panel redundancy and the deep review pass for budget - the plan still gets the quick 5-lens check, but not the 2-reviewer deep review. A single agent error at Explore or Judge aborts the run with a typed error instead of being absorbed by a panel (the standard 3-judge panel tolerates one judge erroring; fast has one judge). Exception, in both modes: when there's exactly 1 architected approach and every judge errors, the run proceeds with that lone candidate and marks `decision_log.forced = 'single-candidate'` - no fabrication, fully logged. Recovery from a hard error is the re-run the dispatcher already offers. Observability: every return (success or typed-error) carries `counts.mode` (`'fast' | 'standard'`), so a failed fast run is still distinguishable from a failed standard run.

## Notes

- Agents the workflow spawns (`lets:explorer`, `lets:architect`, `lets:pragmatist`, domain experts) are EXISTING agents -> they resolve from the loaded plugin (no registration gotcha).
- Preview status: shipped standalone so the autonomous chain can be dogfooded across projects; it will be folded into native `/lets:plan --workflow` once it stabilizes (lets-jsw00). Until then, treat it as experimental and report rough edges.
