// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package whomst

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeIndex answers Identify from fixed sessions or one error.
type fakeIndex struct {
	answers map[string][]Session
	err     error
}

// Identify returns the scripted sessions for a reference.
func (f fakeIndex) Identify(
	ctx context.Context, ref string,
) ([]Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.answers[ref], nil
}

// writeTestBindings puts a bindings file in a temporary directory.
func writeTestBindings(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bindings")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestANameResolvesToItsKarlSession returns the canonical ref and harness.
//
//	tests: New, Resolver.Resolve, Resolver.resolveBinding, describeBindings
//	behaviour: a bound name resolves to Karl's canonical session and harness
//	added: 2026-12-29
func TestANameResolvesToItsKarlSession(t *testing.T) {
	ctx := context.Background()
	index := fakeIndex{answers: map[string][]Session{
		"codex:native-one": {{Key: "codex:key-one",
			Harness: "codex", Native: "native-one"}},
	}}
	path := writeTestBindings(t, "atlas codex:native-one\n")
	r := New(path, index)
	got, err := r.Resolve(ctx, "atlas")
	if err != nil {
		t.Fatal(err)
	}
	want := Resolution{Name: "atlas", Ref: "codex:key-one",
		Harness: "codex", Status: Verified}
	if got != want {
		t.Errorf("got %#v, want %#v", got, want)
	}
	raw, err := New(path, nil).Resolve(ctx, "atlas")
	if err != nil || raw.Ref != "codex:native-one" || raw.Harness != "" ||
		raw.Status != Unverified {
		t.Errorf("without index got %#v, %v", raw, err)
	}
	if _, err := parseBindings("atlas codex:one\n"); err != nil {
		t.Fatal(err)
	}
	parts := describeBindings([]binding{{Line: 2, Ref: "a"},
		{Line: 3, Ref: "b"}})
	if parts != "line 2: a, line 3: b" {
		t.Errorf("described %q", parts)
	}
	listed, err := New(path, fakeIndex{}).List(ctx)
	if err != nil || len(listed) != 1 || listed[0].Ref != "codex:native-one" ||
		listed[0].Status != Stale {
		t.Errorf("unknown ref list %#v, %v", listed, err)
	}
	unavailable := New(path, fakeIndex{err: errors.New("down")})
	got, err = unavailable.Resolve(ctx, "atlas")
	if err != nil || got.Ref != "codex:native-one" || got.Harness != "" ||
		got.Status != Unverified {
		t.Errorf("unavailable index got %#v, %v", got, err)
	}
}

// TestAStaleNameIsRefusedButUnverifiedIsNot distinguishes both cases.
//
//	tests: Resolver.Resolve, FormatResolution
//	behaviour: stale names fail while unverified names return a status
//	anti-test of: TestANameResolvesToItsKarlSession
//	added: 2026-12-29
func TestAStaleNameIsRefusedButUnverifiedIsNot(t *testing.T) {
	ctx := context.Background()
	path := writeTestBindings(t, "atlas codex:gone\n")
	stale, err := New(path, fakeIndex{}).Resolve(ctx, "atlas")
	if !errors.Is(err, ErrStale) || stale.Name != "atlas" ||
		stale.Ref != "codex:gone" || stale.Status != Stale {
		t.Errorf("stale got %#v, %v", stale, err)
	}
	got, err := New(path, nil).Resolve(ctx, "atlas")
	if err != nil || got.Status != Unverified || got.Ref != "codex:gone" {
		t.Errorf("unverified got %#v, %v", got, err)
	}
	ambiguous := fakeIndex{err: fmt.Errorf("%w: many",
		ErrAmbiguousSession)}
	if _, err := New(path, ambiguous).Resolve(ctx, "atlas"); !errors.Is(err,
		ErrAmbiguousSession) {
		t.Errorf("ambiguous error %v", err)
	}
	listed, err := New(path, fakeIndex{}).List(ctx)
	if err != nil || len(listed) != 1 || listed[0].Status != Stale {
		t.Errorf("stale list %#v, %v", listed, err)
	}
	if got := FormatResolution(stale); got != "atlas -> codex:gone (stale)" {
		t.Errorf("stale format %q", got)
	}
	if got := FormatResolution(Resolution{Name: "atlas", Ref: "r",
		Status: Unverified}); got != "atlas -> r (unverified)" {
		t.Errorf("unverified format %q", got)
	}
}

// TestAnUnknownNameIsRefused reports the name without guessing another one.
//
//	tests: Resolver.Resolve, readBindings
//	behaviour: an unknown name is refused explicitly
//	anti-test of: TestANameResolvesToItsKarlSession
//	added: 2026-12-29
func TestAnUnknownNameIsRefused(t *testing.T) {
	ctx := context.Background()
	missing := filepath.Join(t.TempDir(), "absent")
	if _, err := New(missing, nil).Resolve(ctx, "atlas"); !errors.Is(err,
		ErrUnknown) || !strings.Contains(err.Error(), `"atlas"`) {
		t.Errorf("missing file: %v", err)
	}
	path := writeTestBindings(t, "beacon codex:q\n")
	if _, err := New(path, nil).Resolve(ctx, "atlas"); !errors.Is(err,
		ErrUnknown) || !strings.Contains(err.Error(), `"atlas"`) {
		t.Errorf("other name: %v", err)
	}
	listed, err := New(missing, nil).List(ctx)
	if err != nil || len(listed) != 0 {
		t.Errorf("missing list %#v, %v", listed, err)
	}
}

// TestAnAmbiguousNameIsRefused reports every conflicting binding.
//
//	tests: Resolver.Resolve, Resolver.List, describeBindings
//	behaviour: a duplicated name is refused with its lines and refs
//	anti-test of: TestANameResolvesToItsKarlSession
//	added: 2026-12-29
func TestAnAmbiguousNameIsRefused(t *testing.T) {
	ctx := context.Background()
	path := writeTestBindings(t,
		"atlas codex:a\nbeacon codex:q\natlas opencode:b\n")
	r := New(path, nil)
	_, err := r.Resolve(ctx, "atlas")
	if !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("got %v", err)
	}
	for _, want := range []string{"2 times", "line 1: codex:a",
		"line 3: opencode:b"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%v does not say %q", err, want)
		}
	}
	listed, err := r.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 3 || listed[0].Name != "atlas" ||
		listed[1].Name != "atlas" || listed[2].Name != "beacon" {
		t.Errorf("listed %#v", listed)
	}
}

// TestBindingsLockSerializesWriters keeps concurrent binds from colliding.
//
//	tests: lockBindings, bindingsLock.unlock, flock
//	behaviour: an exclusive lock prevents two writers reading the same file
//	added: 2026-12-29
func TestBindingsLockSerializesWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bindings")
	first, err := lockBindings(path)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan *bindingsLock, 1)
	go func() {
		second, lockErr := lockBindings(path)
		if lockErr == nil {
			got <- second
		}
	}()
	select {
	case <-got:
		t.Fatal("second lock did not wait")
	case <-time.After(20 * time.Millisecond):
	}
	first.unlock()
	second := <-got
	second.unlock()
	failing := func(int, int) error { return errors.New("flock failed") }
	old := flock
	flock = failing
	t.Cleanup(func() { flock = old })
	if _, err := lockBindings(path); err == nil {
		t.Error("flock failure ignored")
	}
}

// TestConcurrentBindsKeepEveryName preserves all concurrent writes.
//
//	tests: Resolver.Bind, lockBindings, bindingsLock.unlock
//	behaviour: concurrent binds to different names leave every binding
//	added: 2026-12-29
func TestConcurrentBindsKeepEveryName(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "bindings")
	answers := map[string][]Session{}
	for i := 0; i < 24; i++ {
		ref := fmt.Sprintf("codex:ref-%02d", i)
		answers[ref] = []Session{{Key: fmt.Sprintf("codex:key-%02d", i),
			Harness: "codex"}}
	}
	r := New(path, fakeIndex{answers: answers})
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := 0; i < 24; i++ {
		ref := fmt.Sprintf("codex:ref-%02d", i)
		name := fmt.Sprintf("name-%02d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := r.Bind(ctx, name, ref)
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("bind: %v", err)
	}
	listed, err := r.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 24 {
		t.Errorf("got %d bindings, want 24", len(listed))
	}
}

// TestLockRefusesBadPaths reports missing folders and lock failures.
//
//	tests: lockBindings
//	behaviour: bad lock paths return errors
//	anti-test of: TestBindingsLockSerializesWriters
//	added: 2026-12-29
func TestLockRefusesBadPaths(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := lockBindings(filepath.Join(blocker, "x", "bindings")); err == nil {
		t.Error("missing folder accepted")
	}
	index := fakeIndex{answers: map[string][]Session{
		"codex:x": {{Key: "codex:xk", Harness: "codex"}},
	}}
	if _, err := New(filepath.Join(blocker, "x", "bindings"), index).
		Bind(context.Background(), "atlas", "codex:x"); err == nil {
		t.Error("bind with unwritable lock path succeeded")
	}
	path := filepath.Join(dir, "bindings")
	if err := os.Mkdir(path+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := lockBindings(path); err == nil {
		t.Error("lock directory accepted")
	}
}

// TestAChangedBindingKeepsItsName moves a workload to a new harness.
//
//	tests: Resolver.Bind
//	behaviour: rebinding changes ref and harness while the name stays
//	added: 2026-12-29
func TestAChangedBindingKeepsItsName(t *testing.T) {
	ctx := context.Background()
	index := fakeIndex{answers: map[string][]Session{
		"codex:native": {{Key: "codex:key", Harness: "codex",
			Native: "native"}},
		"codex:key": {{Key: "codex:key", Harness: "codex",
			Native: "native"}},
		"opencode:ses_new": {{Key: "opencode:key", Harness: "opencode",
			Native: "ses_new"}},
		"opencode:key": {{Key: "opencode:key", Harness: "opencode",
			Native: "ses_new"}},
	}}
	path := filepath.Join(t.TempDir(), "nested", "bindings")
	r := New(path, index)
	first, err := r.Bind(ctx, "atlas", "codex:native")
	if err != nil {
		t.Fatal(err)
	}
	if first.Ref != "codex:key" || first.Harness != "codex" {
		t.Errorf("first %#v", first)
	}
	old, err := r.Resolve(ctx, "atlas")
	if err != nil || old != first {
		t.Fatalf("old %#v, %v", old, err)
	}
	second, err := r.Bind(ctx, "atlas", "opencode:ses_new")
	if err != nil {
		t.Fatal(err)
	}
	now, err := r.Resolve(ctx, "atlas")
	if err != nil {
		t.Fatal(err)
	}
	if now != second || now.Name != "atlas" ||
		now.Ref != "opencode:key" || now.Harness != "opencode" {
		t.Errorf("now %#v, second %#v", now, second)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), "atlas") != 1 {
		t.Errorf("bindings kept duplicates: %q", raw)
	}
}

// TestBindRefusesBadInput leaves the bindings file unchanged.
//
//	tests: Resolver.Bind, ambiguousSession, describeSessions
//	behaviour: bad names, refs and sessions are refused without a write
//	anti-test of: TestAChangedBindingKeepsItsName
//	added: 2026-12-29
func TestBindRefusesBadInput(t *testing.T) {
	ctx := context.Background()
	path := writeTestBindings(t, "beacon codex:q\n")
	index := fakeIndex{answers: map[string][]Session{
		"codex:native": {{Key: "codex:key", Harness: "codex"}},
		"dup:ref": {{Key: "codex:a", Harness: "codex", Native: "a"},
			{Key: "claude:b", Harness: "claude", Native: "b"}},
	}}
	r := New(path, index)
	checks := []struct {
		name, ref string
		want      error
	}{
		{"-bad", "codex:native", ErrBadBinding},
		{"atlas", "bad ref", ErrBadBinding},
		{"atlas", "unknown:ref", ErrUnknownSession},
		{"atlas", "dup:ref", ErrAmbiguousSession},
	}
	for _, one := range checks {
		if _, err := r.Bind(ctx, one.name, one.ref); !errors.Is(err, one.want) {
			t.Errorf("bind %q %q: %v", one.name, one.ref, err)
		}
	}
	if _, err := New(path, nil).Bind(ctx, "atlas", "codex:native"); !errors.Is(err, ErrNoIndex) {
		t.Errorf("no index: %v", err)
	}
	broken := fakeIndex{err: errors.New("down")}
	if _, err := New(path, broken).Bind(ctx, "atlas", "codex:native"); err == nil || !strings.Contains(err.Error(), "down") {
		t.Errorf("index error: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != "beacon codex:q\n" {
		t.Errorf("file changed to %q, %v", after, err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, err := New(path, index).Resolve(canceled, "beacon"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled resolve: %v", err)
	}
}

// TestBindingsCanBeListedAndUnbound covers list ordering and removal.
//
//	tests: Resolver.List, Resolver.Unbind
//	behaviour: list sorts every binding and unbind removes only one name
//	added: 2026-12-29
func TestBindingsCanBeListedAndUnbound(t *testing.T) {
	ctx := context.Background()
	path := writeTestBindings(t,
		"beacon codex:q\natlas codex:c\nada codex:a\n")
	index := fakeIndex{answers: map[string][]Session{
		"codex:c": {{Key: "codex:ck", Harness: "codex"}},
		"codex:q": {{Key: "codex:qk", Harness: "codex"}},
		"codex:a": {{Key: "codex:ak", Harness: "codex"}},
		"amb": {{Key: "codex:one", Harness: "codex"},
			{Key: "claude:two", Harness: "claude"}},
	}}
	r := New(path, index)
	got, err := r.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Name != "ada" || got[1].Name != "atlas" ||
		got[2].Name != "beacon" || got[1].Ref != "codex:ck" {
		t.Errorf("list %#v", got)
	}
	if err := r.Unbind("atlas"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Resolve(ctx, "atlas"); !errors.Is(err, ErrUnknown) {
		t.Errorf("unbound name: %v", err)
	}
	if err := r.Unbind("atlas"); !errors.Is(err, ErrUnknown) {
		t.Errorf("unbind twice: %v", err)
	}
	if err := r.Unbind("-bad"); !errors.Is(err, ErrBadBinding) {
		t.Errorf("bad name: %v", err)
	}
	if err := New(filepath.Join(path, "x"), nil).Unbind("ada"); err == nil {
		t.Error("missing parent read succeeded")
	}
	amb := writeTestBindings(t, "x amb\n")
	if _, err := New(amb, index).List(ctx); !errors.Is(err,
		ErrAmbiguousSession) || !strings.Contains(err.Error(), "codex:one") {
		t.Errorf("ambiguous list: %v", err)
	}
	dir := t.TempDir()
	bad := New(dir, index)
	if _, err := bad.Resolve(ctx, "x"); err == nil {
		t.Error("resolve from a directory succeeded")
	}
	if _, err := bad.List(ctx); err == nil {
		t.Error("list from a directory succeeded")
	}
	if _, err := bad.Bind(ctx, "x", "codex:c"); err == nil {
		t.Error("bind with unreadable file succeeded")
	}
	if err := bad.Unbind("x"); err == nil {
		t.Error("unbind from a directory succeeded")
	}
	if _, err := r.Bind(ctx, "ada", "codex:a"); err != nil {
		t.Fatal(err)
	}
	locked := t.TempDir()
	path2 := filepath.Join(locked, "bindings")
	if err := os.WriteFile(path2, []byte("x codex:a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path2+".lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	if _, err := New(path2, index).Bind(ctx, "x", "codex:a"); err == nil {
		t.Error("bind in a read-only folder succeeded")
	}
}
