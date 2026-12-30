// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/the-vorrh/puzzlemouth/pzm"
	"github.com/the-vorrh/whomst"
)

// fakeIndex is a scripted Karl session index.
type fakeIndex struct {
	answers map[string][]whomst.Session
	err     error
}

// Identify returns the scripted sessions or one error.
func (f *fakeIndex) Identify(
	_ context.Context, ref string,
) ([]whomst.Session, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.answers[ref], nil
}

// invoke runs the tool in-process with config and stdin.
func invoke(
	t *testing.T, w world, cfg fstest.MapFS, stdin string, args ...string,
) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	inv := pzm.NewInvocation(strings.NewReader(stdin), &out, &errs).
		WithConfig(cfg)
	code := buildTool(w).Invoke(args, inv)
	return code, out.String(), errs.String()
}

// configured writes a config naming a bindings file and Karl folder.
func configured(bindings string) fstest.MapFS {
	return fstest.MapFS{"whomst/config": {Data: []byte(
		"bindings " + bindings + "\ndir /unused\n")}}
}

// TestCommandResolvesAndLists prints text and JSON bindings.
//
//	tests: main, run, buildTool, defaults, realWorld, writeJSON
//	behaviour: resolve and list print bindings and close the index
//	added: 2026-12-29
func TestCommandResolvesAndLists(t *testing.T) {
	oldArgs, oldExit := os.Args, exit
	os.Args = []string{"whomst", "mcp", "--bindings", "/unused"}
	gotExit := -1
	exit = func(code int) { gotExit = code }
	main()
	os.Args, exit = oldArgs, oldExit
	if gotExit != 0 {
		t.Errorf("main exit %d", gotExit)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "bindings")
	if err := os.WriteFile(path, []byte("atlas codex:n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	idx := &fakeIndex{answers: map[string][]whomst.Session{
		"codex:n":   {{Key: "codex:key", Harness: "codex"}},
		"codex:key": {{Key: "codex:key", Harness: "codex"}},
	}}
	w := world{openIndex: func(context.Context, string) (index, error) {
		return idx, nil
	}}
	code, out, errs := invoke(t, w, configured(path), "", "resolve",
		"atlas")
	if code != 0 || out != "atlas -> codex:key (codex)\n" || errs != "" {
		t.Errorf("resolve %d %q %q", code, out, errs)
	}
	code, out, _ = invoke(t, w, configured(path), "", "resolve",
		"atlas", "--json")
	if code != 0 {
		t.Fatalf("json resolve %d %q", code, out)
	}
	var one whomst.Resolution
	if err := json.Unmarshal([]byte(out), &one); err != nil ||
		one.Name != "atlas" || one.Harness != "codex" {
		t.Errorf("json %q, %v", out, err)
	}
	code, out, _ = invoke(t, w, configured(path), "", "list")
	if code != 0 || out != "atlas -> codex:key (codex)\n" {
		t.Errorf("list %d %q", code, out)
	}
	code, out, _ = invoke(t, w, configured(path), "", "list", "--json")
	if code != 0 || !strings.Contains(out, `"ref": "codex:key"`) {
		t.Errorf("json list %d %q", code, out)
	}
	code, out, _ = invoke(t, w, fstest.MapFS{}, "", "list",
		"--bindings", path, "--dir", "/unused")
	if code != 0 || out != "atlas -> codex:key (codex)\n" {
		t.Errorf("flag overrides %d %q", code, out)
	}
	if got := version(); got != "dev" {
		t.Errorf("dev version %q", got)
	}
	old := build
	build = "abc123"
	if got := version(); got != "abc123" {
		t.Errorf("stamped version %q", got)
	}
	build = old
	_, err := realWorld().openIndex(context.Background(), "")
	if !errors.Is(err, whomst.ErrNoIndex) {
		t.Errorf("real opener empty url: %v", err)
	}
}

// TestCommandResolveAndListRefusals reports missing config and bad names.
//
//	tests: app.settings, app.reader, app.declare, app.resolve, app.list
//	behaviour: missing files and unknown names exit 1 with a reason
//	anti-test of: TestCommandResolvesAndLists
//	added: 2026-12-29
func TestCommandResolveAndListRefusals(t *testing.T) {
	code, _, errs := invoke(t, world{}, fstest.MapFS{}, "",
		"resolve", "atlas")
	if code != 1 || !strings.Contains(errs, "no bindings file") {
		t.Errorf("no config %d %q", code, errs)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "bindings")
	if err := os.WriteFile(path, []byte("beacon codex:q\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	only := fstest.MapFS{"whomst/config": {Data: []byte(
		"bindings " + path + "\n")}}
	code, _, errs = invoke(t, world{}, only, "",
		"resolve", "atlas")
	if code != 1 || !strings.Contains(errs, "unknown name") {
		t.Errorf("unknown %d %q", code, errs)
	}
	w := world{openIndex: func(context.Context, string) (index, error) {
		return nil, errors.New("karl down")
	}}
	code, out, errs := invoke(t, w, configured(path), "", "resolve",
		"beacon")
	if code != 0 || out != "beacon -> codex:q (unverified)\n" || errs != "" {
		t.Errorf("degraded resolve %d %q %q", code, out, errs)
	}
	code, out, _ = invoke(t, w, configured(path), "", "list")
	if code != 0 || out != "beacon -> codex:q (unverified)\n" {
		t.Errorf("degraded list %d %q", code, out)
	}
	empty := filepath.Join(dir, "empty")
	code, out, _ = invoke(t, w, configured(empty), "", "list")
	if code != 0 || out != "no bindings\n" {
		t.Errorf("empty list %d %q", code, out)
	}
	code, _, errs = invoke(t, w, configured(dir), "", "list")
	if code != 1 || errs == "" {
		t.Errorf("list dir %d %q", code, errs)
	}
}

// TestCommandBindAndUnbind changes and removes an alias.
//
//	tests: app.bind, app.unbind, app.writer, whomst.FormatResolution
//	behaviour: bind writes a canonical key and unbind removes the alias
//	added: 2026-12-29
func TestCommandBindAndUnbind(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bindings")
	idx := &fakeIndex{answers: map[string][]whomst.Session{
		"opencode:ses_1": {{Key: "opencode:key", Harness: "opencode"}},
	}}
	w := world{openIndex: func(context.Context, string) (index, error) {
		return idx, nil
	}}
	code, out, errs := invoke(t, w, configured(path), "", "bind",
		"atlas", "opencode:ses_1")
	if code != 0 || out != "atlas -> opencode:key (opencode)\n" ||
		errs != "" {
		t.Errorf("bind %d %q %q", code, out, errs)
	}
	code, out, _ = invoke(t, w, configured(path), "", "unbind", "atlas")
	if code != 0 || out != "unbound atlas\n" {
		t.Errorf("unbind %d %q", code, out)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	code, out, _ = invoke(t, w, configured(path), "", "bind",
		"atlas", "opencode:ses_1", "--dry-run")
	if code != 0 || !strings.Contains(out, "would bind atlas") {
		t.Errorf("dry bind %d %q", code, out)
	}
	code, out, _ = invoke(t, w, configured(path), "", "unbind",
		"atlas", "--dry-run")
	if code != 0 || !strings.Contains(out, "would unbind atlas") {
		t.Errorf("dry unbind %d %q", code, out)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Errorf("dry run changed bindings: %q, %v", after, err)
	}
}

// TestCommandBindAndUnbindRefusals leave the file alone on errors.
//
//	tests: app.bind, app.unbind, app.settings, app.writer
//	behaviour: missing folder, bad names and unknown aliases fail
//	anti-test of: TestCommandBindAndUnbind
//	added: 2026-12-29
func TestCommandBindAndUnbindRefusals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bindings")
	code, _, errs := invoke(t, world{}, fstest.MapFS{
		"whomst/config": {Data: []byte("bindings " + path + "\n")}},
		"", "bind", "atlas", "codex:x")
	if code != 1 || !strings.Contains(errs, "no karl folder") {
		t.Errorf("missing db %d %q", code, errs)
	}
	down := world{openIndex: func(context.Context, string) (index, error) {
		return nil, errors.New("karl down")
	}}
	code, _, errs = invoke(t, down, configured(path), "", "bind",
		"atlas", "codex:x")
	if code != 1 || !strings.Contains(errs, "karl down") {
		t.Errorf("open error %d %q", code, errs)
	}
	idx := &fakeIndex{err: errors.New("lookup failed")}
	w := world{openIndex: func(context.Context, string) (index, error) {
		return idx, nil
	}}
	code, _, errs = invoke(t, w, configured(path), "", "bind",
		"atlas", "codex:x")
	if code != 1 || !strings.Contains(errs, "lookup failed") {
		t.Errorf("identify error %d %q", code, errs)
	}
	good := &fakeIndex{answers: map[string][]whomst.Session{
		"codex:x": {{Key: "codex:k", Harness: "codex"}},
	}}
	ok := world{openIndex: func(context.Context, string) (index, error) {
		return good, nil
	}}
	code, _, errs = invoke(t, ok, configured(path), "", "unbind",
		"nobody")
	if code != 1 || !strings.Contains(errs, "unknown name") {
		t.Errorf("unbind unknown %d %q", code, errs)
	}
	code, _, errs = invoke(t, ok, fstest.MapFS{}, "", "bind",
		"atlas", "codex:x")
	if code != 1 || !strings.Contains(errs, "no bindings file") {
		t.Errorf("bind no config %d %q", code, errs)
	}
	code, _, errs = invoke(t, ok, fstest.MapFS{}, "", "unbind",
		"atlas", "--dry-run")
	if code != 1 || !strings.Contains(errs, "no bindings file") {
		t.Errorf("unbind no config %d %q", code, errs)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failed commands wrote bindings: %v", err)
	}
	badPath := filepath.Join(dir, "bad")
	if err := os.WriteFile(badPath, []byte("x codex:k\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errs = invoke(t, ok, configured(badPath), "", "unbind",
		"--", "-bad")
	if code != 1 || !strings.Contains(errs, "bad binding") {
		t.Errorf("unbind bad name %d %q", code, errs)
	}
}

// pipeTransport gives an MCP client the other end of the server pipes.
func pipeTransport(r io.ReadCloser, w io.WriteCloser) *mcp.IOTransport {
	return &mcp.IOTransport{Reader: r, Writer: w}
}

// TestCommandMCPServesTheOneTool asks resolve and list over MCP.
//
//	tests: app.mcp, version
//	behaviour: mcp resolves a bound name and lists bindings as tool text
//	added: 2026-12-29
func TestCommandMCPServesTheOneTool(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bindings")
	if err := os.WriteFile(path, []byte("atlas codex:n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	idx := &fakeIndex{answers: map[string][]whomst.Session{
		"codex:n": {{Key: "codex:k", Harness: "codex"}},
	}}
	w := world{openIndex: func(context.Context, string) (index, error) {
		return idx, nil
	}}
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	var errs bytes.Buffer
	codec := make(chan int, 1)
	go func() {
		inv := pzm.NewInvocation(serverIn, serverOut, &errs).
			WithConfig(configured(path))
		codec <- buildTool(w).Invoke([]string{"mcp"}, inv)
	}()
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{
		Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx,
		pipeTransport(clientIn, clientOut), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "whomst", Arguments: map[string]any{"name": "atlas"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.IsError || got.Content[0].(*mcp.TextContent).Text !=
		"atlas -> codex:k (codex)" {
		t.Errorf("mcp resolve %#v", got)
	}
	got, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "whomst"})
	if err != nil || got.IsError {
		t.Errorf("mcp list %#v, %v", got, err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if code := <-codec; code != 0 {
		t.Errorf("mcp code %d, %s", code, errs.String())
	}
}

// TestCommandMCPRefusesMissingConfig reports config errors as tool errors.
//
//	tests: app.mcp
//	behaviour: mcp stays up and reports a missing config on each call
//	anti-test of: TestCommandMCPServesTheOneTool
//	added: 2026-12-29
func TestCommandMCPRefusesMissingConfig(t *testing.T) {
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()
	var errs bytes.Buffer
	codec := make(chan int, 1)
	go func() {
		inv := pzm.NewInvocation(serverIn, serverOut, &errs).
			WithConfig(fstest.MapFS{})
		codec <- buildTool(world{}).Invoke([]string{"mcp"}, inv)
	}()
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{
		Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx,
		pipeTransport(clientIn, clientOut), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "whomst"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsError || !strings.Contains(
		got.Content[0].(*mcp.TextContent).Text, "no bindings file") {
		t.Errorf("missing config %#v", got)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if code := <-codec; code != 0 {
		t.Errorf("mcp code %d, %s", code, errs.String())
	}
}
