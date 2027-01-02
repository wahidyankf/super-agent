---
title: Library layering
description: >-
  Which Go module may import which in the libraries split, why the contract sits at the bottom, and what a connector
  change touches.
category: explanation
tags:
  - explanation
  - go
  - architecture
  - libraries
---

# Library layering

The Go code of super-agent is one app and seven libraries. Each library is its own Go module, so an import rule is
also a rule between modules. This page explains the layers, the rules between them, and why the rules exist. The module
paths, versions, and tags are in [Go modules and tags](../reference/go-modules-and-tags.md).

## The layers

The contract is the bottom layer. Every other module depends on it, and it depends on no other module of this
repository. An arrow in the diagram points from the importer to the module it imports.

```mermaid
flowchart TD
    accTitle: Library layers and import arrows
    accDescr: The app imports the runtime and Kiwi connector, which import the contract. Tests import the testkit.
    cli["retriever-cli (the app)"] --> runtime["go-retriever-runtime"]
    cli --> kiwi["go-retriever-connector-kiwi"]
    runtime --> contract["go-retriever-contract"]
    kiwi --> contract
    testkit["go-retriever-testkit"] -->|production code| contract
    tests["tests of the app, the runtime,<br/>and the connectors"] -->|test code only| testkit
    classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

Pull request 17 retired `retriever-connector-outline`: the bundled-spec engine serves every Outline operation, so
the app no longer imports that module. Its directory was removed in the same pull request.
Pull request 39 retired `retriever-connector-jira`: the bundled-spec engine serves every Jira operation, so
the app no longer imports that module. Its directory was removed in the same pull request.

The app also imports the contract directly, and so do the runtime and the connectors. The diagram leaves those arrows
out to keep it readable.

## Who may import whom

| Module                     | Production code may import                   | Test code may also import  |
| -------------------------- | -------------------------------------------- | -------------------------- |
| `go-retriever-contract`    | nothing in this repository                   | nothing in this repository |
| `go-retriever-runtime`     | `go-retriever-contract`                      | `go-retriever-testkit`     |
| `go-retriever-connector-*` | `go-retriever-contract`                      | `go-retriever-testkit`     |
| `go-retriever-testkit`     | `go-retriever-contract`                      | nothing else               |
| `go-retriever-spec`        | `go-retriever-contract`                      | `go-retriever-testkit`     |
| `go-retriever-engine`      | `go-retriever-contract`, `go-retriever-spec` | `go-retriever-testkit`     |
| `go-retriever-plugin`      | `go-retriever-contract`                      | `go-retriever-testkit`     |
| `retriever-cli` (the app)  | `go-retriever-contract`, runtime, connectors | `go-retriever-testkit`     |

These rules follow from them:

- No module imports the app.
- A runtime does not import a connector, and a connector does not import the runtime or another connector.
- The contract imports no other module, in production code or in tests.
- Production code never imports the testkit.
- The contract, the spec module, and the runtime's `sources` package reach the outside world only
  through a port. Their production code
  imports none of the standard packages that reach outside the process: `net`, `net/http`, `os`, `os/exec`,
  `path/filepath`, `io/fs`, `log`, and `syscall`.
- The engine is the one module whose production code imports `net`, `net/http`, and `crypto/tls`, because it reaches its
  source over HTTPS. It imports none of `os`, `os/exec`, `path/filepath`, `io/fs`, or `syscall`, so it reads no local
  file, no environment variable, and no process. The key and the clock reach it through ports.
- The plugin is the one module whose production code imports `os/exec`: it starts the only child processes of the
  tool, one per plugin call. No other module imports it, and the architecture test fails on any new production
  import outside `libs/go-retriever-plugin`.

Third-party modules sit outside these rules. The runtime uses `go.yaml.in/yaml/v3` to parse the catalog, for example.

## Why the rules exist

**A connector change touches only itself and the app.** A connector imports only the contract in production code. No
other connector and no runtime imports it. A change to the wired Kiwi connector therefore changes that connector's
package and the app that wires it. The runtime does not change, and the contract does
not change. The retired Outline and Jira connectors are wired by no one.

**The contract is the stable part.** Every module depends on it, so it depends on nothing. Its version is the
`ContractVersion` constant, and a contract change bumps the minor version in v0.x. The [changelog](../../CHANGELOG.md)
records each such change.

**The kinds and the rows are values, not a registry.** The contract keeps no global list that a package appends to at
start-up. The composition root builds a `KindSet` and a row `Catalog`, and it passes them to the runtime. A new kind is
one more definition in the set that the root builds.

**The runtime works through ports.** Its use cases call a `SourceGateway`, a `SourceReader`, or a `SourceWriter`, and
the app supplies the concrete one through a builder in the registry. The runtime never names a connector, so a new
connector needs no change in the runtime.

**Test code stays out of the product.** The testkit holds the stubs, the in-memory file tree, the source contract
suite, and the behaviour suite runner. Only tests import it, so no stub code enters the production dependency graph.

**Affected builds stay exact.** Nx cannot read Go imports. Each Nx project therefore lists the modules it imports in
`implicitDependencies`, and `nx affected` uses that list to choose what to rebuild. The architecture test checks that
each list names every module the Go files import, so a missing edge fails a test instead of skipping a build.

## How the rules are checked

The architecture tests in [apps/retriever-cli/tests/architecture](../../apps/retriever-cli/tests/architecture/README.md)
apply the table to the Go source with the parser. The rule table has its own tests, which run without a build tag. The
walk over the real files carries the `integration` tag, and it runs in the `test:conformance` target. The tests also
check that each module's `go.mod` requires and replaces the siblings it imports.

Each library also has a layout test at its module root. It pins the library's public packages, and it fails on any
other production package outside `internal/` and on a folder or a package named after a layer.

## Known exceptions

The rules above cover the contract and the runtime's `sources` package. They do not cover the rest of the libraries, so
two exceptions exist:

- The retired Outline connector's seam lives in the app at
  `apps/retriever-cli/internal/retrieval/adapters/outbound/outlineseam`, where the root and the behaviour harness both
  read it, because the engine still reaches the stub Outline server through it. The retired Jira connector's seam lives
  beside it at `apps/retriever-cli/internal/retrieval/adapters/outbound/jiraseam`, with its issue and project ID checks,
  where the root, the gateway, and the behaviour harness all read it, because the engine still reaches the stub Jira
  server through it.
- The runtime's other packages, such as `catalog` and `markdownfiles`, name `os` types and take the file system as a
  parameter. Their production code calls no `os` function that reaches the disk. The app's composition root passes the
  real calls in.

The [test gates](../reference/retriever-cli-test-gates.md) page states the coverage and hermetic rules that apply to
these packages.
