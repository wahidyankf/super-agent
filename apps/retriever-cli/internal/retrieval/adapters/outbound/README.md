# internal/retrieval/adapters/outbound

The outbound adapters of the app. Each one implements a call that the libraries take as a function or a port, and
reaches something outside the process. No outbound adapter imports another package of the app.

- [host/](./host/README.md) holds the real disk, clock, and network.
- `connectorspec/` loads the bundled and user connector spec files.
- `outlineattach/` holds the Outline attachment download and upload.
- `jiraseam/` and `outlineseam/` hold the clients of the test seams for loopback stubs.
