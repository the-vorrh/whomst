package whomst

import (
	"context"
	"encoding/json"
	"io"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCP tool description and input schema, kept small for every session.
const (
	toolDescription = "Resolve a workload name to its current Karl " +
		"session ref and harness. Omit name to list bindings. A name " +
		"is only an alias, not identity or permission."
	toolSchema = `{"type":"object","additionalProperties":false,` +
		`"properties":{"name":{"type":"string",` +
		`"description":"workload name, or omit to list"}}}`
)

// openWriter lets MCP write to a writer without closing it.
type openWriter struct{ io.Writer }

// Close leaves the underlying writer open.
func (openWriter) Close() error { return nil }

// Opener gives a resolver for one MCP call and a close when it holds an
// index, or an error when configuration is missing.
type Opener func() (*Resolver, func(), error)

// newMCPServer declares the one read-only whomst tool.
func newMCPServer(version string, open Opener) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name: "whomst", Version: version}, nil)
	closed := false
	server.AddTool(&mcp.Tool{
		Name:        "whomst",
		Description: toolDescription,
		Annotations: &mcp.ToolAnnotations{
			Title:          "whomst",
			ReadOnlyHint:   true,
			IdempotentHint: true,
			OpenWorldHint:  &closed,
		},
		InputSchema: json.RawMessage(toolSchema),
	}, mcpHandler(open))
	return server
}

// RunMCP serves the whomst tool on in and out until in ends.
func RunMCP(
	ctx context.Context, in io.Reader, out io.Writer, version string,
	open Opener,
) error {
	server := newMCPServer(version, open)
	return server.Run(ctx, &mcp.IOTransport{
		Reader: io.NopCloser(in), Writer: openWriter{out}})
}

// mcpHandler turns one MCP call into resolve or list.
func mcpHandler(open Opener) mcp.ToolHandler {
	return func(
		ctx context.Context, asked *mcp.CallToolRequest,
	) (*mcp.CallToolResult, error) {
		var args struct {
			Name string `json:"name"`
		}
		raw := asked.Params.Arguments
		if len(raw) == 0 {
			raw = []byte("{}")
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return said(err.Error(), true), nil
		}
		resolver, closeIndex, err := open()
		if err != nil {
			return said(err.Error(), true), nil
		}
		if closeIndex != nil {
			defer closeIndex()
		}
		if args.Name == "" {
			list, err := resolver.List(ctx)
			if err != nil {
				return said(err.Error(), true), nil
			}
			return said(FormatList(list), false), nil
		}
		got, err := resolver.Resolve(ctx, args.Name)
		if err != nil {
			return said(err.Error(), true), nil
		}
		return said(FormatResolution(got), false), nil
	}
}

// said is a one-text MCP result, marked failed or not.
func said(text string, failed bool) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: failed,
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}
