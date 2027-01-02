# internal/retrieval

The retrieval bounded context, laid out as a hexagon. Its domain is the
[contract library](../../../../libs/go-retriever-contract/README.md), the shared kernel of the repository, so this
folder has no domain folder.

- [application/](./application/README.md) holds the use cases of the app.
- [adapters/](./adapters/README.md) holds the inbound adapters, which drive the use cases, and the outbound adapters,
  which reach something outside the process.
