---
description: Save a session snapshot before you type /compact - it does not compact (alias of /lets:note --pre-compact)
---

# Compact

Alias of `/lets:note --pre-compact`. It saves the session and does not compact: `/compact` is a built-in command only the user can type.

1. `Skill(skill: "lets:note", args: "--pre-compact")` - this command adds nothing after the delegated run, so `/lets:note` prints its Session Snapshot output here, its last `Recorded` line included, as this response's only footer, an exception to the core rule that a `/lets:*` called by another emits none; this file emits none.
