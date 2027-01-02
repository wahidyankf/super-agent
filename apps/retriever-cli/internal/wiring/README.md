# internal/wiring

The composition root of the `retriever` binary. It wires the outbound host adapters and the connectors to the
libraries, and it runs the command-line interface. Only the binary's `main` package imports it; the libraries and the
adapters do not.

- `run.go` holds `Main`, which reads the environment once at startup through the host adapter and runs one command line
  on the real host. `run` resolves the configuration paths and
  attaches the source commands through `attachSourcesFrom`, which loads the connector specs first, so their commands
  exist before the catalog is read. It also passes the MCP adapter's tool renderer to the CLI port
  `cli.ToolsTextFunc`.
- `host.go` defines the host that `run` takes: the streams, the working directory, the clock, the export sink, the
  connectors folder opener, and the engine ports. `realHost` is the host of the real process, built from the
  [host adapters](../retrieval/adapters/outbound/host/README.md), and only `Main` passes it.
- `connectors.go` reads the connectors folder and validates each spec. A folder that `--connectors-dir` names must
  exist, and a missing default folder loads no spec. It also builds one engine for each spec kind, and `loadSpec` is
  the spec loader that the CLI port `cli.SpecLoader` takes for the `connector test` command.
- `wiring.go` builds the registry of source builders for Outline, Kiwi, Jira, and each spec kind, the catalog, and the
  `serve` and `mcp` servers. It builds each enabled test seam's client from the settings that the configuration adapter
  checked. Kiwi's client constructor checks the base address again, so a caller outside the app gets the same rule.
- `jira_gateway.go` and `outline_gateway.go` adapt the connector clients to the gateway ports of the runtime.

The tests here cover the wiring, the host, and the spec folder. `wiring_closures_integration_internal_test.go`,
`wiring_files_integration_internal_test.go`, `profile_integration_internal_test.go`, and
`connectors_integration_internal_test.go` carry the `integration` build tag. The last one runs the bundled example spec
over loopback HTTPS against the stub in `tests/specstub`. The other tests use a fake host.
