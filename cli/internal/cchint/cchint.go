// Package cchint holds the one wording LETS uses to tell the user to reload or
// restart Claude Code. Every Go message and every markdown relay uses these, so a
// change (naming /restart once Claude Code ships it - lets-l90eh) is one edit.
package cchint

// Restart: a new Claude Code process is needed (rules, the statusLine command).
const Restart = "Restart Claude Code - /exit, then reopen it in this directory"

// ReloadPlugins: a newer plugin is on disk; the running session needs to load it.
const ReloadPlugins = "Run /reload-plugins (or start a new session)"
