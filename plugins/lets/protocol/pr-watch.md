# Protocol: PR watch - a background poll that wakes this session on PR activity

Loaded by: `/lets:review-round --watch` and `/lets:done` (its **Stay + watch PR #N** pick) - Read right before arming, "unless its text is in your current context"; a session woken by a `LETS-WATCH` line reads it again from the path that line names. Core rules keep no part of it.

`/lets:review-round --watch` adds one thing to a round on a PR: a wait. It needs a PR on `github` (gh) or `bitbucket` (bbb); any other source -> one line `--watch needs a PR on github or bitbucket`, and the round runs without it. Only a main session arms it - a subagent is never woken by its own background task. `/lets:done` arms it too, on its **Stay + watch** pick only (its Step 9 **PR watch**): arm only, no round.

- **Arm** - the last action of a turn on this PR: after the round's replies or its stop without `--fix`, after a handled wake, on `/lets:done`'s watch pick, and right before a question goes out (**Questions while armed**). Read the PR's state first: `MERGED` / `CLOSED` -> one line, nothing armed. This session already runs a watch of this PR -> stop that background task, read the last `SNAPSHOT` in its output, and start the new one in its place, seeded from it. A running loop of another session - its command line carries `lets-watch <forge>:<owner>/<repo>#<n>` with another `s=<session6>` (`<session6>` = the first 6 characters of `$CLAUDE_CODE_SESSION_ID`; read with `ps -axww -o pid=,command=`, the grep itself ignored) -> arm nothing, one line `PR #<n> is already watched (session <s>)`; `ps` missing or unclear -> arm, and say a second watch may be running. Start the loop with the Bash tool's `run_in_background: true`, seeded with a baseline and never a fresh read: ids - after a wake or a replaced loop, every id that loop's last `SNAPSHOT` listed (handled or dropped alike), the handling round's `indexed:` set (its re-reads included) and this session's posted reply ids; on a first arm, the round's `indexed:` set and its posted reply ids, or the ids `/lets:done`'s **Comments first** read - so a comment that landed in between fires on the first poll and a handled one never fires twice; states (review decision or approvals, checks) - after a wake the woken loop's `SNAPSHOT`, after replacing a running loop that loop's last `SNAPSHOT`, on a first arm the loop's own first read, which compares nothing. Then one line: `Watching PR #<n> every 5 min - it ends with this session or when you say stop; after /clear or in a new session: /lets:review-round <n> --watch`.
- **The loop** - ONE background Bash command and no file: the marker assignment first, the baseline held in its own shell, then every 5 min (the first read after the first sleep) it reads the PR and EXITS when its state is terminal or a change below happened; any other difference - a check going pending, a new head (our own pushes) - becomes its new snapshot, and it prints that `SNAPSHOT` block (the exit format below) once before its first sleep, holding its seeded baseline, and again after every successful poll, so a replacement always finds one to seed from. Never Monitor, never a foreground wait, never a poll by the session.
  - github: the ids of `issues/<n>/comments`, `pulls/<n>/comments` and `pulls/<n>/reviews`, every page, each with its author's type (skip a review with an empty body and state `COMMENTED` - it only wraps inline comments); `gh pr view <n> --json state,reviewDecision`; the required checks' `name,bucket` (`gh pr checks <n> --required`) - that read exits non-zero while a check pends or fails, which is not a failed read. Classify its result: check rows -> the checks; `no required checks reported` -> read every check instead, classified the same way (rows -> the checks; `no checks reported` -> no checks); anything else, from either read (an error, empty output) -> keep the previous checks and compare none this poll - never a failed read, never "no checks".
  - bitbucket: read-only `bbb raw` GETs (`bbb help raw`) on `pullrequests/<n>` (state - the read prints `DECLINED` and `SUPERSEDED` as `state CLOSED`; each participant's approval), its `comments` (every page) and its `statuses`.
  - Exits on state `MERGED` / `CLOSED` in any successful read, the first one included - checked before any comparison, whatever the baseline is. Otherwise on: a comment or review id not in the baseline; a review decision or approval change; a check that turns failed; every required check (bitbucket: every status) passing when the previous poll had one pending or failing; three failed reads of the PR in a row (`error`) - only a failed `gh api`, `gh pr view` or `bbb raw` counts.
  - Prints on exit: first line `LETS-WATCH PR #<n> <forge>:<owner>/<repo> - handle per <this file's absolute path>`, then `state MERGED|CLOSED` when the state ended the loop, then one line per change: `comment <kind> <id> <author> <bot|user>`, `review <id> <state> <author> <bot|user>`, `decision <old> -> <new>`, `check-failed <name>`, `checks-green`, `error <text>`; last, a line `SNAPSHOT` followed by every id it has seen and its current states - the next **Arm** seeds from it.
- **Wake** - the session is re-invoked when the loop exits. Read its output and handle every line in one pass; a `state MERGED` / `CLOSED` line comes first - then every other line of that wake gets one line and no round, and that state's line below ends the watch:
  - a comment or review id the resume note records as this session's posted reply, or a merge this session ran -> its own; dropped.
  - a bot's comment or review -> one line, no round (a bot answering our own push would otherwise loop rounds under the grant).
  - new comments, or a review with a body -> a `/lets:review-round` round on this PR from its Step 0: under a live review-loop grant it runs as with `--fix`, to its replies; otherwise it triages, records, and offers `/lets:review-round <n> --fix`.
  - a review with no body (approved, changes requested), or a decision change -> one line.
  - `check-failed` -> name the check and offer one command to read it (e.g. `gh run view <run-id> --log-failed`).
  - `checks-green` -> one line `PR #<n>: all required checks green - /lets:done asks the Merge question`.
  - `state MERGED` -> one line `PR #<n> merged - /lets:done closes <task> (shipped)`; `state CLOSED` -> one line `PR #<n> closed unmerged`; `error` -> one line naming it. Each of these ends the watch - nothing is armed again.
  - otherwise arm again (**Arm**).
- **Notify** - after handling a wake that was not all own, one `PushNotification` (load the deferred tool; absent -> skip): its first line says what changed and whether the owner is needed. Under a live review-loop grant it goes after the round.
- **Questions while armed** - while this session holds a watch, a question of `/lets:review-round` or `/lets:done` goes out as numbered plain text with its options, the watch is armed, and the turn ends; the owner's next message answers it. The row it asks for is unchanged - only the form: a modal card left open for hours holds back the wake. A wake while such a question is still open: handle the wake, arm again, and end the turn with ONE question - a question the handling raised (a resumed round's own gate) replaces the open one, which is repeated only when the handling neither superseded it nor changed what it asks about - so the owner's next message answers the question it sees last; a wake that ends the watch (`state MERGED` / `CLOSED`, `error`) arms nothing, and an open question that state made moot (a merge, a post or a reply it offered on that PR) is dropped with one line instead of repeated.
- **Never** - the watch merges, posts, resolves and closes nothing; a reply stays behind `own-pr-reply` or the grant, a merge behind `/lets:done`'s Merge question, a close behind `/lets:done`.

Light example (github; the state check keeps its place and its `exit 0`, and you fill its marked line with this read's new comment / review lines - left as it is, a comment that lands with the merge is lost; the comparison is yours):

```bash
W='lets-watch github:<owner>/<repo>#<n> s=<session6>'   # the marker, first - ps shows it
snap() {   # one line per item; fails only when the PR itself cannot be read
  a=$(gh api repos/<owner>/<repo>/issues/<n>/comments --paginate --jq '.[] | "comment issue \(.id) \(.user.login) \(.user.type)"') || return 1
  b=$(gh pr view <n> --json state,reviewDecision --jq '"state \(.state) \(.reviewDecision)"') || return 1
  out=$(gh pr checks <n> --required --json name,bucket --jq '.[] | "check \(.name) \(.bucket)"' 2>&1)   # non-zero while pending: not a failure
  case "$out" in *'no required checks'*) out=$(gh pr checks <n> --json name,bucket --jq '.[] | "check \(.name) \(.bucket)"' 2>&1) ;; esac
  case "$out" in
    check*) c=$out ;;                                       # rows
    *'no checks reported'*) c='' ;;                         # confirmed: no checks at all
    *) c=$(printf '%s\n' "$prev" | grep '^check ') ;;      # unavailable: keep the previous checks
  esac
  printf '%s\n' "$a" "$b" "$c"   # + inline comments and reviews, the same way
}
base='<baseline ids from Arm, one per line>'; prev='<baseline states from Arm, or empty on a first arm>'; bad=0; printf 'SNAPSHOT\n%s\n%s\n' "$base" "$prev"
while sleep 300; do
  new=$(snap) || { bad=$((bad+1)); [ "$bad" -ge 3 ] && { echo "LETS-WATCH PR #<n> ... error: 3 reads failed"; exit 1; }; continue; }
  bad=0
  st=$(printf '%s\n' "$new" | sed -n 's/^state \([A-Z]*\).*/\1/p')
  case "$st" in MERGED|CLOSED)   # terminal, not a change: ends the loop on any read, before the comparison
    printf '%s\n' "LETS-WATCH PR #<n> github:<owner>/<repo> - handle per <this file's absolute path>" "state $st"
    # the new comment / review lines of this read go here
    printf 'SNAPSHOT\n%s\n%s\n' "$base" "$new"; exit 0 ;;
  esac
  # compare new against base (ids) and prev (states, checks; nothing when prev is empty) by the rules above;
  # a change -> print the lines, then SNAPSHOT with base + the new ids and the new states, exit 0
  prev=$new; printf 'SNAPSHOT\n%s\n%s\n' "$base" "$new"   # every poll: a replacement seeds from the last one
done
```
