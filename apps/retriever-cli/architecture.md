# retriever-cli architecture

The app is laid out as a hexagon with light domain-driven design. It belongs to the one bounded context of this
repository, retrieval, in the folder `internal/retrieval`. The domain is the contract library, the shared kernel: its
types, its ports, and its operation catalog. So the context has no `domain` folder here, and the app holds no domain
code. The use cases are the source use cases of the runtime library, and the connector conformance check in the
application layer. The inbound adapters turn a command line, an MCP session, or a GraphQL request into a call of a use
case. The outbound adapters reach the disk, the clock, the network, the bundled connector specs, and the test stubs.
The composition root in `internal/wiring` stays outside the context and joins them, and the binary's `main` package
calls only the root.

## Packages

| Package                                              | Role               | Holds                                              |
| ---------------------------------------------------- | ------------------ | -------------------------------------------------- |
| `cmd/retriever`                                      | binary entry point | `main`, which hands the command line to the root   |
| `internal/wiring`                                    | composition root   | the host, the gateways, spec loading, the CLI run  |
| `internal/retrieval/application/conformance`         | use case           | the conformance suite of one spec, with its replay |
| `internal/retrieval/adapters/inbound/cli`            | inbound adapter    | commands, flags, output, exit statuses             |
| `internal/retrieval/adapters/inbound/mcp`            | inbound adapter    | the MCP server, one tool per operation row         |
| `internal/retrieval/adapters/inbound/graphql`        | inbound adapter    | the read-only GraphQL service of `serve`           |
| `internal/retrieval/adapters/outbound/host`          | outbound adapter   | real disk openers, path checks, clock, network     |
| `internal/retrieval/adapters/outbound/outlineattach` | outbound adapter   | Outline attachment download and upload             |
| `internal/retrieval/adapters/outbound/connectorspec` | outbound adapter   | spec files into kinds, rows, and models            |
| `internal/retrieval/adapters/outbound/jiraseam`      | outbound test seam | client of the loopback Jira stub seam              |
| `internal/retrieval/adapters/outbound/outlineseam`   | outbound test seam | client of the loopback Outline stub seam           |

## Move map

The app took the hexagonal folders from the earlier layout as follows.

| Before                                | Now                                                  |
| ------------------------------------- | ---------------------------------------------------- |
| `cmd/retriever`                       | `cmd/retriever` (unchanged)                          |
| `internal/wiring`                     | `internal/wiring` (unchanged)                        |
| `internal/conformance`                | `internal/retrieval/application/conformance`         |
| `internal/adapters/in/cli`            | `internal/retrieval/adapters/inbound/cli`            |
| `internal/adapters/in/graphql`        | `internal/retrieval/adapters/inbound/graphql`        |
| `internal/adapters/in/mcp`            | `internal/retrieval/adapters/inbound/mcp`            |
| `internal/adapters/out/host`          | `internal/retrieval/adapters/outbound/host`          |
| `internal/adapters/out/outlineattach` | `internal/retrieval/adapters/outbound/outlineattach` |
| `internal/connectorspec`              | `internal/retrieval/adapters/outbound/connectorspec` |
| `internal/jiraseam`                   | `internal/retrieval/adapters/outbound/jiraseam`      |
| `internal/outlineseam`                | `internal/retrieval/adapters/outbound/outlineseam`   |
| `architecture_test.go`                | `internal/arch_test.go`                              |

The CLI reaches the connector spec loader through the `SpecLoader` port of its `Deps`, and the MCP tool texts through
the `ToolsTextFunc` port. The root fills both, so no adapter imports another adapter. The `tests` folder holds the
behaviour, conformance, and architecture tests and the spec stub, and the `scripts` folder holds the release build and
the coverage exclusions. Neither is production code.

## Dependency rule

```mermaid
flowchart TD
  accTitle: Retriever command-line tool: wiring and adapters
  accDescr: Wiring connects the CLI, MCP, and GraphQL adapters and the outbound adapters to the shared libraries.
  main["cmd/retriever"] --> wiring["internal/wiring (root)"]
  wiring --> cli["inbound/cli"]
  wiring --> mcp["inbound/mcp"]
  wiring --> graphql["inbound/graphql"]
  wiring --> host["outbound/host"]
  wiring --> specs["connectorspec"]
  wiring --> attach["outbound/outlineattach"]
  wiring --> seams["jiraseam, outlineseam"]
  cli --> conformance["conformance (use case)"]
  cli --> libs["libs: contract, runtime,<br/>spec, plugin"]
  mcp --> libs
  graphql --> libs
  conformance --> libs
  host --> libs
  attach --> libs
  specs --> libs
  seams --> libs
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

- `main` imports only the root, and only the root imports an adapter of the app.
- No adapter imports another adapter. What an adapter needs of another one reaches it through its
  `Deps`, which the root fills. The CLI is the one inbound adapter that imports the conformance use case.
- An outbound adapter imports no other package of the app.
- The application layer imports no adapter and no composition root. `conformance` reads no file, environment
  variable, clock, or network: the caller passes the spec in, and the replay answers from the examples of the spec.
- No production package imports the test kit or the app's spec stub.
- Each package may import only the effect packages of the standard library that its role names, such as the disk,
  the network, or signals. Only the host adapter, the root, the CLI, and the MCP defaults name the real clock, and
  `connectorspec` reads the specs only through the `io/fs` files it is given.
- Across the modules, the app may import every library, but only its tests import the test kit, and no library
  imports the app. See
  [library layering](../../docs/explanation/library-layering.md).

## Enforcement

- `internal/arch_test.go` parses the production Go files of the module with `go/parser` and fails when a file breaks
  the rule of its package. A package with no rule fails too.
- `internal/layout_test.go` fails when a Go file sits outside `cmd/retriever`, `internal/wiring`, or a layer of
  `internal/retrieval`, when a file of the main package other than `main.go` is production code, when the app holds
  domain code, and when a layer is empty.
- Both read the sources that `source.go` embeds, so they are hermetic unit tests that run in `test:unit`. Their
  fixtures plant each kind of violation and check that the rule catches it.
- `tests/architecture` checks the layering across the modules and the hermetic rule of the untagged tests.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
