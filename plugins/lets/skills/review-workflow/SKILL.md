---
name: review-workflow
description: Internal Dynamic Workflow asset for /lets:review --workflow. Not auto-triggered - it is a workflow script invoked via scriptPath, not a conversational skill. Holds the fan-out -> dedupe -> adversarial-verify -> aggregate chain that runs off-context.
user-invocable: false
disable-model-invocation: true
---

# review-workflow (Dynamic Workflow asset)

This folder is the **reference example** of the Dynamic Workflow asset standard (authoring standard: `CONTRIBUTING.md` "### Add a Dynamic Workflow asset" in the LETS source repository, github.com/restarter/lets-workflow). It is NOT a conversational skill: `review.workflow.js` is executed by the `Workflow` tool, invoked from `/lets:review`'s Workflow Mode via:

```
Workflow({ scriptPath: "${CLAUDE_PLUGIN_ROOT}/skills/review-workflow/review.workflow.js", args })
```

`${CLAUDE_PLUGIN_ROOT}` is substituted at command-load time, so `review.md` carries the literal absolute path. Treat `review.workflow.js` as a **template** the command points at, not a script to reproduce inline.

## What it does (off-context)

A multi-stage chain so per-agent reports never enter the conversation - only the final aggregate returns:

1. **Review** - fan out the selected `lets:<name>` review agents in parallel (structured `FINDING_SCHEMA` output).
2. **Reduce** - split systemic (any tier) into its own section, NIT-filter the rest (unless small diff or marked `recurring cause`), dedupe (keep highest tier, any `recurring cause` mark and the first marked copy's structural fix), sort a `recurring cause` first, then by tier (`skills/scope-block/SKILL.md` `## Finding classes and READY`).
3. **Verify** - for each BLOCKER/SUGGESTION, fan out `lets:skeptic` agents (2, or 3 for BLOCKER) to refute it. Apply the **asymmetric drop rule**: SUGGESTION drops on a simple majority `real=false`; BLOCKER drops only on near-unanimous high-confidence refute, otherwise downgrades. Count `refuted`.
4. **Aggregate** - verdict over the verified set, per-agent summary, counts.

## `args` contract (built by the command, passed as a JSON value)

| key | type | meaning |
|---|---|---|
| `agents` | `[{name}]` | selected review agents (short names, no `lets:` prefix; exclude `actor`) |
| `mode` | string | `PR-{n}` \| `local-review` \| `branch-review` \| `file` |
| `projectRoot` | string | absolute project root (agents must not read outside it) |
| `rulesRef` | string | PR mode: the rules ref (`RULES_REF`) Step 3 resolved, named in the reviewer and skeptic prompts; empty when none resolved (the prompts then say no rules could be read from any ref) or outside PR mode |
| `claudeMd` | string | PR mode: the rules read from the merge-branch ref; local modes: a Read line pointing at `CLAUDE.md` and `.claude/rules/*.md` |
| `changedFiles` | string | changed-file list with stats (or single path for `--file`) |
| `code` | string | the diff (or full file content for `--file`) |
| `smallDiff` | bool | `true` keeps NIT findings (diff < 50 lines) |
| `systemicCheck` | bool | `false` for `--file` (no diff baseline) |
| `scopeBlock` | string | the rendered judge block from the command's Step 3 (the scope-block DATA block plus its judge line); **empty when unavailable** - never a sentinel. Interpolated as `scopeText` in the review prompt. Normalized in the script by `scrubScope` (non-string -> empty; keeps our first BEGIN line and last END line, neutralizes every other `BEGIN/END SCOPE` / `SPEC` / `PR CONTEXT` delimiter inside, across every Unicode dash and with format characters stripped first) |
| `scopeBlockSkeptic` | string | the rendered verify block (narrow: no CORE, no cap); **empty in PR mode**. Interpolated as `scopeSkeptic` in the verify prompt - and dropped again in the script when `mode` is a PR, since a PR-mode scope is the PR author's own task or plan file and a skeptic's `real=false` is a deterministic drop. No flag: PR mode is derived from `mode`, so it cannot be forgotten |
| `prBody` | string | the PR's own description, **empty outside PR mode**. Sanitized by `fenced()`, 150 lines / 8000 chars |
| `prDiscussion` | string | the PR's gathered discussion - issue comments + non-empty review bodies + inline threads - **empty outside PR mode**. Same `fenced()`, 400 lines / 20000 chars: a discussion is legitimately longer than a spec. Kept SEPARATE from `prBody` so the script can label each half; merging them would make "what the author says" unattributable |
| | | Both drive `prContextBlock` in the review prompt and **nothing else**. There is no skeptic counterpart by design: every word is written by the author of the code under judgement or by people commenting on it, and a skeptic's `real=false` is a deterministic drop. Like the spec in PR mode, there is no trusted case to carve out and therefore no flag to forget |
| `prTree` | bool | does the working tree hold the reviewed code? `true` for all non-PR modes and for PR mode after a checkout; `false` adds a REVIEW TREE warning to both prompts. **Omitted on a `PR-*` mode is treated as `false`** - failing toward "the tree may be wrong" rather than silently trusting it |

## Returns

`{ verdict, verdict_note, findings[], proposals[], systemic[], summary{}, counts{blockers,suggestions,total,required_proposals,recommended_proposals,refuted,verify_failed}, refuted_findings[] }`; each `systemic[]` entry is lowered one tier by the script and keeps its `original_tier` - the same shape `review.md` Step 8/8.5 persists. `verify_failed` > 0 means that many findings could not be verified (skeptics errored) and were kept unverified - surface it, never treat as "verified clean". `findings` + `verdict` are the `/lets:github-pr --json` contract; do not rename them. Each verified finding carries `verification: {action: 'keep'|'downgrade', real, votes}` (a `[NIT]` passthrough carries none - it is never verified), and `refuted_findings[]` lists the dropped ones as `{title, file, line, tier}` - both additive (as is `recurring` - the earlier round and shared cause of a marked finding, empty when unmarked; scope-block `## Finding classes and READY`), read by `/lets:review --fix` (Step 10.5).

## Constraints (Dynamic Workflow runtime)

- No filesystem - the script returns data; `/lets:review` persists files.
- No sibling `import` - all logic stays inline in `review.workflow.js`.
- No `Date.now()` / `Math.random()` / `new Date()`.
- Top-level `await`/`return` are used (the runtime wraps the body), so the file is NOT Node-importable - it has no clean unit test; the verdict/dedupe/verify logic is kept in sync with `review.md` prose by discipline and validated by the live smoke test.
- **Syntax IS checkable** - but NOT with bare `node --check`: because line 2 is `export const meta`, it exits 0 on syntactically broken input (verified on node v22), including an unterminated template literal - the exact failure mode of the long backticked prompt strings. Copying to `.mjs` fails the other way (`Illegal return statement`). Wrap the body instead, mirroring the runtime:

  ```bash
  { echo 'async function __w(){'; sed 's/^export //' review.workflow.js; echo '}'; } | node --check /dev/stdin
  ```

  Verified to exit 0 on the real file and 1 on a copy with a broken template literal.
