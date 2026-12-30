// Command whomst resolves workload names to Karl session references.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/the-vorrh/puzzlemouth/pzm"
	"github.com/the-vorrh/puzzlemouth/verb"
	"github.com/the-vorrh/whomst"
)

// build, built, who and sids are stamped by game as it builds.
var build, built, who, sids string

// exit lets a test run main without leaving the test process.
var exit = os.Exit

// version is the build stamp or a plain development label.
func version() string {
	if build == "" {
		return "dev"
	}
	return build
}

// run carries out one command line against stdio.
func run(args []string) int {
	return buildTool(realWorld()).Run(args, os.Stdout, os.Stderr)
}

// main runs the command line and leaves with how it went.
func main() { exit(run(os.Args[1:])) }

// index is the read-only Karl service index.
type index interface {
	whomst.Index
}

// world holds the outside dependencies a command needs.
type world struct {
	openIndex func(context.Context, string) (index, error)
}

// realWorld opens Karl's read-only service client.
func realWorld() world {
	return world{openIndex: func(
		ctx context.Context, url string,
	) (index, error) {
		return whomst.OpenKarl(ctx, url)
	}}
}

// settings are whomst's, from ~/.config/whomst/config.
type settings struct {
	// Bindings is the operator-owned bindings file path.
	Bindings string `config:"bindings,1" help:"path of the bindings file"`
	// Dir is Karl's folder, where its read-only socket lives.
	Dir string `config:"dir,1" help:"karl's folder, for its socket"`
}

// defaults make fresh empty settings.
func defaults() settings { return settings{} }

// app is the command handlers over one world and config accessor.
type app struct {
	world
	get func(pzm.Call) settings
}

// Messages that say which config setting is missing.
const (
	missingBindings = "no bindings file: give --bindings or " +
		"set bindings in ~/.config/whomst/config"
	missingDir = "no karl folder: give --dir or " +
		"set dir in ~/.config/whomst/config"
)

// buildTool declares whomst's command line.
func buildTool(w world) *pzm.Tool {
	t := pzm.New("whomst", "resolves workload names to karl sessions",
		pzm.Build(build), pzm.Built(built), pzm.Who(who),
		pzm.Sessions(sids))
	get := pzm.Configure(t, defaults)
	a := &app{world: w, get: get}
	a.declare(t)
	return t
}

// declare adds every verb and flag to the tool.
func (a *app) declare(t *pzm.Tool) {
	bindings := pzm.Value("bindings", verb.NoShort,
		"bindings file, when not the config's")
	dir := pzm.Value("dir", verb.NoShort,
		"karl's folder, when not the config's")
	asJSON := pzm.Switch("json", verb.NoShort, "print output as JSON")
	quiet := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
		verb.ThisMachine, verb.NoOne, verb.Light)
	writes := verb.NewFacts(verb.WritesTo("the bindings file"),
		verb.Changes, verb.ThisMachine, verb.NoOne, verb.Light)
	waits := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
		verb.ThisMachine, verb.Prompt, verb.Light)
	t.Declare(pzm.NewCommand("resolve",
		"resolves a name to its karl session", resolvePage,
		"Example_resolve", quiet, a.resolve).
		WithArguments(pzm.Word("NAME")).
		WithFlags(bindings, dir, asJSON))
	t.Declare(pzm.NewCommand("list", "lists names and their bindings",
		listPage, "Example_list", quiet, a.list).
		WithArguments().
		WithFlags(bindings, dir, asJSON))
	t.Declare(pzm.NewCommand("bind", "binds a name to a karl session",
		bindPage, "Example_bind", writes, a.bind).
		WithArguments(pzm.Word("NAME"), pzm.Word("REF")).
		WithFlags(bindings, dir))
	t.Declare(pzm.NewCommand("unbind", "removes a name binding",
		unbindPage, "Example_unbind", writes, a.unbind).
		WithArguments(pzm.Word("NAME")).
		WithFlags(bindings, dir))
	t.Declare(pzm.NewCommand("mcp", "serves the whomst MCP tool",
		mcpPage, "Example_mcp", waits, a.mcp).
		WithArguments().
		WithFlags(bindings, dir))
}

// settings reads config and applies per-call path flags.
func (a *app) settings(call pzm.Call) (settings, error) {
	s := a.get(call)
	if v := call.Value("bindings"); v != "" {
		s.Bindings = v
	}
	if v := call.Value("dir"); v != "" {
		s.Dir = v
	}
	if s.Bindings == "" {
		return settings{}, errors.New(missingBindings)
	}
	return s, nil
}

// reader makes a resolver that degrades to no harness when Karl is absent.
func (a *app) reader(
	ctx context.Context, s settings,
) (*whomst.Resolver, func()) {
	if s.Dir == "" {
		return whomst.New(s.Bindings, nil), func() {}
	}
	idx, err := a.openIndex(ctx, s.Dir)
	if err != nil {
		return whomst.New(s.Bindings, nil), func() {}
	}
	return whomst.New(s.Bindings, idx), func() {}
}

// writer makes a resolver that needs Karl to validate a binding change.
func (a *app) writer(
	ctx context.Context, s settings,
) (*whomst.Resolver, func(), error) {
	if s.Dir == "" {
		return nil, nil, errors.New(missingDir)
	}
	idx, err := a.openIndex(ctx, s.Dir)
	if err != nil {
		return nil, nil, err
	}
	return whomst.New(s.Bindings, idx), func() {}, nil
}

// writeJSON writes one value as indented JSON.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// resolve prints one name's current binding.
func (a *app) resolve(call pzm.Call) error {
	s, err := a.settings(call)
	if err != nil {
		return err
	}
	ctx := context.Background()
	r, closeIndex := a.reader(ctx, s)
	defer closeIndex()
	got, err := r.Resolve(ctx, call.Words("NAME")[0])
	if err != nil {
		return err
	}
	if call.On("json") {
		return writeJSON(call.Out(), got)
	}
	_, err = fmt.Fprintln(call.Out(), whomst.FormatResolution(got))
	return err
}

// list prints every binding.
func (a *app) list(call pzm.Call) error {
	s, err := a.settings(call)
	if err != nil {
		return err
	}
	ctx := context.Background()
	r, closeIndex := a.reader(ctx, s)
	defer closeIndex()
	all, err := r.List(ctx)
	if err != nil {
		return err
	}
	if call.On("json") {
		return writeJSON(call.Out(), all)
	}
	_, err = fmt.Fprintln(call.Out(), whomst.FormatList(all))
	return err
}

// bind writes one operator-controlled name binding.
func (a *app) bind(call pzm.Call) error {
	name, ref := call.Words("NAME")[0], call.Words("REF")[0]
	s, err := a.settings(call)
	if err != nil {
		return err
	}
	if call.DryRun() {
		_, err := fmt.Fprintf(call.Out(), "would bind %s to %s in %s\n",
			name, ref, s.Bindings)
		return err
	}
	ctx := context.Background()
	r, closeIndex, err := a.writer(ctx, s)
	if err != nil {
		return err
	}
	defer closeIndex()
	got, err := r.Bind(ctx, name, ref)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(call.Out(), whomst.FormatResolution(got))
	return err
}

// unbind removes one name's bindings.
func (a *app) unbind(call pzm.Call) error {
	name := call.Words("NAME")[0]
	s, err := a.settings(call)
	if err != nil {
		return err
	}
	if call.DryRun() {
		_, err := fmt.Fprintf(call.Out(), "would unbind %s from %s\n",
			name, s.Bindings)
		return err
	}
	ctx := context.Background()
	r, closeIndex := a.reader(ctx, s)
	defer closeIndex()
	if err := r.Unbind(name); err != nil {
		return err
	}
	_, err = fmt.Fprintf(call.Out(), "unbound %s\n", name)
	return err
}

// mcp serves the one read-only MCP tool until input ends.
func (a *app) mcp(call pzm.Call) error {
	s, setErr := a.settings(call)
	open := func() (*whomst.Resolver, func(), error) {
		if setErr != nil {
			return nil, nil, setErr
		}
		r, closeIndex := a.reader(context.Background(), s)
		return r, closeIndex, nil
	}
	return whomst.RunMCP(context.Background(), call.In(), call.Out(),
		version(), open)
}
