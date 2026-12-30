// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package whomst

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestBindingsFileParsing reads comments, blank lines and CRLF as one list.
//
//	tests: parseBindings, checkName, checkRef, formatBindings
//	behaviour: a bindings file reads and writes names and refs with remarks
//	added: 2026-12-29
func TestBindingsFileParsing(t *testing.T) {
	text := "# remark\n\natlas\tcodex:one\r\n" +
		"beacon  opencode:ses_abc\n"
	got, err := parseBindings(text)
	if err != nil {
		t.Fatal(err)
	}
	want := []binding{
		{Name: "atlas", Ref: "codex:one", Line: 3},
		{Name: "beacon", Ref: "opencode:ses_abc", Line: 4},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
	formatted := formatBindings([]binding{
		{Name: "beacon", Ref: "z"}, {Name: "atlas", Ref: "b"},
		{Name: "atlas", Ref: "a"},
	})
	wantText := bindingHeader + "atlas\ta\natlas\tb\nbeacon\tz\n"
	if string(formatted) != wantText {
		t.Errorf("formatted %q, want %q", formatted, wantText)
	}
	path := filepath.Join(t.TempDir(), "bindings")
	if err := os.WriteFile(path, []byte("atlas codex:k\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	read, err := readBindings(path)
	if err != nil || len(read) != 1 || read[0].Name != "atlas" {
		t.Errorf("read %#v, %v", read, err)
	}
	if err := checkRef(""); err == nil {
		t.Error("empty ref was accepted")
	}
	for _, bad := range []string{"", "-x", "x/y", "x y", "1a!"} {
		if err := checkName(bad); err == nil {
			t.Errorf("name %q was accepted", bad)
		}
	}
	if _, err := parseBindings("atlas\n"); !errors.Is(err,
		ErrBadBinding) {
		t.Errorf("one field: %v", err)
	}
	if _, err := parseBindings("atlas a b\n"); !errors.Is(err,
		ErrBadBinding) {
		t.Errorf("three fields: %v", err)
	}
	if _, err := parseBindings("-bad ref\n"); !errors.Is(err,
		ErrBadBinding) {
		t.Errorf("bad name: %v", err)
	}
	if _, err := parseBindings("atlas codex:\x01\n"); !errors.Is(err,
		ErrBadBinding) {
		t.Errorf("bad ref: %v", err)
	}
}

// TestBindingsIOFailuresAreReported covers unreadable and unwritable files.
//
//	tests: readBindings, writeBindings, atomicWrite, writeAtomic
//	behaviour: failed reads and writes return an error and leave no temp file
//	anti-test of: TestBindingsFileParsing
//	added: 2026-12-29
func TestBindingsIOFailuresAreReported(t *testing.T) {
	dir := t.TempDir()
	asDir := filepath.Join(dir, "as-dir")
	if err := os.Mkdir(asDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := readBindings(asDir); err == nil {
		t.Error("reading a directory succeeded")
	}
	if err := writeBindings(asDir, nil); err == nil {
		t.Error("writing over a directory succeeded")
	}
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeBindings(filepath.Join(blocker, "x", "bindings"),
		nil); err == nil {
		t.Error("mkdiring under a file succeeded")
	}
	file := filepath.Join(dir, "bindings")
	if err := writeBindings(file, []binding{{Name: "a", Ref: "b"}}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != bindingHeader+"a\tb\n" {
		t.Errorf("wrote %q, %v", got, err)
	}
	putErr := errors.New("put failed")
	err = writeAtomic(filepath.Join(dir, "other"),
		func(*os.File) error { return putErr })
	if !errors.Is(err, putErr) {
		t.Errorf("writeAtomic error %v", err)
	}
	err = writeAtomic(asDir, func(*os.File) error { return nil })
	if err == nil {
		t.Error("renaming onto a directory succeeded")
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	if err := writeBindings(filepath.Join(locked, "bindings"),
		nil); err == nil {
		t.Error("writing in a read-only folder succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range entries {
		if strings.HasPrefix(one.Name(), ".whomst-") {
			t.Errorf("left temp file %q", one.Name())
		}
	}
}
