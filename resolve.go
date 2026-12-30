package whomst

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Errors that name resolution reports explicitly.
var (
	// ErrUnknown means no binding has the requested name.
	ErrUnknown = errors.New("whomst: unknown name")
	// ErrAmbiguous means more than one binding has the name.
	ErrAmbiguous = errors.New("whomst: ambiguous name")
	// ErrUnknownSession means Karl knows no session for a ref.
	ErrUnknownSession = errors.New("whomst: unknown session")
	// ErrAmbiguousSession means a ref names more than one Karl session.
	ErrAmbiguousSession = errors.New("whomst: ambiguous session")
	// ErrNoIndex means a binding write has no Karl index to check it.
	ErrNoIndex = errors.New("whomst: no karl index configured")
	// ErrStale means Karl confirmed the bound session is missing.
	ErrStale = errors.New("whomst: stale name")
)

// Status is how far Karl verified one binding.
type Status string

// The three ways a binding can stand when read.
const (
	// Verified means Karl identified exactly one live session.
	Verified Status = "verified"
	// Unverified means Karl could not be asked.
	Unverified Status = "unverified"
	// Stale means Karl answered and has no such session.
	Stale Status = "stale"
)

// Resolution is what one workload name resolves to now.
type Resolution struct {
	// Name is the human-facing alias, unchanged across harness moves.
	Name string `json:"name"`
	// Ref is an opaque Karl-compatible session reference.
	Ref string `json:"ref"`
	// Harness is Karl's platform for the session when available.
	Harness string `json:"harness,omitempty"`
	// Status distinguishes verified, unverified and stale bindings.
	Status Status `json:"status"`
}

// Session is one Karl session that a reference can mean.
type Session struct {
	// Key is Karl's unique session key, the canonical opaque ref.
	Key string
	// Harness is Karl's platform, such as codex or opencode.
	Harness string
	// Native is the harness's own session id.
	Native string
}

// Index is the part of Karl's session index that whomst reads.
type Index interface {
	// Identify returns the sessions that a ref can mean.
	Identify(ctx context.Context, ref string) ([]Session, error)
}

// Resolver resolves names from one operator-owned bindings file.
type Resolver struct {
	// Path is the bindings file to read and, on Bind or Unbind, write.
	Path string
	// Index is Karl's session index, or nil when unavailable.
	Index Index
}

// New makes a Resolver over a bindings file and an optional Karl index.
func New(path string, index Index) *Resolver {
	return &Resolver{Path: path, Index: index}
}

// Resolve returns the one binding for name, never guessing among several.
func (r *Resolver) Resolve(
	ctx context.Context, name string,
) (Resolution, error) {
	bs, err := readBindings(r.Path)
	if err != nil {
		return Resolution{}, err
	}
	var found []binding
	for _, b := range bs {
		if b.Name == name {
			found = append(found, b)
		}
	}
	switch len(found) {
	case 0:
		return Resolution{}, fmt.Errorf("%w: %q", ErrUnknown, name)
	case 1:
		out, err := r.resolveBinding(ctx, found[0])
		if err != nil {
			return Resolution{}, err
		}
		if out.Status == Stale {
			return out, fmt.Errorf(
				"%w: %q refers to missing session %q",
				ErrStale, out.Name, out.Ref,
			)
		}
		return out, nil
	default:
		return Resolution{}, fmt.Errorf("%w: %q is bound %d times: %s",
			ErrAmbiguous, name, len(found), describeBindings(found))
	}
}

// List returns every binding, sorted by name then ref.
func (r *Resolver) List(ctx context.Context) ([]Resolution, error) {
	bs, err := readBindings(r.Path)
	if err != nil {
		return nil, err
	}
	out := make([]Resolution, 0, len(bs))
	for _, b := range bs {
		one, err := r.resolveBinding(ctx, b)
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b Resolution) int {
		return cmp.Or(strings.Compare(a.Name, b.Name),
			strings.Compare(a.Ref, b.Ref))
	})
	return out, nil
}

// resolveBinding fills a binding's canonical ref, harness and status.
func (r *Resolver) resolveBinding(
	ctx context.Context, b binding,
) (Resolution, error) {
	out := Resolution{Name: b.Name, Ref: b.Ref, Status: Unverified}
	if r.Index == nil {
		return out, nil
	}
	got, err := r.Index.Identify(ctx, b.Ref)
	if err != nil {
		if ctx.Err() != nil {
			return Resolution{}, ctx.Err()
		}
		if errors.Is(err, ErrAmbiguousSession) {
			return Resolution{}, err
		}
		return out, nil
	}
	switch len(got) {
	case 0:
		out.Status = Stale
		return out, nil
	case 1:
		out.Ref = got[0].Key
		out.Harness = got[0].Harness
		out.Status = Verified
		return out, nil
	default:
		return Resolution{}, ambiguousSession(b.Ref, got)
	}
}

// ambiguousSession describes a ref that Karl matched several sessions.
func ambiguousSession(ref string, got []Session) error {
	return fmt.Errorf(
		"%w: %q matches %d sessions: %s",
		ErrAmbiguousSession, ref,
		len(got), describeSessions(got),
	)
}

// Bind sets name to one canonical Karl session, replacing its old entries.
func (r *Resolver) Bind(
	ctx context.Context, name, ref string,
) (Resolution, error) {
	if err := checkName(name); err != nil {
		return Resolution{}, fmt.Errorf("%w: %s", ErrBadBinding, err)
	}
	if err := checkRef(ref); err != nil {
		return Resolution{}, fmt.Errorf("%w: %s", ErrBadBinding, err)
	}
	if r.Index == nil {
		return Resolution{}, ErrNoIndex
	}
	got, err := r.Index.Identify(ctx, ref)
	if err != nil {
		return Resolution{}, fmt.Errorf("whomst: identify: %w", err)
	}
	switch len(got) {
	case 0:
		return Resolution{}, fmt.Errorf(
			"%w: %q", ErrUnknownSession, ref)
	case 1:
	default:
		return Resolution{}, ambiguousSession(ref, got)
	}
	canonical := got[0]
	lock, err := lockBindings(r.Path)
	if err != nil {
		return Resolution{}, err
	}
	defer lock.unlock()
	bs, err := readBindings(r.Path)
	if err != nil {
		return Resolution{}, err
	}
	kept := make([]binding, 0, len(bs)+1)
	for _, b := range bs {
		if b.Name != name {
			kept = append(kept, b)
		}
	}
	kept = append(kept, binding{Name: name, Ref: canonical.Key})
	if err := writeBindings(r.Path, kept); err != nil {
		return Resolution{}, err
	}
	return Resolution{Name: name, Ref: canonical.Key,
		Harness: canonical.Harness, Status: Verified}, nil
}

// Unbind removes every binding for name.
func (r *Resolver) Unbind(name string) error {
	if err := checkName(name); err != nil {
		return fmt.Errorf("%w: %s", ErrBadBinding, err)
	}
	lock, err := lockBindings(r.Path)
	if err != nil {
		return err
	}
	defer lock.unlock()
	bs, err := readBindings(r.Path)
	if err != nil {
		return err
	}
	kept := make([]binding, 0, len(bs))
	for _, b := range bs {
		if b.Name != name {
			kept = append(kept, b)
		}
	}
	if len(kept) == len(bs) {
		return fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	return writeBindings(r.Path, kept)
}

// describeBindings lists conflicting entries for an ambiguous name.
func describeBindings(bs []binding) string {
	parts := make([]string, len(bs))
	for i, b := range bs {
		parts[i] = fmt.Sprintf("line %d: %s", b.Line, b.Ref)
	}
	return strings.Join(parts, ", ")
}

// describeSessions lists sessions that a ref matched.
func describeSessions(got []Session) string {
	parts := make([]string, len(got))
	for i, one := range got {
		name := one.Harness + ":" + one.Native
		if one.Native == "" {
			name = one.Key
		}
		parts[i] = name
	}
	return strings.Join(parts, ", ")
}
