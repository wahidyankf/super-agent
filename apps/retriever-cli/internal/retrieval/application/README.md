# internal/retrieval/application

The application layer of the app. It imports no adapter, and it reads no file, environment variable, clock, or network.
The source use cases are not here: they are in the
[runtime library](../../../../../libs/go-retriever-runtime/README.md).

- `conformance/` runs the conformance suite of one connector spec, with its replay.
