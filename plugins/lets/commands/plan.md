---
description: Structured planning - explore codebase, design architecture, evaluate options, produce detailed implementation plan
argument-hint: "[feature description] [--fast] [--idea] [--solo]"
---

# Plan

Turn a task or idea into a detailed implementation plan. Clarifies scope, explores codebase, discusses approaches with user, designs architecture for selected approaches, evaluates with experts, then writes a bite-sized plan.

**HARD-GATE: This command produces a plan, NOT code. No files are modified except .lets/plans/, `.lets/cache/scope-*` (the scope-block detail file), the agent report files under .lets/reports/ that the agent-report skill names, and the team-mode bookkeeping a dispatch makes member-run and `/lets:team` write - `.lets/cache/route-*` (member briefs), `.lets/cache/routes-*` (member-run's routes copy at a spawn), `.lets/cache/nudge-*` (op=receive), `.lets/cache/member-*` (a spawn brief) and the team file's `## 3` rows, `## 7` lines and `## 8` GAP lines - never a repository file. The command ENDS when the plan is saved - implementation starts ONLY when the user runs `/lets:execute`. Nothing the user says after the plan ("ok", "approved", a question) starts it.**

> **IMPORTANT:** When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`) and call it as specified - the step's own level branch decides whether it asks at all. Never skip a call a step makes, never substitute a default answer of your own.

## --fast mode

`/lets:plan --fast` (combinable with a task-id or feature description, e.g. `/lets:plan lets-abc --fast`) skips the one-shot subagents of the three dispatch phases - **Step 4** (explorer agents), **Step 6** (architect agents), **Step 7** (expert agents). Outside a team worktree (or with `--solo`) it replaces them with orchestrator-only equivalents (read files yourself, draft approaches inline, self-evaluate risks); in a team worktree the team's members take part instead, as below. Use it when the user explicitly wants a collaborative talk-through without one-shot subagent budget: "let's just plan it together, I'll review". Everything else - clarifying questions, interactive discussion, plan format, tracker recording, the saved file - is identical to the full flow. The plan's shape doesn't change; only *how* it's built. In a team worktree `--fast` dispatches no one-shot agent, but the team's members take part: the Codebase Map from the explorer route, the designs from the architect route, the evaluation from the roster's domain roles - each through `op=route ... fallback=inline` (a member may be spawned on first need); outside a team worktree, or with `--solo`, it stays orchestrator-only.

When `--fast` is **not** set, run the full flow exactly as written.

## --idea mode

`/lets:plan --idea` (combinable with a task-id; `--fast` is a no-op here, no agents run anyway) writes a **concept document**, not a plan: the wish, captured before anyone decides how to build it. `/lets:execute` never picks it up and refuses it by path; a later `/lets:plan` on the same task reads it as input.

| Step | In `--idea` mode |
|---|---|
| 3 | Questions about the wish: who wants it, why, how it should feel, what triggers it, what is out of scope, who takes it over (the handoff target) |
| 4, 6, 7 | SKIPPED - no codebase exploration, no architecture, no experts; no code snippets or file paths anywhere in the document |
| 5 | Discuss behaviour variants the user would notice, not implementations |
| 9 | The idea template below - NO `STOP` banner (there is nothing to execute) |
| 10 | Save via `Skill(skill: "lets:artifact-path", args: "kind=idea ext=md task={TASK_ID}")` and record it (below) |

Idea template:

```markdown
# {Idea name}

> **IDEA BANK ENTRY - NOT A PLAN.** Nothing here is executable; /lets:execute refuses this file.

**Task:** {task-id or none}
**Date:** {YYYY-MM-DD}

## Problem
## What exists today
## The wish (user-visible behaviour)
## Triggers
## Constraints
## Open questions
## Handoff
```

When a task is active:

**Tracker protocol:** `Skill(skill: "lets:protocol-tracker")` before this and any later `lets-tracker` block here, unless its text is in your current context.

```lets-tracker
comment-add task=<task-id> body="Idea document: .lets/plans/<ARTIFACT basename>"
```

Output: the saved path and one line - "Idea saved - run `/lets:plan` on this task to turn it into a plan."

## Step 1: Capture the Goal

**Parse the argument:** strip a `--fast` token if present (sets fast mode), a `--solo` token (team mode off - `protocol/agents.md` `## Team mode`; route gets `solo`) and an `--idea` token (sets idea mode, `## --idea mode`); the rest is the feature goal.

**If a feature goal was provided:** use it.

**If no goal provided:** ask:

> "What are you trying to build or change?"

Wait for answer before proceeding.

## Step 2: Active Task Context

Use the **detect-task** skill to find the active task: `Skill(skill: "lets:detect-task")`.

If Step 1 captured an explicit `<task-id>` argument (e.g. an interactive `--flow plan` launch into a fresh worktree), resolve-and-claim it per the **detect-task** *explicit task-id argument* convention - pointer only, don't re-paraphrase. `--orc` is stripped per that convention before the task-id test.

If task found:
```lets-tracker
show task=<task-id>          # returns {id,title,status,url,description}
comment-list task=<task-id>  # existing comments; absent -> continue with the description alone and say so
```

Load: title, description, existing comments, plus any further field the adapter's `show` declares in `returns:` (beads declares `design`).

**Idea input (normal mode).** Look for an idea document on this task and, when one exists, Read it and treat it as input to Step 3:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
ls -t "$LETS_PROJECT_ROOT/.lets/plans/"*"-{task-id}-idea"*.md 2>/dev/null | head -1
```

If no task found, warn:
> "No active task detected. Every session needs a task. Create one (the `create-task` skill) or pick from the tracker's `ready` view."

Do not block - continue if user acknowledges.

## Step 3: Clarifying Questions

**Ask questions BEFORE exploration.** Scope must be clear before launching expensive agents.

Based on (goal + task description), identify unknowns that would change the architecture.

Present ALL questions at once - max 5, min 2.

Categories to draw from:
- **Scope**: What's explicitly OUT of scope?
- **Behavior**: Edge cases, error handling, user-facing behavior
- **Constraints**: Performance, compatibility, must-not-break areas
- **Success criteria**: How will we know it's done?
- **Unknowns**: Technical unknowns that need spiking first

```
Before exploring the codebase, I need to clarify scope:

1. {question}
2. {question}
...

Answer all at once.
```

Wait for user answers before proceeding.

An answer that is a limit or a working mode for this task (e.g. the "What's explicitly OUT of scope?" answer, "fast, no ceremony", "I'll test it myself") -> record it at once, append-only (tracker protocol loaded in Step 1's block; load it here unless its text is in your current context):

```lets-tracker
comment-add task=<task-id> body="[scope-limit] <owner's words>"   # a limit; use [mode] for a working mode
```

## Step 3.5: Scope block

`Skill(skill: "lets:scope-block", args: "task=<Step 2 id or none> plan=none")` - built once here and reused by every later dispatch of this run (rebuilt per the skill's `## Reuse` rule). Every `{scope_block: <audience>}` slot below renders its output plus that audience's line. It asks nothing.

## Step 4: Codebase Exploration

Gather project context:

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
cat "$LETS_PROJECT_ROOT/CLAUDE.md" 2>/dev/null | head -200
```

### --fast: exploration without one-shot agents

**If `--fast` is set:** skip the explorer-dispatch phase below (Exploration Strategy, Show Exploration Plan, Launch Explorers). In a team worktree `--fast` dispatches no one-shot agent, but the team's members take part: the Codebase Map from the explorer route, the designs from the architect route, the evaluation from the roster's domain roles - each through `op=route ... fallback=inline` (a member may be spawned on first need); outside a team worktree, or with `--solo`, it stays orchestrator-only. In a team worktree first `Skill(skill: "lets:member-run", args: "op=route command=plan roles=explorer fallback=inline")` (`--solo` adds `solo`): a `member` or `spawn` line -> the team's explorer maps every focus area as Launch Explorers' **Team mode** says (one brief, read with `op=receive`), and its map is the Codebase Map; an `inline` line or `TEAM off` -> build the Codebase Map yourself:

- Read/Grep/Glob the files relevant to the feature goal + user clarifications, on demand - prioritize the entry points, the modules the feature touches, and the existing patterns it should follow.
- Iterate: read a file, learn something, decide what to read next. Stop when you can describe the relevant surface confidently.
- Synthesize the same `## Codebase Map` structure (sections by area), then go to the **Checkpoint: Exploration Review** below (same checkpoint, same options).
- Note any area you couldn't cover ("didn't read X - low confidence there") so the user can ask for more.

Then jump to **Checkpoint: Exploration Review**.

### Exploration Strategy

*(full mode only - skipped under `--fast`)*

Decide how many explorers to launch and what each should focus on.

The explorer's role across LETS is the FACT route of `protocol/roles.md`; here it maps, and the command decides.

**Inputs for decision:**

```bash
LETS_PROJECT_ROOT=$(git rev-parse --show-toplevel)
FILE_COUNT=$(find "$LETS_PROJECT_ROOT" -type f \
  -not -path '*/.git/*' \
  -not -path '*/node_modules/*' \
  -not -path '*/vendor/*' \
  -not -path '*/dist/*' \
  -not -path '*/.next/*' \
  -not -path '*/build/*' \
  -not -path '*/__pycache__/*' \
  | wc -l | tr -d ' ')
```

Based on the **feature goal**, **user clarifications**, **project size**, and **task description**, identify distinct focus areas that need exploration. Each focus area becomes one explorer agent.

**Guidelines for choosing focus areas:**
- Each explorer should have a clear, non-overlapping focus
- Small isolated feature -> 1-2 explorers (e.g., "map existing auth code", "map test patterns")
- Cross-cutting feature -> 3-5 explorers (e.g., one per module/layer it touches)
- Large-scale refactor or unclear scope -> 5-10 explorers (one per area of concern)
- Subagents have a separate rate limit - prefer more exploration when uncertain

**Confirmation gate:** If planning to launch more than 10 explorers: `{LETS_GATES}` is `strict` -> the question below; otherwise (missing reads as `standard`) -> print `Launching {N} explorers` and launch all.

Ask: gate confirm
```
AskUserQuestion(
  questions=[{
    question: "Planning {N} explorers for this feature. That's a lot - confirm?",
    header: "Confirm",
    options: [
      { label: "Launch all", description: "{N} explorers, thorough coverage" },
      { label: "Reduce", description: "Suggest fewer, more focused explorers" }
    ],
    multiSelect: false
  }]
)
```

### Show Exploration Plan

Before launching, display the plan:

```
## Codebase Exploration

Project: {FILE_COUNT} source files
Feature: {feature goal, abbreviated}
Explorers: {N}

1. {focus area 1} - {what this explorer will map}
2. {focus area 2} - {what this explorer will map}
...

> Subagents have a separate rate limit - no cost to your conversation.

Launching...
```

### Launch Explorers

Read `${CLAUDE_PLUGIN_ROOT}/protocol/agents.md` before this step unless its text is in your current context.

**Team mode** (`protocol/agents.md` `## Team mode`): `Skill(skill: "lets:member-run", args: "op=route command=plan roles=explorer fallback=one-shot")` first (`--solo` adds `solo`). A member line gets ALL focus areas as the items of one brief; the explorer Task calls below are the fallback's.

Open the run: `Skill(skill: "lets:agent-report", args: "op=open command=plan task={task-id} names=explorer-1,...,explorer-N")` (task omitted when none). Each explorer prompt starts with its `REPORT_FILE:` line.

**CRITICAL: Launch ALL explorer agents in a SINGLE message with multiple Task tool calls.**

For each focus area, launch one explorer:

```
Task(
  subagent_type="lets:explorer",
  prompt="REPORT_FILE: {this explorer's path from op=open}

{FOCUS AREA} EXPLORATION. {One-line description of what to find.}

FEATURE GOAL: {feature goal from Step 1}
USER CLARIFICATIONS: {answers from Step 3}

{scope_block: advise}

YOUR FOCUS:
{specific bullets tailored to this focus area}

Return the structured exploration report as defined in your system prompt.
Focus ONLY on {focus area} - other explorers cover other areas."
)
```

**If any explorer fails, returns no useful data, or is a `GAP` after the collect below:**
- Note the gap explicitly in the Codebase Map ("No data for {area} - explorer failed")
- Ask user: "Explorer {N} couldn't map {area}. Continue with partial data, or should I explore {area} manually?"

### Synthesize Codebase Map

When explorers were dispatched in this run - one-shot (full mode) or the team's explorer (any mode): `Skill(skill: "lets:agent-report", args: "op=collect dir={REPORT_DIR} names=explorer-1,...,explorer-N")`, and each member with `op=receive` - READ EVERY REPORT IN FULL; an explorer `GAP` takes the "If any explorer fails" branch above. Keep every `GAP` for Step 9.

After all explorers return, synthesize a combined codebase map with one section per explorer:

```
## Codebase Map

{For each explorer that returned results:}
### {Focus Area} (from Explorer {N})
{key findings synthesized from this explorer's report}

{End for}
```

### Checkpoint: Exploration Review

Show the codebase map to user. `{LETS_GATES}` is `strict` -> ask the question below; otherwise -> print `Codebase map ready - continuing to approaches` and proceed as **Continue** (the user can still ask or re-explore in their next message):

Ask: gate confirm
```
AskUserQuestion(
  questions=[{
    question: "Codebase map ready. How to proceed?",
    header: "Codebase",
    options: [
      { label: "Continue", description: "Looks good, let's discuss approaches" },
      { label: "Questions", description: "I have questions about the findings" },
      { label: "Re-explore", description: "Missing context, explore a specific area" }
    ],
    multiSelect: false
  }]
)
```

**Handle response:**
- **Continue** -> proceed to Step 5
- **Questions** -> answer user's questions about findings, then ask checkpoint again
- **Re-explore** -> ask what area to explore, launch targeted explorer, update codebase map, ask checkpoint again - `op=add` a fresh name (`explorer-n{n}`; `op=open command=plan ...` when this run has no `REPORT_DIR` yet), the prompt's `REPORT_FILE:` line, then `op=collect` for that name - READ EVERY REPORT IN FULL - before the map is updated; in team mode route `roles=explorer` first and a member line gets the one item, read with `op=receive`
- **Other** (free text) -> treat as question or correction, address it, ask checkpoint again

## Step 5: Approach Discussion

Based on (codebase map + goal + user clarifications), propose concrete implementation approaches.

### Formulate Approaches

Analyze exploration findings and propose 2-4 approaches. Each approach must be:
- **Concrete** - derived from what explorers found in THIS codebase, not abstract labels
- **Distinct** - each takes a meaningfully different path (not just "do more" / "do less")
- **Named** - short descriptive name based on the key differentiator

**Bad approach names:** "Minimal", "Maximal", "Pragmatic" (generic, not project-specific)
**Good approach names:** "Extend existing parser", "New module with shared helpers", "Plugin architecture"

### Present to User

```
## Possible Approaches

Based on exploration, I see {N} approaches:

### A: {name}
{2-3 sentences: what it does, key trade-off}

### B: {name}
{2-3 sentences: what it does, key trade-off}

### C: {name} (if applicable)
{2-3 sentences: what it does, key trade-off}
```

Then ask which to develop into full architecture designs:

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Which approaches should I develop into full architecture designs?",
    header: "Approach",
    options: [
      { label: "A: {name}", description: "{1-line summary}" },
      { label: "B: {name}", description: "{1-line summary}" },
      { label: "C: {name}", description: "{1-line summary}" (if applicable) },
      { label: "Discuss first", description: "I have questions or want to adjust" }
    ],
    multiSelect: true
  }]
)
```

**Handle response:**
- **1+ approaches selected** -> proceed to Step 6 with selected approaches
- **Discuss first** -> open discussion, user asks questions or suggests modifications, then present updated approaches and ask again
- **Orchestrator offer (Act)** -> per the Orchestrator offer protocol (load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer): while the offer is shown, the last slot is `{ label: "Ask orchestrator", description: "Stay at this gate; /lets:orc ask which approaches to develop" }` instead of "Discuss first" - **Other** (free text) already opens the same discussion.
- **Ask orchestrator** (alone or with approaches picked) -> `Skill(skill: "lets:orc", args: "verb=ask footer=none text=Planning {goal}. Approaches: {names with one-line trade-offs}. Which would you develop?")` first. After the reply is relayed, show this gate again without that option ("Discuss first" is back) - the user picks.
- **Other** (free text) -> treat as new approach idea or modification, incorporate and re-present

## Step 6: Architecture Design

### --fast: design without one-shot agents

**If `--fast` is set:** skip the architect dispatch (Architect Brief, parallel launch). In a team worktree `--fast` dispatches no one-shot agent, but the team's members take part: the Codebase Map from the explorer route, the designs from the architect route, the evaluation from the roster's domain roles - each through `op=route ... fallback=inline` (a member may be spawned on first need); outside a team worktree, or with `--solo`, it stays orchestrator-only. In a team worktree first `Skill(skill: "lets:member-run", args: "op=route command=plan roles=architect fallback=inline")` (`--solo` adds `solo`; a later phase of this run passes `team=<c>`): a `member` or `spawn` line -> the team's architect designs each selected approach as the Architect Brief's **Team mode** says (one item per approach, read with `op=receive`); an `inline` line or `TEAM off` -> draft the architecture yourself for each approach the user selected in Step 5 - using the codebase map, the user's clarifications, and your own analysis. Produce the same `## {Approach Name}` shape (Summary / Components / Files / Data Flow / Trade-offs) for each. Present the design(s) to the user, then go to **Checkpoint: Architecture Review** below (same checkpoint, same options).

Then jump to **Checkpoint: Architecture Review** (use the multi-approach or single-approach variant as applicable).

### Architect Brief

*(full mode only - skipped under `--fast`)*

**Team mode** (`protocol/agents.md` `## Team mode`): `Skill(skill: "lets:member-run", args: "op=route command=plan roles=architect fallback=one-shot")` first (`--solo` adds `solo`; a later phase of this run passes `team=<c>`). A member line gets one item per selected approach; the architect Task calls below are the fallback's.

Launch one architect agent per selected approach. Each gets a focused brief with user's decisions baked in. Name their report files first - `Skill(skill: "lets:agent-report", args: "op=add dir={REPORT_DIR} names=architect-a,architect-b,...")` when this run already has a `REPORT_DIR`, else `op=open command=plan task={task-id} names=architect-a,...` - and put each architect's `REPORT_FILE:` line right after `ultrathink`.

The architect's role across LETS is the PLAN-CHANGE route of `protocol/roles.md`.

For each selected approach:

```
Task(
  subagent_type="lets:architect",
  prompt="ultrathink

REPORT_FILE: {this architect's path from op=add}

DESIGN MODE: {approach name}.

Design a detailed architecture for this specific approach.

PROJECT CONTEXT:
{CLAUDE.md summary}

FEATURE GOAL: {goal}
USER CLARIFICATIONS: {answers from Step 3}
{scope_block: build}
APPROACH TO DEVELOP: {approach description from Step 5, including any user input from discussion}

CODEBASE MAP:
{combined exploration output from Step 4}

INSTRUCTIONS:
- Develop THIS specific approach into a full architecture
- Be specific: exact files, exact functions, exact interfaces
- Follow existing codebase patterns found by explorers
- Include user's decisions and preferences from the discussion

OUTPUT:
## {Approach Name}

### Summary
{2-3 sentences - what and why}

### Components
{each component: file path, responsibility, key interface}

### Files
- Create: {list with purpose}
- Modify: {list with what changes}

### Data Flow
{entry -> processing -> output}

### Trade-offs
- Pro: {advantages}
- Con: {limitations}
- Risk: {what could go wrong}

### Scope proposals
{what this approach would add beyond the scope, each with its size; none -> \"none\"}"
)
```

**CRITICAL: Launch ALL architect agents in a SINGLE message with multiple Task tool calls.**

**If any architect fails:** Note which approach failed. If 2+ remain, continue. If only 1 remains, present it and ask user if they want to re-run the failed one or proceed.

### Checkpoint: Architecture Review

When architects were dispatched - one-shot (full mode) or the team's architect (any mode): `Skill(skill: "lets:agent-report", args: "op=collect dir={REPORT_DIR} names=architect-a,...")`, and each member with `op=receive` - READ EVERY REPORT IN FULL; an architect `GAP` is the "If any architect fails" branch. Keep every `GAP` for Step 9.

After all architects return, present results.

**If multiple approaches were developed:**

```
## Architecture Designs

### {Approach A name}
{summary}
- Files: {N} create, {M} modify
- Key trade-off: {main pro vs con}

### {Approach B name}
{summary}
- Files: {N} create, {M} modify
- Key trade-off: {main pro vs con}
```

Each design's `### Scope proposals` are listed under its summary, separately from its trade-offs, with their sizes - the owner decides them, never the architecture.

Then one paragraph (core `### Response Footer`, Act): how it works now, each approach's consequence, the recommendation - its option first, `(Recommended)` in the label.

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Which architecture to proceed with?",
    header: "Architecture",
    options: [
      { label: "{Approach A name}", description: "{1-line summary}" },
      { label: "{Approach B name}", description: "{1-line summary}" },
      { label: "Combine", description: "Mix ideas from multiple approaches" },
      { label: "Adjust", description: "Change requirements and re-design" }
    ],
    multiSelect: false
  }]
)
```

**Handle response:**
- **Approach selected** -> proceed to Step 7 with chosen architecture
- **Combine** -> discuss which parts to take from each, create merged brief, re-run single architect - `op=add` a fresh name (`architect-combined-{n}`), the prompt's `REPORT_FILE:` line, then `op=collect` for that name - READ EVERY REPORT IN FULL - before the design is updated; in team mode route `roles=architect` first and a member line gets the one item, read with `op=receive`
- **Adjust** -> discuss what to change, loop back to relevant step
- **Orchestrator offer (Act)** -> per the Orchestrator offer protocol (load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer): while the offer is shown, "Combine" and "Adjust" merge into one slot `{ label: "Combine / adjust", description: "Mix approaches or change requirements, then re-design" }` and the last slot is `{ label: "Ask orchestrator", description: "Stay at this gate; /lets:orc ask which architecture to take" }`.
- **Combine / adjust** -> ask which of the two the user means, then follow that handler above.
- **Ask orchestrator** -> `Skill(skill: "lets:orc", args: "verb=ask footer=none text=Planning {goal}. Designs: {names with the key trade-off each}. Which one?")`. After the reply is relayed, show this gate again without that option (the original four) - the user picks.
- **Other** (free text) -> treat as modification request, adapt

**If only 1 approach was developed:**

Show the architecture design. `{LETS_GATES}` is `strict` -> ask below; otherwise -> print `Architecture design ready - continuing to expert evaluation` and proceed as **Continue**:

Ask: gate confirm
```
AskUserQuestion(
  questions=[{
    question: "Architecture design ready. Proceed?",
    header: "Design",
    options: [
      { label: "Continue", description: "Looks good, proceed to expert evaluation" },
      { label: "Adjust", description: "I want to change something first" }
    ],
    multiSelect: false
  }]
)
```

## Step 7: Expert Evaluation

### --fast / Self-evaluation: evaluation without one-shot experts

**If `--fast` is set, OR the user picks "Self-evaluation" at the Expert Selection checkpoint below:** no one-shot expert. In a team worktree `--fast` dispatches no one-shot agent, but the team's members take part: the Codebase Map from the explorer route, the designs from the architect route, the evaluation from the roster's domain roles - each through `op=route ... fallback=inline` (a member may be spawned on first need); outside a team worktree, or with `--solo`, it stays orchestrator-only. In a team worktree with roster domain roles (not `--solo`) route them first - `Skill(skill: "lets:member-run", args: "op=route command=plan roles=<the roster's domain roles, bare> fallback=inline")`, announced `<roles> join from the team` (`protocol/agents.md` `## Team mode` item 8) - one item each, collected as **Checkpoint: Evaluation Results** says; the lead's self-evaluation below sits beside their reports. (`--fast` skips the Suggest Experts / Expert Selection / Dispatch steps entirely; the gate option lands here as the chosen answer.) Self-evaluate the chosen architecture from project context: name the real risks, the proportionality concerns (overengineering / underspec), and the trade-offs. Present them in the same `## Expert Evaluation` shape (a short list of findings + the same two lists: Risks (defects) and Scope proposals), then add:

> *This evaluation skipped the expert agents. For a second opinion before executing, run `/lets:opinion` or `/lets:review --plan` after the plan is saved.*

Then go to the **Checkpoint: Evaluation Results** below (same checkpoint, same options).

### Suggest Experts

*(full mode only - skipped under `--fast`)*

Evaluate the chosen architecture with domain experts.

Based on what the feature touches, suggest relevant experts:

| Feature touches... | Suggest expert |
|--------------------|---------------|
| Auth/security | `lets:security` |
| Database/schema | `lets:database` |
| API endpoints | `lets:backend` |
| UI/components | `lets:frontend` |
| Docker/CI/deploy | `lets:devops` |
| Tests/coverage | `lets:qa` |

**Always suggest:** `lets:pragmatist`
**Never suggest:** `lets:architect` (designed the option - can't evaluate own work)
**On request:** `lets:actor` (external personality - user must provide source. Use **actor-fetch-personality** skill)

### Checkpoint: Expert Selection

Ask: choice
```
AskUserQuestion(
  questions=[{
    question: "Which experts should evaluate the architecture?",
    header: "Experts",
    options: [
      { label: "Full panel (Recommended)", description: "Pragmatist + N domain experts based on feature. Separate rate limit." },  /* in a team worktree with roster domain roles: "Pragmatist + N one-shot experts; {roles} join from the team either way" */
      { label: "Pragmatist only", description: "Quick evaluation, just overengineering check" },
      { label: "Self-evaluation", description: "No agents - orchestrator critiques its own architecture (risks, overengineering, trade-offs)" },
      { label: "Skip evaluation", description: "Architecture is solid, go straight to plan" }
    ],
    multiSelect: false
  }]
)
```

**Handle response:**
- **Full panel** -> dispatch recommended experts
- **Pragmatist only** -> dispatch only pragmatist
- **Self-evaluation** -> no subagents: run the self-evaluation from "### --fast / Self-evaluation: evaluation without one-shot experts" above (same `## Expert Evaluation` shape + the second-opinion note), then go to **Checkpoint: Evaluation Results**. Unlike **Skip**, this still produces an evaluation - it just spends no one-shot agent budget. In a team worktree the roster's domain roles are routed and collected beside it whatever the answer (`--solo` off).
- **Skip evaluation** -> no one-shot expert. In a team worktree with roster domain roles (not `--solo`) they are routed and collected whatever the answer - Dispatch Experts' **Team mode** with no picked expert and `fallback=inline` (a busy or dismissed member never becomes a one-shot expert), then **Checkpoint: Evaluation Results** - else proceed directly to Step 9 (Plan Generation)
- **Other** (free text) -> parse expert names from text, dispatch selected

### Dispatch Experts

**Team mode** (`protocol/agents.md` `## Team mode`): `Skill(skill: "lets:member-run", args: "op=route command=plan roles=<the picked experts plus the roster's domain roles, bare> fallback=one-shot")` first (`fallback=inline` on the Skip / Self-evaluation path, where no one-shot expert runs; `--solo` adds `solo`; a later phase of this run passes `team=<c>`) - the picked experts plus the roster's domain roles (`## Team mode` item 8: announced `<roles> join from the team`). Roster roles go to members, one item each; the rest are announced one-shots. `lets:architect` stays never-suggested (Suggest Experts above).

Name the experts' report files first: `Skill(skill: "lets:agent-report", args: "op=add dir={REPORT_DIR} names={comma-separated agent short names}")` when this run already has a `REPORT_DIR`, else `op=open command=plan task={task-id} names=...`. Each prompt carries its `REPORT_FILE:` line right after `ultrathink`.

**CRITICAL: Launch ALL selected agents in a SINGLE message.**

For each expert:

```
Task(
  subagent_type="lets:{agent-name}",
  prompt="ultrathink

REPORT_FILE: {this expert's path from op=add}

MODE: plan

Evaluate an architecture design for a feature.

FEATURE GOAL: {goal}
{scope_block: judge}

CHOSEN ARCHITECTURE:
{full architect output for chosen approach}

{If actor agent: include PERSONALITY block from actor-fetch-personality skill}
PERSONALITY:
{fetched personality content - only for lets:actor, omit for other agents}"
)
```

### Checkpoint: Evaluation Results

When experts or roster domain members were dispatched (one-shot experts: Full panel / Pragmatist only / named; members: any mode): `Skill(skill: "lets:agent-report", args: "op=collect dir={REPORT_DIR} names={the expert names}")`, and each member with `op=receive` - READ EVERY REPORT IN FULL; a gap renders as "**{Expert}:** no report ({state})". Keep every `GAP` for Step 9.

After all experts respond, present findings:

```
## Expert Evaluation

**Pragmatist:** {verdict} - {key point}
**{Expert 1}:** {verdict} - {key point}
**{Expert 2}:** {verdict} - {key point}

### Risks (defects; a `recurring cause` first - `skills/scope-block/SKILL.md` `## Finding classes and READY`)
{consolidated list of actionable items from all experts}

### Scope proposals (the owner decides - REQUIRED first with its consequence; RECOMMENDED one line with its size)
{consolidated; none -> "none"}
```

Then (add the "Ask orchestrator" option per the Orchestrator offer protocol - Act shape; load `Skill(skill: "lets:protocol-orchestrator-offer")` here unless its text is in your current context; not loaded -> no offer):

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "How to proceed?",
    header: "Findings",
    options: [
      { label: "Discuss", description: "Explore trade-offs, challenge assumptions, probe deeper" },
      { label: "Generate plan", description: "Architecture approved, write the implementation plan" },
      { label: "Adjust architecture", description: "Fix the defects; scope proposals only on your word" },
      { label: "Ask orchestrator", description: "Stay at this gate; /lets:orc ask with the evaluation's top risks" }  /* only per Orchestrator offer */
    ],
    multiSelect: false
  }]
)
```

**Handle response:**
- **Discuss** -> proceed to Step 8 (Interactive Exploration)
- **Generate plan** -> skip to Step 9 (Plan Generation)
- **Adjust architecture** -> discuss changes, update architecture, ask again; a scope proposal enters the architecture only when the owner named it
- **Ask orchestrator** -> `Skill(skill: "lets:orc", args: "verb=ask footer=none text=Planning {goal}. The evaluation raised: {top risks}. Adjust the architecture or go to the plan?")`. After the reply is relayed, show this gate again without that option - the user picks.
- **Other** (free text) -> treat as adjustment request

## Step 8: Interactive Exploration

Deep-dive discussion to stress-test the architecture before committing to a plan. Ask probing questions, share insights, challenge assumptions.

**This step is opt-in** - user chooses "Discuss" after evaluation. For simple tasks users skip straight to plan generation.

### How It Works

This is a **conversation, not a checklist**. One question or insight at a time, building on user's responses.

### Start with Insights

Open with 2-3 insights derived from exploration + evaluation. Format:

```
## Let's explore this deeper

**Insight:** {non-obvious implication from the architecture or expert feedback}

**Insight:** {connection the user might not have considered - "X already almost exists because Y"}

**Question:** {probing question that challenges an assumption or surfaces a trade-off}
```

### Conversation Loop

After each user response:

1. **Acknowledge** - brief, no fluff ("Good point." / "That changes things.")
2. **Build** - add an insight or connection based on their answer
3. **Probe** - ask the next question that goes deeper or shifts angle

### Question Types to Draw From

- **Assumption challenges:** "You're assuming X - what if Y instead?"
- **Edge case probes:** "What happens when Z?"
- **Trade-off surfacing:** "This gives you A but costs B - is that worth it?"
- **Scope questions:** "Do you actually need X, or is Y enough for now?"
- **Integration risks:** "How does this interact with {existing thing from exploration}?"
- **Future-proofing:** "If requirements change to include X, does this design bend or break?"
- **User perspective:** "From the end user's view, what changes?"

### What Makes Good Insights

- Connect dots between exploration findings and user's goals
- Surface things that "almost exist" in the codebase
- Flag where the architecture diverges from existing patterns (and whether that's intentional)
- Note when expert feedback contradicts each other
- Highlight decisions that are easy to change now but expensive later

### Exit Condition

After each exchange, gauge whether to continue or wrap up. Signals to wrap up:
- User gives short answers (topic exhausted)
- Key questions have been covered
- User explicitly says "enough" / "let's move on"

When ready to wrap up: `{LETS_GATES}` is `strict` -> ask below; otherwise -> print `Generating the plan` and proceed as **Generate plan**:

Ask: gate confirm
```
AskUserQuestion(
  questions=[{
    question: "Ready to generate the plan?",
    header: "Plan ready",
    options: [
      { label: "Generate plan", description: "Discussion complete, write the implementation plan" },
      { label: "Keep exploring", description: "More to discuss" },
      { label: "Adjust architecture", description: "Change the approach based on what we discussed" }
    ],
    multiSelect: false
  }]
)
```

**Handle response:**
- **Generate plan** -> proceed to Step 9
- **Keep exploring** -> continue conversation loop
- **Adjust architecture** -> go back to Step 6 with updated context from discussion
- **Other** (free text) -> treat as continuation of discussion

### Record Key Findings

After exploration ends, if active task exists:

```lets-tracker
comment-add task=<task-id> body="Exploration insights:
- {key insight 1}
- {key insight 2}
- {decision or trade-off confirmed}"
```

## Step 9: Plan Generation

Write a detailed implementation plan for the chosen architecture.

> **Keep in sync:** the two banner lines (`THIS PLAN IS NOT A GO` header, `REMINDER: do not start writing code` footer) are byte-identical in plan-workflow.md Step 4 (applied at save time) - change both or neither. The stop sentences in this file's Output, review.md / check.md plan mode, and lets-rules.md all end with the same grep-able clause `run `/lets:execute` when ready.`

### Plan Format

```markdown
# {Feature Name} - Implementation Plan

**Task:** {task-id}
**Date:** {YYYY-MM-DD}
**Goal:** {what is asked, 1-3 sentences - from the task description, every comment that changes what is asked (the rule of scope-block `## Inputs` item 5: never a progress note, commit / PR record or review note; the newer one wins) and the Step 3 answers; every later review judges against this line}
**Approach:** {chosen option name and summary}

> **STOP - THIS PLAN IS NOT A GO.** Execute it ONLY through `/lets:execute` (its own approval gate - plan mode inline, or the Start gate of a delegated run - is the only code-write approval). NEVER implement this plan directly. "ok" / "approved" / a review verdict on this document is NOT a request to write code.

---

## Context

### Codebase Map
{condensed from Step 4 - only parts relevant to chosen approach}

### Key Decisions
- Working mode: {the owner's words, or "default"}
- {decision 1}: {rationale}
- {decision 2}: {rationale}

### Non-Goals (out of scope)
- Owner limits (hard): {the owner's words, or "none stated"}
- {thing 1}
- {thing 2}

{only when an explorer, architect or expert phase - or a repeat dispatch - left a GAP}
### Coverage gaps
- {phase}: {name} did not report ({state}) - {what the plan was built without}

---

## Implementation

### Task 1: {Component/Step Name}

**Risk:** {high|low}

{only when this task depends on plan prose outside Key Decisions / Non-Goals:}
READ FIRST: {plan section name} - a delegated brief carries only Key Decisions, Non-Goals and this task's own section

**Files:**
- Create: `exact/path/to/file.ext` - {purpose}
- Modify: `exact/path/to/existing.ext` - {what changes}

**Step 1.1: {action}**

{complete code snippet - no placeholders, no "add here" comments}

**Step 1.2: {action}**

...

**Verify:**
Run: `{verification command}` - one check per command, and one batched run of this task's tests (e.g. one `go test -run 'A|B|C'`, not one run per test); never `cmd && check; test $? -eq 1`, which passes when `cmd` itself fails
Expected: {what output looks like}

**Commit:**
git add {specific files}
git commit -m "{type}: {message}"

---

### Task 2: {Next Component}

...

---

## Verification

When all tasks complete:
- [ ] {check 1 with specific command}
- [ ] {check 2 with specific command}

## Success Criteria
- [ ] {measurable outcome 1}
- [ ] {measurable outcome 2}

{only when the plan proposes more than one PR:}
## Delivery
- PRs: {list} - default is ONE PR with per-task commits
- Calendar cost: {N} sequential review rounds
- Each later PR: blocked by the previous MERGE | only needs a rebase

---

> **REMINDER: do not start writing code from this plan. The user runs `/lets:execute` when ready - nothing happens before that.**
```

### Plan Quality Gates

Before saving, verify the plan passes these gates:
- Every task is 15-60 minutes of work
- Every code snippet is complete (no `// TODO` or `// implement here`)
- Every task that touches existing code names exact files and functions
- Every task that creates new code shows the interface (signatures, types)
- Every task has a verification step with expected output
- Every logical unit has a commit point
- Every task that carries a commit point states `**Risk:** high|low` under its heading - `high` when it holds a gate, fail-closed logic, security logic or git-destructive logic, `low` otherwise; a missing Risk line is read as `high` (`/lets:execute` reviews by it). Keep in sync: the same rule is in `plan.workflow.js` (`planPrompt`, `planReviewPrompt`)
- File paths are exact and verified against explorer findings
- The STOP banner (`THIS PLAN IS NOT A GO`) is the first thing after the title block and the REMINDER footer is the last line - a plan without them is not finished
- No Verify masks a failure: each check is its own command with its own Expected - `cmd && git grep -q X; test $? -eq 1` passes when `cmd` fails
- A task that depends on any prose section other than Key Decisions and Non-Goals opens with `READ FIRST: <section>` - `/lets:execute`'s delegated brief carries only those two sections and the task itself
- Every file a step names is in that task's **Files:** list; task order respects dependencies (no task uses what a later task creates); sample code agrees with its Verify (the command exercises the code shown and Expected matches it); a global config change names the tests it touches.
- Verify cost: per task one batched run of its tests; planted red/green defects only on `Risk: high` tasks, as few as prove the point.
- Non-Goals fit in 8 bullets - they ride every agent prompt through the SCOPE block.

> **Keep in sync:** the first three bullets above also live in `skills/plan-workflow/plan.workflow.js` (`planPrompt`, and `planCheckPrompt`'s `[Feasibility]` for the first) and `commands/check.md` `--plan` `[Feasibility]` (the first).

- More than one PR -> a `## Delivery` section shows the calendar cost of sequential reviews, whether each later part is blocked by the previous MERGE or only needs a rebase, and keeps one PR with per-task commits as the default unless a merge dependency is real

## Step 10: Save & Output

### Save Plan

Resolve the path via `Skill(skill: "lets:artifact-path", args: "kind=plan ext=md task={TASK_ID}")` (TASK_ID from Step 2; omit `task=` when none) and Write the plan to the echoed `ARTIFACT_FILE` VERBATIM. Shape: `.lets/plans/{date}-{HHMM}-{task-id}-plan[-vN].md`, e.g. `.lets/plans/2026-08-22-0210-lets-05c4s-plan.md`. The task id is the identity (branch slug not needed); a second plan in the same minute becomes `-v2` - never overwritten. `.lets/` is shared across worktrees, so NEVER hand-build the path (lets-05c4s).

### Record in the Tracker

If active task found:
```lets-tracker
comment-add task=<task-id> body="## Plan: {feature name}

Approach: {chosen option name}
Tasks: {N} implementation tasks
Key files: {top 3-5 files}
Plan: {saved plan path}
{when any GAP: Coverage gaps: {phase}: {name} ({state}), ...}"
```

### Show Output

```
## Plan Ready: **{task title}** (`{task-id}`)

Saved: `{ARTIFACT_FILE}`
Built: {full flow (explorer + architect + expert agents) | fast mode (no one-shot agents; team: <roles that took part>) | fast mode (orchestrator-only - no subagents)}
{when any GAP: one line per gap - {phase}: {name} did not report ({state})}

### Approach
{chosen option - 2 sentences}

### Tasks
1. {task 1 name}
2. {task 2 name}
...

### Key Decisions
- {decision 1}
- {decision 2}

**Plan saved. I will not write any code from it - run `/lets:execute` when ready.**

Want a clean context before executing? Run `/clear` then `/lets:execute` - the task stays active.
```

```
┌─ LETS ─────────────────────────────┐
│  Check plan?   /lets:check --plan  │
│  Review plan?  /lets:review --plan │
│  Execute?      /lets:execute       │
└────────────────────────────────────┘
```

(In fast mode, nudge `/lets:check --plan` or `/lets:review --plan` first - no one-shot agent reviewed the plan; in a team worktree name the members that did (`Built:`).)

## Rules

- **THE PLAN IS THE END OF THIS COMMAND.** After the Plan Ready output, STOP. The next user message - "ok", "approved", "+", a question, an edit request - is about the document, never a go for code. Edit the plan if asked; answer questions; otherwise reply "Plan accepted - run `/lets:execute` when ready." Applies identically to `--fast`.
- **NEVER write code** outside the plan document in `.lets/plans/`
- **NEVER skip clarifying questions** (Step 3) - vague input produces vague plans, in fast mode too
- A phase transition that chooses between options asks; a pure Proceed? asks only at `strict`
- **NEVER hardcode approach names** like "Minimal/Maximal/Pragmatic" - derive from exploration context
- **ALL parallel agents in a SINGLE message** - never sequential when parallel is possible
- **`--fast` skips one-shot subagent dispatch only; in a team worktree its members still take part** - it does NOT skip the clarifying questions, the checkpoints (each by its level), the discussion, or any user approval gate. Output plan format is identical; record which mode was used in the Plan Ready output.
- **Exact file paths** in plan - verified against explorer findings (or orchestrator's own reads in fast mode)
- **Complete code snippets** - no stubs, no "implement X here"
- **Plan is the artifact** - session ends when plan is saved
- Respond in user's language
