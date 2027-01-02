# internal/retrieval/adapters

The adapters of the app. An inbound adapter parses a request from outside and calls the use cases of the
[runtime](../../../../../libs/go-retriever-runtime/README.md) and the
[contract](../../../../../libs/go-retriever-contract/README.md). An outbound adapter gives the libraries what they need
from outside the process.

- [inbound/](./inbound/README.md) holds the command-line interface, the MCP server, and the read-only GraphQL service
  that `retriever serve` runs.
- [outbound/](./outbound/README.md) holds the adapters to the disk, the clock, the network, the connector specs, and
  the test stubs.
