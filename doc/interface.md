# whomst interface

whomst resolves a human-facing workload name, such as `atlas`, `beacon` or
`harbor`, to the Karl session reference that workload is currently using.
The name survives a move between harnesses, models and sessions.

A name is an alias. It is not an identity, credential, permission or claim
that two sessions are the same continuous thing.

## terms

- **name**: a case-sensitive alias such as `atlas`. Names match exactly.
- **ref**: an opaque Karl-compatible session reference. A binding stores
  Karl's session key, which `karl who` and `karl pull` accept.
- **binding**: one operator-owned line pairing a name with a ref.
- **harness**: Karl's platform for the referenced session, such as `codex`
  or `opencode`, when Karl's index can answer for it.

whomst owns no session index. It asks Karl's running service over its
read-only socket for identity and harness, and keeps only bindings in a
text file. Bindings are not a second session database.

## bindings file

The file is UTF-8 text. Blank lines and lines whose first non-space byte is
`#` are ignored. Every other line is `NAME REF`, separated by whitespace, with
no extra fields. `NAME` is ASCII letters, digits, `.`, `_` or `-`, starting
with a letter or digit. `REF` is non-empty and has no whitespace.

    # whomst bindings: NAME REF
    atlas	opencode:6531c3a9...

A name may appear only once for resolution. Duplicate entries are reported,
never silently reduced to the first or last. A missing bindings file is an
empty list for reads, and is created by `bind`.

## Go library

The root package is `github.com/the-vorrh/whomst`.

    type Status string

    const (
        Verified   Status = "verified"
        Unverified Status = "unverified"
        Stale      Status = "stale"
    )

    type Resolution struct {
        Name    string `json:"name"`
        Ref     string `json:"ref"`
        Harness string `json:"harness,omitempty"`
        Status  Status `json:"status"`
    }

    type Session struct {
        Key     string
        Harness string
        Native  string
    }

    type Index interface {
        Identify(ctx context.Context, ref string) ([]Session, error)
    }

    type Resolver struct {
        Path  string
        Index Index
    }

    func New(path string, index Index) *Resolver
    func (r *Resolver) Resolve(
        ctx context.Context, name string,
    ) (Resolution, error)
    func (r *Resolver) List(ctx context.Context) ([]Resolution, error)
    func (r *Resolver) Bind(
        ctx context.Context, name, ref string,
    ) (Resolution, error)
    func (r *Resolver) Unbind(name string) error

`Resolve` returns exactly one binding. It wraps `ErrUnknown` when the name
has no entry and `ErrAmbiguous` when the name has more than one. A stored ref
that identifies more than one Karl session wraps `ErrAmbiguousSession`.

Karl verified one session gives `Verified` and its harness. If Karl cannot
be asked, the ref is returned with `Unverified` and an empty harness. If Karl
answers and has no such session, the alias is kept, `Status` is `Stale`, and
`ErrStale` is returned with the resolution.

`List` returns every binding sorted by name then ref. Duplicate names and
stale refs remain visible. `Bind` and `Unbind` are the operator-controlled
writes; they hold an exclusive lock on an adjacent `.lock` file, rewrite the
file atomically, and release the lock.

`Bind` replaces every entry for its name with one canonical binding. It
validates the ref through Karl, refusing an unknown or ambiguous session.
`Unbind` removes every entry for its name.

`OpenKarl(ctx, dir)` returns an `Index` over Karl's read-only service.
It uses the typed identify socket operation (`POST /identify`), which calls
Karl's existing `Store.Identify`; no events are read and no pull header is
parsed.

It opens no database, runs no migration, takes no lock and writes no SQL.
A Karl older than the identify operation leaves bindings unverified.

## configuration

The file is `~/.config/whomst/config`, read with puzzlemouth's config schema:

    bindings /path/to/guarded/bindings
    dir /path/to/karl

`--bindings` and `--dir` override the config for one invocation. There are
no default paths. A missing Karl folder means bindings resolve as unverified;
`bind` still requires it so the session can be checked and canonicalized.

## command line

- `whomst resolve NAME [--json]`: print one binding, or why it failed.
- `whomst list [--json]`: print every binding, or say there are none.
- `whomst bind NAME REF [--dry-run]`: set a binding from any form Karl's
  `Identify` accepts, storing Karl's canonical session key.
- `whomst unbind NAME [--dry-run]`: remove a binding.
- `whomst mcp`: serve the MCP tool on standard input and output.

Text output is `NAME -> REF (HARNESS)` when verified, `(unverified)` when
Karl could not answer, and `(stale)` when Karl confirmed the session is gone.
JSON is the `Resolution` object or an array of them. Errors go to standard
error and exit 1; usage errors exit 2.

## MCP

Following Karl's convention, `whomst mcp` declares one read-only tool named
`whomst`. It is idempotent and closed-world. Its schema takes one optional
string, `name`. With `name`, it resolves; without `name`, it lists.

Results are the command line's text lines. Failures are tool errors with the
explicit reason. The MCP interface never writes bindings.

## moving a workload between harnesses

1. Start or find the continuation session in the new harness.
2. The operator runs `whomst bind atlas <new-session-ref>`.
3. Callers keep asking for `atlas` and receive the new ref and harness.

The old session is not deleted, renamed, signaled or modified. Karl keeps
its history under its own session key. whomst changes only the alias line.

## what it does not do

whomst does not launch or manage agents, relay messages, choose a model,
establish authority, grant access or invent provenance. It does not read
transcripts itself or merge histories. Karl remains history; vulture remains
harness integration.
