# whomst

<!-- firehouse: top -->
![whomst: workload names that outlive the session. an alias, never an identity.](doc/assets/banner.png)
<!-- /firehouse: top -->

Workload name resolution for the Vorrh. A familiar name such as `atlas`,
`beacon` or `harbor` resolves to the Karl session that workload is using now,
and to its current harness.

The contract is in [doc/interface.md](doc/interface.md).

## use

    whomst resolve atlas
    whomst list
    whomst bind atlas opencode:ses_abc
    whomst unbind atlas
    whomst mcp

Bindings are operator-owned lines in one text file. `bind` accepts any
reference Karl's `Identify` understands and stores Karl's canonical opaque
session key. Rebinding keeps the human-facing name while moving to a new
session or harness.

## configuration

`~/.config/whomst/config` names the bindings file and Karl's folder:

    bindings /path/to/bindings
    dir /path/to/karl

`--bindings` and `--dir` override them for one invocation. Karl owns the
session index; whomst keeps no session database and asks Karl's read-only
service rather than opening its database.

## library

`github.com/the-vorrh/whomst` exposes `Resolver.Resolve`, `Resolver.List`,
`Resolver.Bind` and `Resolver.Unbind` over an `Index` backed by Karl's typed
read-only identify operation. Unknown and ambiguous names are explicit
errors; stale and unverified bindings are distinct.

## non-goals

whomst does not launch agents, relay messages, choose models, grant
permissions or invent provenance. A name is an alias, not an identity or a
promise of continuity.

<!-- firehouse: bottom -->
![thinking. working. dreaming.](doc/assets/closing.png)
<!-- /firehouse: bottom -->
