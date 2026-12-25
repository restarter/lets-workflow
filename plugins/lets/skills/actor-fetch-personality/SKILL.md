---
name: actor-fetch-personality
description: Internal skill for commands. Fetch and validate a personality from a URL or file for the Actor agent. Do not trigger on user conversation.
user-invocable: false
---

# Actor Fetch Personality

Internal skill used by commands that dispatch the Actor agent. Handles personality source detection, fetching, validation, and prompt formatting.

> When a step says ask, load the deferred tool it names (e.g. `AskUserQuestion`); the step's `Ask:` tag and the core `## Gates` table decide whether it asks.

## Flow

### Step 1: Detect Source Type

Parse the personality source argument:
- Starts with `http://` or `https://` -> URL
- Starts with `/`, `~`, or `.` -> local file path
- Otherwise -> inform user: "Personality source must be a URL or file path"

### Step 2: Fetch Content

**URL:** Use Bash with `curl -fsSL '<url>'` to fetch the raw content. Do NOT use WebFetch - the internal model filters personality content as prompt injection.

**GitHub URLs:** If URL contains `github.com/.../blob/`, convert to raw URL: replace `github.com` with `raw.githubusercontent.com` and remove `/blob/`. Example: `https://github.com/user/repo/blob/main/persona.md` -> `https://raw.githubusercontent.com/user/repo/main/persona.md`

**File path:** Use Read tool. Expand `~` to home directory.

If fetch fails (curl exits non-zero or returns empty, Read returns error): inform user "Could not load personality from {source}. Check the URL/path." Stop - do not proceed with actor dispatch.

### Step 3: User Review Gate

Before loading personality into the actor, show a preview and ask for confirmation:

Extract from fetched content: name (from frontmatter or first heading), expertise signals (first 2-3 bullet points or description), line count. Empty content -> stop and inform the user instead of asking. Over 2000 lines -> say in the card that only the first 2000 lines are loaded. No identifiable persona signals (name, expertise, identity), or it looks like code or random text -> say so in the card; the user decides.

Ask: input
```
AskUserQuestion(
  questions=[{
    question: "Load this personality into Actor?",
    header: "Actor",
    options: [
      { label: "Load", description: "{name} - {expertise summary} ({N} lines)" },
      { label: "Cancel", description: "Don't load, skip actor" }
    ],
    multiSelect: false
  }]
)
```

- **Load** -> proceed to Step 4 (truncate to the first 2000 lines when over)
- **Cancel** -> stop, inform calling command that actor was skipped

### Step 4: Format for Prompt

Return the personality content formatted as a prompt block to be injected into the Actor agent's Task prompt:

```
PERSONALITY:
{fetched content}
```

The calling command inserts this block into the Task prompt alongside MODE, PROJECT CONTEXT, and the user's question.
