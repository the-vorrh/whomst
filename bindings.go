// Package whomst resolves human-facing workload names to Karl session
// references and their current harnesses.
//
// A name is an operator-owned alias, never an identity or a permission.
// Bindings live in a small text file; Karl owns all session indexing.
package whomst

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode"
)

// ErrBadBinding reports a bindings file line that cannot be read.
var ErrBadBinding = errors.New("whomst: bad binding")

// flock is the operating system's advisory file lock, replaced by tests.
var flock = syscall.Flock

// binding is one line of the operator's bindings file.
type binding struct {
	// Name is the human-facing alias, matched exactly.
	Name string
	// Ref is the Karl-compatible session reference stored for the name.
	Ref string
	// Line is the one-based line it came from, or zero when new.
	Line int
}

// bindingHeader begins every file that whomst writes.
const bindingHeader = "# whomst bindings: NAME REF\n"

// parseBindings reads the whole text of a bindings file.
func parseBindings(text string) ([]binding, error) {
	lines := strings.Split(text, "\n")
	var got []binding
	for i, line := range lines {
		at := i + 1
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		words := strings.Fields(trimmed)
		if len(words) != 2 {
			return nil, fmt.Errorf("%w: line %d: want NAME REF",
				ErrBadBinding, at)
		}
		name, ref := words[0], words[1]
		if err := checkName(name); err != nil {
			return nil, fmt.Errorf("%w: line %d: %s", ErrBadBinding,
				at, err)
		}
		if err := checkRef(ref); err != nil {
			return nil, fmt.Errorf("%w: line %d: %s", ErrBadBinding,
				at, err)
		}
		got = append(got, binding{Name: name, Ref: ref, Line: at})
	}
	return got, nil
}

// checkName refuses a name that is not a plain alias.
func checkName(name string) error {
	if name == "" {
		return errors.New("name is empty")
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9'
		mark := c == '.' || c == '_' || c == '-'
		if letter || mark && i > 0 {
			continue
		}
		return fmt.Errorf("name %q has %q", name, c)
	}
	return nil
}

// checkRef refuses a reference that is empty or not one word.
func checkRef(ref string) error {
	if ref == "" {
		return errors.New("ref is empty")
	}
	for _, r := range ref {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf(
				"ref %q has whitespace or control", ref)
		}
	}
	return nil
}

// readBindings reads a bindings file, treating a missing one as empty.
func readBindings(path string) ([]binding, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("whomst: read bindings: %w", err)
	}
	return parseBindings(string(raw))
}

// formatBindings writes entries in a stable order with the header.
func formatBindings(bs []binding) []byte {
	sorted := slices.Clone(bs)
	slices.SortFunc(sorted, func(a, b binding) int {
		return cmp.Or(strings.Compare(a.Name, b.Name),
			strings.Compare(a.Ref, b.Ref))
	})
	var text strings.Builder
	text.WriteString(bindingHeader)
	for _, b := range sorted {
		text.WriteString(b.Name)
		text.WriteByte('\t')
		text.WriteString(b.Ref)
		text.WriteByte('\n')
	}
	return []byte(text.String())
}

// bindingsLock is one exclusive lock over a bindings file.
type bindingsLock struct {
	file *os.File
}

// lockBindings waits for the writer holding path's lock, then takes it.
func lockBindings(path string) (*bindingsLock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("whomst: make bindings folder: %w", err)
	}
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("whomst: open bindings lock: %w", err)
	}
	if err := flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("whomst: lock bindings: %w", err)
	}
	return &bindingsLock{file: file}, nil
}

// unlock releases the lock and closes its file.
func (l *bindingsLock) unlock() {
	_ = flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
}

// writeBindings writes the file under its folder, replacing it whole.
func writeBindings(path string, bs []binding) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("whomst: make bindings folder: %w", err)
	}
	if err := atomicWrite(path, formatBindings(bs)); err != nil {
		return fmt.Errorf("whomst: write bindings: %w", err)
	}
	return nil
}

// atomicWrite replaces path with data through a neighbouring temporary.
func atomicWrite(path string, data []byte) error {
	return writeAtomic(path, func(f *os.File) error {
		_, err := f.Write(data)
		return err
	})
}

// writeAtomic performs put on a temporary file and renames it over path.
func writeAtomic(path string, put func(*os.File) error) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".whomst-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	putErr := put(temp)
	closeErr := temp.Close()
	if err := errors.Join(putErr, closeErr); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
