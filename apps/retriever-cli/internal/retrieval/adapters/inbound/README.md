# internal/retrieval/adapters/inbound

The inbound adapters. Each one parses an outside request and calls the core use cases.

- [`cli/`](./cli/README.md) is the command-line interface.
- [`mcp/`](./mcp/README.md) is the Model Context Protocol server.
- [`graphql/`](./graphql/README.md) is the read-only GraphQL service that `retriever serve` runs.
