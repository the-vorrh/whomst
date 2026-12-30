// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package main

import (
	"fmt"
	"io"
	"testing/fstest"

	"github.com/the-vorrh/puzzlemouth/pzm"
)

// asked runs a command with no config and returns its exit code.
func asked(args ...string) int {
	in := pzm.NewInvocation(nil, io.Discard, io.Discard).
		WithConfig(fstest.MapFS{})
	return buildTool(realWorld()).Invoke(args, in)
}

// Example_resolve fails when no bindings file is configured.
//
//	tests: app.resolve
//	behaviour: exits 1 when no bindings file is set
//	ft:no-antitest=already-negative-case
//	added: 2026-12-29
func Example_resolve() {
	fmt.Println(asked("resolve", "atlas"))
	// Output: 1
}

// Example_list fails when no bindings file is configured.
//
//	tests: app.list
//	behaviour: exits 1 when no bindings file is set
//	ft:no-antitest=already-negative-case
//	added: 2026-12-29
func Example_list() {
	fmt.Println(asked("list"))
	// Output: 1
}

// Example_bind says what it would bind without writing.
//
//	tests: app.bind
//	behaviour: a dry run prints its plan and exits 0
//	ft:no-antitest=already-negative-case
//	added: 2026-12-29
func Example_bind() {
	fmt.Println(asked("bind", "atlas", "codex:n", "--bindings",
		"/unused", "--dry-run"))
	// Output: 0
}

// Example_unbind says what it would unbind without writing.
//
//	tests: app.unbind
//	behaviour: a dry run prints its plan and exits 0
//	ft:no-antitest=already-negative-case
//	added: 2026-12-29
func Example_unbind() {
	fmt.Println(asked("unbind", "atlas", "--bindings", "/unused",
		"--dry-run"))
	// Output: 0
}

// Example_mcp ends well when standard input is already over.
//
//	tests: app.mcp
//	behaviour: mcp exits 0 on end of input
//	ft:no-antitest=covered-by=TestCommandMCPServesTheOneTool
//	added: 2026-12-29
func Example_mcp() {
	fmt.Println(asked("mcp", "--bindings", "/unused"))
	// Output: 0
}
