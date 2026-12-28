// ── META (required, pure literal) ──
export const meta = {
  name: 'lets-plan-workflow',
  description: 'Autonomous planning: explore, propose one approach (more only on a real fork), architect, judge against a rubric, evaluate, synthesize a plan - all off-context',
  phases: [
    { title: 'Explore' }, { title: 'Approaches' }, { title: 'Architect' },
    { title: 'Judge' }, { title: 'Evaluate' }, { title: 'Plan' },
    { title: 'Plan Review' }, { title: 'Revise' }, { title: 'Plan Check' }, { title: 'Refine' },
  ],
}

// ── ARGS (defensive parse - the runtime may deliver args as a JSON string) ──
const input = typeof args === 'string' ? JSON.parse(args) : (args || {})
const { goal, rubric, scopeBlock, projectRoot } = input
// FAST = lean off-context budget (~7 agents): collapse the upstream panels to 1 agent each and
// skip the heavy Plan Review/Revise pass below (the quick Plan Check/Refine still runs).
// Distinct from native /lets:plan --fast (in-context, no one-shot agents).
// Default (no flag) = byte-identical to standard.
const FAST = !!input.fast
const MODE = FAST ? 'fast' : 'standard'  // single source for counts.mode on every return (don't duplicate the ternary)
const FOCUS = (input.focusAreas && input.focusAreas.length)
  ? (FAST ? [{ name: 'general', hint: input.focusAreas.map(f => `${f.name}: ${f.hint || ''}`).join('; ') || 'overall structure and integration points' }] : input.focusAreas)
  : [{ name: 'general', hint: 'overall structure and integration points relevant to the goal' }]
const JUDGES = (input.judges && input.judges.length)
  ? (FAST ? [input.judges[0]] : input.judges)
  : (FAST ? [{ name: 'pragmatist' }] : [{ name: 'pragmatist' }, { name: 'backend' }, { name: 'security' }])
const EXPERTS = (input.experts && input.experts.length)
  ? (FAST ? [input.experts[0]] : input.experts)
  : (FAST ? [{ name: 'skeptic' }] : [{ name: 'skeptic' }, { name: 'pragmatist' }])
const PLAN_REVIEWERS = (input.planReviewers && input.planReviewers.length) ? input.planReviewers : [{ name: 'architect' }, { name: 'pragmatist' }]
const PLAN_CHECKER = input.planChecker || { name: 'pragmatist' }

// ── BUDGET (KEEP IN SYNC with plan-workflow.md Step 2.5) ──
// `model` overrides the model of every spawned agent (absent = each agent's own default).
// `budget` caps per-stage agent counts; it can only LOWER a stage (never add agents), every
// value is clamped to MIN/MAX, and every clamp or dropped item is logged in counts.budget.drops.
// No budget and no model = every helper below is the identity, so a default run is unchanged.
const MODEL = (typeof input.model === 'string' && /^[A-Za-z0-9.\[\]_-]{1,64}$/.test(input.model)) ? input.model : null
const RAW_BUDGET = (input.budget && typeof input.budget === 'object') ? input.budget : null
const MIN = { explorers: 1, approaches: 1, judges: 1, evaluators: 0, plan_reviewers: 0, plan_checker: 0 }
const MAX = { explorers: 5, approaches: 4, judges: 5, evaluators: 5, plan_reviewers: 4, plan_checker: 1 }
const CAPS = {}, DROPS = []
if (RAW_BUDGET) for (const k of Object.keys(MIN)) {
  if (RAW_BUDGET[k] == null) continue
  const n = Math.trunc(Number(RAW_BUDGET[k]))
  const c = Number.isFinite(n) ? Math.min(MAX[k], Math.max(MIN[k], n)) : null
  if (c == null) continue
  if (c !== n) DROPS.push({ stage: k, clamped: true, requested: RAW_BUDGET[k], applied: c })
  CAPS[k] = c
}
function agentOpts(opts) { return MODEL ? { ...opts, model: MODEL } : opts }
function capStage(stage, list, labelOf) {
  const cap = CAPS[stage]
  if (cap == null || list.length <= cap) return list
  const kept = list.slice(0, cap), dropped = list.slice(cap)
  DROPS.push({ stage, kept: kept.length, dropped: dropped.length, dropped_labels: dropped.map(labelOf) })
  return kept
}
function budgetOut() { return { model: MODEL, caps: CAPS, drops: DROPS } }

// ── SCHEMAS ──
// ONE shared `proposals` property: every stage whose prompt carries the SCOPE block reports a scope
// proposal here and never in findings / risks / the plan text. Taken off each result by takeProposals().
const PROPOSALS_PROP = {
  type: 'array',
  items: {
    type: 'object', additionalProperties: false,
    properties: { class: { type: 'string', enum: ['required', 'recommended'] }, title: { type: 'string' }, consequence: { type: 'string' }, evidence: { type: 'string' }, scope_change: { type: 'string' }, size: { type: 'string' } },
    required: ['class', 'title'],
  },
}
const EXPLORE_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: {
    area: { type: 'string' },
    findings: { type: 'array', items: { type: 'object', additionalProperties: false, properties: { file: { type: 'string' }, role: { type: 'string' } }, required: ['file', 'role'] } },
    integration_points: { type: 'array', items: { type: 'string' } },
    notes: { type: 'string' },
    proposals: PROPOSALS_PROP,
  },
  required: ['area', 'findings'],
}

const APPROACHES_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: {
    approaches: {
      type: 'array',
      items: {
        type: 'object', additionalProperties: false,
        properties: { id: { type: 'string' }, name: { type: 'string' }, summary: { type: 'string' }, tradeoffs: { type: 'string' }, files_touched: { type: 'array', items: { type: 'string' } } },
        required: ['id', 'name', 'summary'],
      },
    },
    proposals: PROPOSALS_PROP,
  },
  required: ['approaches'],
}

const ARCH_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: {
    summary: { type: 'string' },
    components: { type: 'array', items: { type: 'object', additionalProperties: false, properties: { path: { type: 'string' }, responsibility: { type: 'string' } }, required: ['path', 'responsibility'] } },
    files_create: { type: 'array', items: { type: 'string' } },
    files_modify: { type: 'array', items: { type: 'string' } },
    data_flow: { type: 'string' },
    pros: { type: 'array', items: { type: 'string' } },
    cons: { type: 'array', items: { type: 'string' } },
    risks: { type: 'array', items: { type: 'string' } },
    proposals: PROPOSALS_PROP,
  },
  // lets-i85v9: only summary is hard-required. files_create/files_modify stay optional - the model
  // omits "conditionally empty" required arrays (e.g. an approach that creates no files) and then
  // thrashes on tool-layer validation (38 rejected StructuredOutput calls in the diagnosed run).
  required: ['summary'],
}

// Built at the Judge phase once the REAL approach ids exist, so `winner`/`scores[].approach`
// are enum-constrained to real ids (a judge can't name a phantom approach). Mirrors the
// option-id enum fix in opinion.workflow.js; aggregateJudges also defends, this is the schema layer.
function buildJudgeSchema(archIds) {
  return {
    type: 'object', additionalProperties: false,
    properties: {
      scores: { type: 'array', items: { type: 'object', additionalProperties: false, properties: { approach: { type: 'string', enum: archIds }, total: { type: 'integer' }, note: { type: 'string' } }, required: ['approach', 'total'] } },
      winner: { type: 'string', enum: archIds },
      rationale: { type: 'string' },
      proposals: PROPOSALS_PROP,
    },
    required: ['scores', 'winner', 'rationale'],
  }
}

const EVAL_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: {
    findings: { type: 'array', items: { type: 'object', additionalProperties: false, properties: { severity: { type: 'string', enum: ['blocker', 'suggestion', 'nit'] }, issue: { type: 'string' }, suggestion: { type: 'string' } }, required: ['severity', 'issue'] } },
    verdict: { type: 'string' },
    proposals: PROPOSALS_PROP,
  },
  required: ['findings'],
}

const PLAN_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: {
    plan_markdown: { type: 'string' },
    // The plan agent may override the judged winner when eval blockers warrant; it must self-report,
    // so the return reconciles `winner` (judged) with what the plan actually delivers (no silent override).
    delivered_approach: { type: 'string' },
    diverged_from_winner: { type: 'boolean' },
    divergence_reason: { type: ['string', 'null'] },
    proposals: PROPOSALS_PROP,
  },
  required: ['plan_markdown', 'diverged_from_winner'],
}

// Stages 7-10: review the WRITTEN plan (deep, multi-agent), quick-check it, revise between.
const PLAN_REVIEW_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: {
    verdict: { type: 'string', enum: ['APPROVED', 'NEEDS REVISION'] },
    findings: { type: 'array', items: { type: 'object', additionalProperties: false, properties: { task: { type: 'string' }, issue: { type: 'string' }, fix: { type: 'string' }, severity: { type: 'string', enum: ['blocker', 'suggestion', 'nit'] } }, required: ['issue'] } },
    proposals: PROPOSALS_PROP,
  },
  required: ['verdict', 'findings'],
}

const PLAN_CHECK_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: {
    verdict: { type: 'string', enum: ['GOOD', 'REVIEW', 'FIX'] },
    findings: { type: 'array', items: { type: 'object', additionalProperties: false, properties: { lens: { type: 'string' }, tier: { type: 'string', enum: ['BLOCKER', 'SUGGESTION'] }, issue: { type: 'string' }, fix: { type: 'string' } }, required: ['tier', 'issue'] } },
    proposals: PROPOSALS_PROP,
  },
  required: ['verdict', 'findings'],
}

const REVISE_SCHEMA = {
  type: 'object', additionalProperties: false,
  properties: { plan_markdown: { type: 'string' }, change_summary: { type: 'string' }, proposals: PROPOSALS_PROP },
  required: ['plan_markdown'],
}

// ── PURE LOGIC (KEEP IN SYNC with plan-workflow.md) ──

// Aggregate judge panel: winner = most winner-votes, tiebreak by summed per-approach totals.
// archIds is the set of REAL architected approach ids - a judge naming an unknown id can't win.
function aggregateJudges(judgeResults, archIds) {
  const totals = {}, votes = {}
  for (const id of archIds) { totals[id] = 0; votes[id] = 0 }
  const rationales = []
  for (const j of judgeResults) {
    for (const s of (j.scores || [])) { if (s.approach in totals) totals[s.approach] += s.total }
    if (j.winner in votes) votes[j.winner]++
    if (j.rationale) rationales.push(j.rationale)
  }
  const ranked = archIds.slice().sort((a, b) => votes[b] - votes[a] || totals[b] - totals[a])
  const winner = judgeResults.length > 0 && ranked.length > 0 ? ranked[0] : null
  return { winner, decision_log: { votes, totals, rationales, judges: judgeResults.length } }
}

// Scope proposals belong to the OWNER, never to another stage: take them OFF a stage result as it returns
// (before it is stored or JSON.stringified into a later prompt), collect them with stage + agent.
// KEEP IN SYNC with review.workflow.js (dedupe, the REQUIRED downgrade, numbering) and plan-workflow.md.
const PROPOSALS = []
function takeProposals(res, stage, agentName) {
  if (!res || typeof res !== 'object') return res
  const { proposals, ...rest } = res
  for (const p of (Array.isArray(proposals) ? proposals : [])) PROPOSALS.push({ ...p, stage, agent: agentName })
  return rest
}
function finalizeProposals() {
  const byTitle = new Map()
  for (const p of PROPOSALS) {
    // a REQUIRED with no named consequence is the lead's downgrade rule, in code
    const cls = p.class === 'required' && !String(p.consequence || '').trim() ? 'recommended' : p.class
    const key = String(p.title || '').toLowerCase().trim()
    const prev = byTitle.get(key)
    if (!prev) { byTitle.set(key, { ...p, class: cls, stages: [p.stage], agents: [p.agent] }); continue }
    if (!prev.agents.includes(p.agent)) prev.agents.push(p.agent)
    if (!prev.stages.includes(p.stage)) prev.stages.push(p.stage)
    if (cls === 'required' && prev.class === 'recommended') byTitle.set(key, { ...p, class: cls, stages: prev.stages, agents: prev.agents })
  }
  return [...byTitle.values()]
    .sort((x, y) => (x.class === 'required' ? 0 : 1) - (y.class === 'required' ? 0 : 1))
    .map((p, i) => ({ id: i + 1, class: p.class, title: p.title, consequence: p.consequence || '', evidence: p.evidence || '', scope_change: p.scope_change || '', size: p.size || '', stage: p.stages.join(', '), agent: p.agents.join(', ') }))
}

// ── PROMPTS (built from args) ──
const HEAD = `PROJECT_ROOT: ${projectRoot}. Do NOT read or search files outside this directory.`
// These agents run with omitClaudeMd, so the stages that design or judge the written plan read the rules themselves.
const RULES = `PROJECT RULES: read ${projectRoot}/CLAUDE.md and ${projectRoot}/.claude/rules/*.md (when present) first; the plan must follow them. They are not in your context.`
const RUBRIC_BLOCK = `RUBRIC (the steering criteria - weigh every judgment against these):\n${rubric || '(none provided)'}`
// The command renders the block (scope-block, build+judge) and its audience lines; no code-level scrub here, as for the other free-text args.
const PROPOSALS_NOTE = 'A scope proposal (REQUIRED or RECOMMENDED) goes in the `proposals` array of your structured output - never in findings, risks or the plan text.'
const scopeText = (typeof scopeBlock === 'string' && scopeBlock.trim()) ? scopeBlock.trim() + '\n' + PROPOSALS_NOTE + '\n\n' : ''

function explorePrompt(f) {
  return `${HEAD}

MODE: plan (exploration)

GOAL: ${goal}
${scopeText}
FOCUS AREA: ${f.name} - ${f.hint || ''}

Map this focus area as it relates to the goal: the relevant files and their role, integration points, and existing patterns to follow. Return structured findings. Do NOT propose solutions - just map what exists.`
}

function approachesPrompt(map) {
  return `ultrathink

${HEAD}
${RULES}

MODE: plan (approach synthesis)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
CODEBASE MAP (from explorers):
${JSON.stringify(map, null, 2)}

Propose ONE approach: the one you recommend for this codebase, concrete and grounded in the map (not an abstract label). Add another, up to four in all, only on a real fork - an option that would also work here and differs in behavior, cost, risk or reversibility. A different layout or step order of the same design is not a second approach; never add one to fill the list. Give each a stable id (A, B, C, ...), a short name, a summary, the key tradeoff, and the files it would touch.${FAST ? `\n\nORDER the approaches BEST-FIRST against the RUBRIC above (the strongest-fit approach as the FIRST array element). In fast mode ONLY the first approach is architected and judged, so its ordering is the actual selection - rank deliberately.` : (CAPS.approaches != null ? `\n\nORDER the approaches BEST-FIRST against the RUBRIC above (the strongest-fit approach as the FIRST array element). Only the first ${CAPS.approaches} will be architected and judged, so the ordering is the actual selection - rank deliberately.` : '')}`
}

function archPrompt(a, map) {
  return `ultrathink

${HEAD}

MODE: plan (architecture for one approach)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
APPROACH ${a.id} - ${a.name}: ${a.summary}
TRADEOFFS: ${a.tradeoffs || ''}

CODEBASE MAP:
${JSON.stringify(map, null, 2)}

Design THIS approach into a full architecture: components (exact file paths + responsibility), files to create, files to modify, data flow, pros, cons, risks. Follow existing patterns from the map. Be specific. Return files_create: [] (empty array) when the approach creates no new files - NEVER omit the key. Keep every string terse (no prose padding) so the JSON payload stays compact and is never truncated.`
}

function judgePrompt(archs, ids) {
  return `ultrathink

${HEAD}

MODE: plan (judge approaches against the rubric)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
You are an impartial judge. You did NOT design these. Score EACH architecture (1-10) on how well it satisfies the RUBRIC above - not on personal preference. Then pick ONE winner (use its exact approach id from: ${ids.join(', ')}) and explain why against the rubric.

ARCHITECTURES:
${JSON.stringify(archs, null, 2)}`
}

function evalPrompt(winnerArch) {
  return `ultrathink

${HEAD}

MODE: plan (evaluate the chosen architecture)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
Evaluate this CHOSEN architecture for real risks, gaps, and proportionality (overengineering / underspec) against the rubric. Report concrete findings with severity. Grep to verify claims about existing code.

CHOSEN ARCHITECTURE:
${JSON.stringify(winnerArch, null, 2)}`
}

// The section markers /lets:execute splits a plan by. KEEP IN SYNC with plan.md Plan Format and execute.md Step 4.6.
const PLAN_SHAPE = `PLAN SHAPE - /lets:execute reads these markers literally, so keep them exactly:
- title block: \`**Goal:**\` and \`**Approach:**\` lines; then \`### Key Decisions\` and \`### Non-Goals (out of scope)\`
- one \`### Task N: <name>\` heading per task, with \`**Risk:** high|low\` directly under it when the task commits
- \`**Files:**\` with one \`- Create: <path>\` or \`- Modify: <path>\` item per file, or \`**Files:** none\`
- \`**Verify:**\` with \`Run:\` and \`Expected:\`; one check per command, never \`cmd && check; test $? -eq 1\`, which passes when cmd itself fails
- \`**Commit:**\` with the git add / git commit commands, or \`**Commit:** none\` when a later task commits this work
- a task that depends on plan prose outside Key Decisions and Non-Goals opens with \`READ FIRST: <section>\`, because a delegated brief carries only those two sections and the task itself
- \`**Needs:**\` under \`**Files:**\`, only when it applies: the earlier task whose output this one uses, or a database, port, container or stand its Verify needs
- \`### Groups\` right under \`## Implementation\`, only when at least two groups exist: one \`- a: Tasks 1, 2 - why\` line per group, then \`- after all: Task N\`. Two tasks are in different groups only when they share no file (tests, generated files, CHANGELOG included), neither uses what the other adds or changes, each one's Verify passes on the base without the other, and their checks can run at the same time; in doubt, one group`

// The Risk rule in planPrompt + planReviewPrompt: KEEP IN SYNC with plan.md Plan Format + Plan Quality Gates.
function planPrompt(winnerArch, findings) {
  return `ultrathink

${HEAD}
${RULES}

MODE: plan (write the implementation plan)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
The judged winner is approach ${winnerArch.approach} (${winnerArch.name}). Write a detailed, bite-sized implementation plan in MARKDOWN for it, folding in the evaluation findings below. Each task 15-60 min, exact file paths, complete (no TODO placeholders), a verification step per task, and a commit point per logical unit. Every task that carries a commit point states **Risk:** high|low directly under its heading - high when it holds a gate, fail-closed logic, security logic or git-destructive logic, low otherwise; /lets:execute reads a missing Risk line as high. Plan template: the title block carries a \`**Goal:**\` line that restates GOAL above in 1-3 sentences (later reviews judge against it), the first Key Decisions bullet is \`Working mode: <the owner's words, or default>\`, the first Non-Goals bullet is \`Owner limits (hard): <the owner's words, or none stated>\`, and a task's Verify is one batched run of its tests (e.g. one \`go test -run 'A|B|C'\`, not one run per test). Gates (KEEP IN SYNC with commands/plan.md Plan Quality Gates): every file a step names is in that task's Files list; task order respects dependencies (no task uses what a later task creates); sample code agrees with its Verify (the command exercises the code shown and Expected matches it); a global config change names the tests it touches; Verify cost - planted red/green defects only on Risk: high tasks, as few as prove the point; Non-Goals fit in 8 bullets - they ride every agent prompt through the SCOPE block.

${PLAN_SHAPE}

If the evaluation findings (especially blockers) show the chosen architecture is wrong, you MAY revise or abandon it - but you MUST report it: set delivered_approach (the approach id you actually implement, or "revised" for a hybrid/inversion), diverged_from_winner (true if the plan departs from the judged winner ${winnerArch.approach}), and divergence_reason (one sentence, or null). A SCOPE PROPOSAL never justifies divergence; only a DEFECT does. Return the plan as plan_markdown.

CHOSEN ARCHITECTURE:
${JSON.stringify(winnerArch, null, 2)}

EVALUATION FINDINGS TO ADDRESS:
${JSON.stringify(findings, null, 2)}`
}

function planReviewPrompt(planMd) {
  return `ultrathink

${HEAD}
${RULES}

MODE: plan (review the written plan)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
Review this IMPLEMENTATION PLAN for quality, like /lets:review --plan. Check: every task is 15-60 min; code snippets are complete (no TODO/placeholder); file paths are exact and plausible; every task has a verification step; every logical unit has a commit point; every task with a commit point states **Risk:** high|low, and high covers every gate, fail-closed, security or git-destructive change (a missing Risk line is read as high); ordering is logical; edge cases covered; the plan honors the RUBRIC. Grep the codebase to verify claims about existing code. Return verdict (APPROVED | NEEDS REVISION) and concrete findings (issue + fix + severity).

${PLAN_SHAPE}

PLAN:
${planMd}`
}

function planCheckPrompt(planMd) {
  return `ultrathink

${HEAD}

MODE: plan (quick sanity check)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
Quick 5-lens sanity pass on this plan, like /lets:check --plan: [Feasibility] can it be built as described - is every file a step names in that task's Files list, does task order respect dependencies, does sample code agree with its Verify, does a global config change name the tests it touches? [Completeness] requirements/edge cases covered? [Risk] dependencies/breaking changes? [Scope] proportional, not over/under-specified? [Clarity] can a dev follow without guessing? Report ONLY BLOCKER/SUGGESTION findings (skip nits). Return verdict (GOOD | REVIEW | FIX) + findings (lens + tier + issue + fix).

PLAN:
${planMd}`
}

function revisePrompt(planMd, findings) {
  return `ultrathink

${HEAD}

MODE: plan (apply findings to the plan)

GOAL: ${goal}
${RUBRIC_BLOCK}
${scopeText}
Apply these findings to the plan. Preserve everything already correct - change ONLY what the findings require; do not drop tasks, code, or detail. Keep the bite-sized format (tasks 15-60 min, complete snippets, exact paths, per-task verify, commit points). Return the FULL revised plan as plan_markdown plus a one-line change_summary.

${PLAN_SHAPE}

CURRENT PLAN:
${planMd}

FINDINGS TO ADDRESS:
${JSON.stringify(findings, null, 2)}`
}

// ── ORCHESTRATION (autonomous multi-stage off-context chain, no user gate between stages) ──
phase('Explore')
const FOCUS_RUN = capStage('explorers', FOCUS, f => f.name)
const exploreRaw = await parallel(FOCUS_RUN.map(f => () =>
  agent(explorePrompt(f), agentOpts({ agentType: 'lets:explorer', label: `explore:${f.name}`, schema: EXPLORE_SCHEMA }))))
const map = exploreRaw.map((x, i) => takeProposals(x, 'explore', `explorer:${FOCUS_RUN[i].name}`)).filter(Boolean)
if (map.length === 0) {
  return { error: 'exploration_failed', plan_markdown: null, decision_log: null, winner: null, approaches: [], eval_findings: [], proposals: finalizeProposals(), counts: { mode: MODE, explorers: 0, budget: budgetOut() } }
}

phase('Approaches')
const approachesRes = takeProposals(await agent(approachesPrompt(map), agentOpts({ agentType: 'lets:architect', label: 'approaches', schema: APPROACHES_SCHEMA })), 'approaches', 'architect')
const approaches = (approachesRes && approachesRes.approaches) ? approachesRes.approaches : []
if (approaches.length === 0) {
  return { error: 'no_approaches', plan_markdown: null, decision_log: null, winner: null, approaches: [], eval_findings: [], proposals: finalizeProposals(), counts: { mode: MODE, explorers: map.length, approaches: 0, budget: budgetOut() } }
}

phase('Architect')
// Fast: architect only the top approach (best-first per the fast approachesPrompt ordering) -> 1 architect, not N.
// A budget cap on `approaches` keeps the first N the same way (approachesPrompt asks for best-first order then).
const archInput = capStage('approaches', FAST ? approaches.slice(0, 1) : approaches, a => a.id)
const archRaw = await parallel(archInput.map(a => () =>
  agent(archPrompt(a, map), agentOpts({ agentType: 'lets:architect', label: `arch:${a.id}`, schema: ARCH_SCHEMA }))
    .then(r => { const t = takeProposals(r, 'architect', `architect:${a.id}`); return t ? { ...t, approach: a.id, name: a.name } : null })))
const archs = archRaw.filter(Boolean)
if (archs.length === 0) {
  return { error: 'architecture_failed', plan_markdown: null, decision_log: null, winner: null, approaches, eval_findings: [], proposals: finalizeProposals(), counts: { mode: MODE, explorers: map.length, approaches: approaches.length, architected: 0, budget: budgetOut() } }
}
const archIds = archs.map(a => a.approach)

phase('Judge')
const JUDGE_SCHEMA = buildJudgeSchema(archIds)
const JUDGES_RUN = capStage('judges', JUDGES, j => j.name)
const judgeRaw = await parallel(JUDGES_RUN.map(j => () =>
  agent(judgePrompt(archs, archIds), agentOpts({ agentType: `lets:${j.name}`, label: `judge:${j.name}`, schema: JUDGE_SCHEMA }))))
const judgeResults = judgeRaw.map((x, i) => takeProposals(x, 'judge', `judge:${JUDGES_RUN[i].name}`)).filter(Boolean)
let { winner, decision_log } = aggregateJudges(judgeResults, archIds)
if (winner == null && archIds.length === 1) {
  // Single candidate (either mode): every judge errored but there's only ONE architected approach,
  // so there is no choice to fabricate. Proceed with it and mark the fallback observably.
  winner = archIds[0]
  decision_log = { votes: { [winner]: 0 }, totals: { [winner]: 0 }, rationales: [], judges: 0, forced: 'single-candidate' }
}
if (winner == null) {
  // judges all errored AND >1 candidate -> do NOT silently pick; surface it (anti-silent-fail).
  return { error: 'judge_failed', plan_markdown: null, decision_log, winner: null, approaches, eval_findings: [], proposals: finalizeProposals(), counts: { mode: MODE, explorers: map.length, approaches: approaches.length, architected: archs.length, judges: 0, budget: budgetOut() } }
}
const winnerArch = archs.find(a => a.approach === winner)

phase('Evaluate')
const EXPERTS_RUN = capStage('evaluators', EXPERTS, e => e.name)
const evalRaw = await parallel(EXPERTS_RUN.map(e => () =>
  agent(evalPrompt(winnerArch), agentOpts({ agentType: `lets:${e.name}`, label: `eval:${e.name}`, schema: EVAL_SCHEMA }))))
const evalResults = evalRaw.map((x, i) => takeProposals(x, 'evaluate', `eval:${EXPERTS_RUN[i].name}`)).filter(Boolean)
const evalFindings = evalResults.flatMap(r => r.findings || [])

phase('Plan')
const planRes = takeProposals(await agent(planPrompt(winnerArch, evalFindings), agentOpts({ agentType: 'lets:architect', label: 'plan', schema: PLAN_SCHEMA })), 'plan', 'architect')
let planMd = planRes ? planRes.plan_markdown : null
if (planMd == null) {
  // Plan synthesis itself wiped out (agent error / null plan_markdown). Surface a typed error like the
  // four upstream stages instead of falling through to the success return with a null plan (anti-silent-fail).
  return { error: 'plan_synthesis_failed', plan_markdown: null, decision_log, winner, approaches, eval_findings: evalFindings, proposals: finalizeProposals(), counts: { mode: MODE, explorers: map.length, approaches: approaches.length, architected: archs.length, judges: judgeResults.length, budget: budgetOut() } }
}

// Stage 7-8: review the WRITTEN plan (mirror /lets:review --plan) + revise. Never lose planMd on agent error.
// Fast mode SKIPS this heavy pass only; the quick Plan Check/Refine below runs in BOTH modes.
// A budget of plan_reviewers=0 skips it too - as a named skip, never as review_failed (an empty panel is not an error).
phase('Plan Review')
let reviewFindings = [], reviewVerdict = null, reviewFailed = false, reviewFixed = false, reviewSkipped = false, reviewSkipReason = null
const REVIEWERS_RUN = capStage('plan_reviewers', PLAN_REVIEWERS, r => r.name)
if (!FAST && planMd && REVIEWERS_RUN.length > 0) {
  const prRaw = await parallel(REVIEWERS_RUN.map(r => () =>
    agent(planReviewPrompt(planMd), agentOpts({ agentType: `lets:${r.name}`, label: `planreview:${r.name}`, schema: PLAN_REVIEW_SCHEMA }))
      .then(x => { const t = takeProposals(x, 'plan-review', `planreview:${r.name}`); return t ? { ...t, agent: r.name } : null })))
  const prRes = prRaw.filter(Boolean)
  reviewFailed = prRes.length === 0
  reviewFindings = prRes.flatMap(r => (r.findings || []).map(f => ({ ...f, agent: r.agent })))
  reviewVerdict = prRes.length === 0 ? null : (prRes.some(r => r.verdict === 'NEEDS REVISION') ? 'NEEDS REVISION' : 'APPROVED')
  if (reviewFindings.length > 0) {
    phase('Revise')
    const rev = takeProposals(await agent(revisePrompt(planMd, reviewFindings), agentOpts({ agentType: 'lets:architect', label: 'revise:review', schema: REVISE_SCHEMA })), 'revise', 'architect')
    if (rev && rev.plan_markdown) { planMd = rev.plan_markdown; reviewFixed = true }
  }
} else if (FAST && planMd) {
  reviewSkipped = true  // deliberate fast-mode skip (NOT a silent skip / agent error)
} else if (planMd) {
  reviewSkipped = true; reviewSkipReason = 'budget'  // plan_reviewers capped to 0
}

// Stage 9-10: quick 5-lens check (mirror /lets:check --plan) + refine. Catches regressions the revise introduced.
// A budget of plan_checker=0 skips it as a named skip (check_skipped + check_skip_reason), never as check_failed.
phase('Plan Check')
let checkFindings = [], checkVerdict = null, checkFailed = false, checkFixed = false, checkSkipped = false
if (planMd && CAPS.plan_checker === 0) {
  checkSkipped = true
} else if (planMd) {
  const chk = takeProposals(await agent(planCheckPrompt(planMd), agentOpts({ agentType: `lets:${PLAN_CHECKER.name}`, label: 'plancheck', schema: PLAN_CHECK_SCHEMA })), 'plan-check', `plancheck:${PLAN_CHECKER.name}`)
  checkFailed = !chk
  if (chk) { checkFindings = chk.findings || []; checkVerdict = chk.verdict }
  if (checkFindings.length > 0) {
    phase('Refine')
    const ref = takeProposals(await agent(revisePrompt(planMd, checkFindings), agentOpts({ agentType: 'lets:architect', label: 'refine:check', schema: REVISE_SCHEMA })), 'refine', 'architect')
    if (ref && ref.plan_markdown) { planMd = ref.plan_markdown; checkFixed = true }
  }
}

return {
  plan_markdown: planMd,
  delivered_approach: planRes ? (planRes.delivered_approach || winner) : null,
  diverged_from_winner: planRes ? !!planRes.diverged_from_winner : null,
  divergence_reason: planRes ? (planRes.divergence_reason || null) : null,
  review_findings: reviewFindings,
  check_findings: checkFindings,
  // Self-repair audit: review pass skipped in fast (review_skipped says why); check pass runs in BOTH modes (real verdict).
  // Budget skip keys are added only when set, so a run without `budget` returns today's refinement_log shape.
  refinement_log: { review_verdict: reviewVerdict, review_findings: reviewFindings.length, review_fixed: reviewFixed, review_failed: reviewFailed, review_skipped: reviewSkipped, ...(reviewSkipReason ? { review_skip_reason: reviewSkipReason } : {}), check_verdict: checkVerdict, check_findings: checkFindings.length, check_fixed: checkFixed, check_failed: checkFailed, ...(checkSkipped ? { check_skipped: true, check_skip_reason: 'budget' } : {}) },
  decision_log,
  winner,
  winner_name: winnerArch ? winnerArch.name : null,
  approaches: approaches.map(a => ({ id: a.id, name: a.name, summary: a.summary })),
  eval_findings: evalFindings,
  proposals: finalizeProposals(),
  counts: { mode: MODE, explorers: map.length, approaches: approaches.length, architected: archs.length, judges: judgeResults.length, experts: evalResults.length, eval_findings: evalFindings.length, review_findings: reviewFindings.length, check_findings: checkFindings.length, budget: budgetOut() },
}
