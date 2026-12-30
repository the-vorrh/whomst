package main

import "github.com/the-vorrh/puzzlemouth/verb"

// resolvePage is the help page for resolve.
const resolvePage verb.Page = `# resolve

Print the current Karl session reference and harness for NAME. A name is
an alias; it is not an identity or a permission. Unknown and ambiguous
names are refused explicitly, never guessed. A verified binding shows its
harness; unverified and stale bindings are marked separately.`

// listPage is the help page for list.
const listPage verb.Page = `# list

Print every bound name with its current Karl session reference and
harness. Duplicate names remain visible so ambiguity can be repaired.`

// bindPage is the help page for bind.
const bindPage verb.Page = `# bind

Bind NAME to the Karl session that REF identifies. REF is anything Karl's
Identify accepts: a session key, platform:id, or a harness session id.
whomst asks Karl's read-only service, stores Karl's canonical opaque
session key, and replaces any older binding for NAME, so the human-facing
name survives a harness move.`

// unbindPage is the help page for unbind.
const unbindPage verb.Page = `# unbind

Remove every binding for NAME. It does not touch Karl or any session.`

// mcpPage is the help page for mcp.
const mcpPage verb.Page = `# mcp

An MCP server on standard input and output with one read-only tool,
whomst. Pass name to resolve a binding, or omit it to list. This verb
never writes bindings.`
