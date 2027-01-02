# internal

The private packages of the app module. Go does not let another module import them.

- [retrieval/](./retrieval/README.md) is the one bounded context of the app, laid out as a hexagon: its use cases, its
  inbound adapters (the command-line interface, the MCP server, and the GraphQL service), and its outbound adapters.
- [wiring/](./wiring/README.md) is the composition root. It wires the adapters and the connectors to the libraries.

`arch_test.go` holds the dependency rule of each package, and `layout_test.go` holds the folder in which each Go file of
the app may sit. Both are unit tests.

The domain types, the ports, the source use cases, the source connectors, and the runtime loaders are not here. They are
libraries under [libs/](../../../libs/README.md).
