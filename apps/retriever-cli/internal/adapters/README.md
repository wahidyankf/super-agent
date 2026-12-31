# internal/adapters

The adapters of the app. An inbound adapter parses a request from outside and calls the use cases of the
[runtime](../../../../libs/go-retriever-runtime/README.md) and the
[contract](../../../../libs/go-retriever-contract/README.md). An outbound adapter gives the libraries a real call to the
operating system.

- [in/](./in/README.md) holds the command-line interface, the MCP server, and the read-only GraphQL service that
  `retriever serve` runs.
- [out/](./out/README.md) holds the host adapters: the real disk, clock, and network.
