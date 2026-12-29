# retriever-cli architecture

The app is laid out as a hexagon with light domain-driven design. It belongs to the one bounded context of this
repository, retrieval. The domain is the contract library, the shared kernel: its types, its ports, and its operation
catalog. The use cases are the source use cases of the runtime library, and the connector conformance check in
`internal/conformance`. The inbound adapters turn a command line, an MCP session, or a GraphQL request into a call of a
use case. The outbound adapters reach the disk, the clock, the network, the bundled connector specs, and the test stubs.
The composition root in `internal/wiring` joins them, and the binary's `main` package calls only the root.

## Packages

| Package                               | Role               | Holds                                                                      |
| ------------------------------------- | ------------------ | -------------------------------------------------------------------------- |
| `cmd/retriever`                       | binary entry point | `main`, which hands the command line to the root                           |
| `internal/wiring`                     | composition root   | the real host, the gateways, the spec loading, the CLI run                 |
| `internal/adapters/in/cli`            | inbound adapter    | the commands, flags, text and JSON output, and exit statuses               |
| `internal/adapters/in/mcp`            | inbound adapter    | the MCP server and one tool for each catalog operation row                 |
| `internal/adapters/in/graphql`        | inbound adapter    | the read-only GraphQL service that `serve` runs                            |
| `internal/conformance`                | use case           | the conformance suite of one connector spec, with its replay               |
| `internal/adapters/out/host`          | outbound adapter   | the real disk openers, path checks, clock, and network                     |
| `internal/adapters/out/outlineattach` | outbound adapter   | the Outline attachment flows: download, and upload with its URL rules      |
| `internal/connectorspec`              | outbound adapter   | the loader that turns spec files into kinds, rows, and models              |
| `internal/jiraseam`                   | outbound test seam | the client of the test seam for a loopback Jira stub, from its CA bytes    |
| `internal/outlineseam`                | outbound test seam | the client of the test seam for a loopback Outline stub, from its CA bytes |

The CLI reaches the connector spec loader through the `SpecLoader` port of its `Deps`, which the root fills, so no
inbound adapter imports an outbound one. The `tests` folder holds the behaviour, conformance, and architecture tests and
the spec stub, and the `scripts` folder holds the release build and the coverage exclusions. Neither is production
code.

## Dependency rule

```mermaid
flowchart TD
  accTitle: Retriever command-line tool: wiring and adapters
  accDescr: Wiring connects the CLI, MCP, and GraphQL adapters and the outbound adapters to the shared libraries.
  main["cmd/retriever"] --> wiring["internal/wiring (root)"]
  wiring --> cli["in/cli"]
  wiring --> mcp["in/mcp"]
  wiring --> graphql["in/graphql"]
  wiring --> host["out/host"]
  wiring --> specs["connectorspec"]
  wiring --> attach["out/outlineattach"]
  wiring --> seams["jiraseam, outlineseam"]
  cli --> mcp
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
- An inbound adapter imports no outbound adapter. The CLI may import the MCP adapter, for its tool texts, and the
  conformance use case.
- An outbound adapter imports no other package of the app.
- `conformance` imports no adapter. It reads no file, environment variable, clock, or network: the caller passes the
  spec in, and the replay answers from the examples of the spec.
- No production package imports the test kit or the app's spec stub.
- Each package may import only the effect packages of the standard library that its role names, such as the disk,
  the network, or signals. Only the host adapter, the root, the CLI, and the MCP defaults name the real clock, and
  `connectorspec` reads the specs only through the `io/fs` files it is given.
- Across the modules, the app may import every library, but only its tests import the test kit, and no library
  imports the app. See
  [library layering](../../docs/explanation/library-layering.md).

## Enforcement

- `architecture_test.go` parses the production Go files of the module with `go/parser` and fails when a file breaks
  the rule of its package. It embeds `cmd` and `internal`, so it is a hermetic unit test that runs in `test:unit`.
  Its fixtures plant each kind of violation and check that the rule catches it.
- `tests/architecture` checks the layering across the modules and the hermetic rule of the untagged tests.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
