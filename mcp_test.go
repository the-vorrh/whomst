// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package whomst

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// opener adapts a test resolver maker to the MCP opener.
func opener(open func() (*Resolver, error)) Opener {
	return func() (*Resolver, func(), error) {
		resolver, err := open()
		return resolver, nil, err
	}
}

// mcpText asks the in-memory server one call and returns its text.
func mcpText(
	t *testing.T, open Opener, args map[string]any,
) (string, bool) {
	t.Helper()
	ctx := context.Background()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server := newMCPServer("test", open)
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{
		Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "whomst", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	<-done
	text := got.Content[0].(*mcp.TextContent).Text
	return text, got.IsError
}

// TestMCPResolvesAndLists uses the one tool for both operations.
//
//	tests: newMCPServer, RunMCP, mcpHandler, said, FormatList
//	behaviour: the MCP tool resolves a name and lists every binding
//	added: 2026-12-29
func TestMCPResolvesAndLists(t *testing.T) {
	path := writeTestBindings(t, "atlas codex:c\n")
	index := fakeIndex{answers: map[string][]Session{
		"codex:c": {{Key: "codex:ck", Harness: "codex"}},
		"codex:r": {{Key: "codex:rk", Harness: ""}},
	}}
	open := opener(func() (*Resolver, error) {
		return New(path, index), nil
	})
	text, failed := mcpText(t, open, map[string]any{"name": "atlas"})
	if failed || text != "atlas -> codex:ck (codex)" {
		t.Errorf("resolve %q, failed %v", text, failed)
	}
	text, failed = mcpText(t, open, map[string]any{})
	if failed || text != "atlas -> codex:ck (codex)" {
		t.Errorf("list %q, failed %v", text, failed)
	}
	empty := filepath.Join(t.TempDir(), "none")
	text, failed = mcpText(t, opener(func() (*Resolver, error) {
		return New(empty, index), nil
	}), map[string]any{})
	if failed || text != "no bindings" {
		t.Errorf("empty list %q, failed %v", text, failed)
	}
	if got := FormatResolution(Resolution{Name: "x", Ref: "r"}); got != "x -> r" {
		t.Errorf("no harness %q", got)
	}
	if got := FormatList(nil); got != "no bindings" {
		t.Errorf("empty list %q", got)
	}
	if err := RunMCP(context.Background(), strings.NewReader(""),
		&strings.Builder{}, "test", open); err != nil {
		t.Errorf("RunMCP on end of input: %v", err)
	}
	closed := false
	withClose := func() (*Resolver, func(), error) {
		resolver, _, err := open()
		return resolver, func() { closed = true }, err
	}
	handler := mcpHandler(withClose)
	res, err := handler(context.Background(), &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{Name: "whomst"}})
	if err != nil || res.IsError ||
		res.Content[0].(*mcp.TextContent).Text !=
			"atlas -> codex:ck (codex)" || !closed {
		t.Errorf("nil arguments: %#v, %v, closed %v", res, err, closed)
	}
}

// TestMCPRefusesBadCalls reports every failure as a tool error.
//
//	tests: mcpHandler, newMCPServer, openWriter.Close
//	behaviour: bad arguments, missing config and unknown names fail cleanly
//	anti-test of: TestMCPResolvesAndLists
//	added: 2026-12-29
func TestMCPRefusesBadCalls(t *testing.T) {
	boom := errors.New("no config")
	open := opener(func() (*Resolver, error) { return nil, boom })
	text, failed := mcpText(t, open, map[string]any{})
	if !failed || text != "no config" {
		t.Errorf("open failure %q, failed %v", text, failed)
	}
	path := writeTestBindings(t, "atlas codex:c\n")
	good := opener(func() (*Resolver, error) {
		return New(path, fakeIndex{}), nil
	})
	text, failed = mcpText(t, good, map[string]any{"name": "nobody"})
	if !failed || !strings.Contains(text, "unknown name") {
		t.Errorf("unknown %q, failed %v", text, failed)
	}
	text, failed = mcpText(t, good, map[string]any{"name": 3})
	if !failed || !strings.Contains(text, "cannot unmarshal") {
		t.Errorf("bad json %q, failed %v", text, failed)
	}
	dir := t.TempDir()
	bad := opener(func() (*Resolver, error) {
		return New(dir, nil), nil
	})
	text, failed = mcpText(t, bad, map[string]any{})
	if !failed {
		t.Errorf("list error %q, failed %v", text, failed)
	}
	text, failed = mcpText(t, bad, map[string]any{"name": "x"})
	if !failed {
		t.Errorf("resolve error %q, failed %v", text, failed)
	}
	var out strings.Builder
	if err := (openWriter{&out}).Close(); err != nil {
		t.Errorf("close writer: %v", err)
	}
}
