# Shared libraries

`libs/` holds the Go libraries that the `retriever-cli` app builds on, and that the connectors and the testkit build on
too. Each library is its own Go module, with its own `go.mod`, its own Nx project, and its own tag.

## Libraries

- [go-retriever-contract/](./go-retriever-contract/) holds the plain types, the ports, the operation catalog, and the
  contract version. It imports no other library.
- [go-retriever-runtime/](./go-retriever-runtime/) holds the use cases, the catalog and env-file loaders, the config
  paths, the export sink, and the gateway registry. It imports the contract.
- [go-retriever-testkit/](./go-retriever-testkit/) holds the stub servers, the in-memory file tree, the shared source
  contract suite, the synthetic replies, and the behaviour suite runner. Tests import it, and production code does not.
- [go-retriever-connector-kiwi/](./go-retriever-connector-kiwi/) is the Kiwi test-management source.
- [go-retriever-spec/](./go-retriever-spec/) holds the model of a declarative connector spec, its JSON Schema, the
  validation that refuses a bad spec, and the review of a valid one. It imports the contract.
- [go-retriever-engine/](./go-retriever-engine/) runs the read operations of a valid spec against one source. It imports
  the contract and the spec, and its replay stub in `engine/replay` serves the spec's read examples to tests.
- [go-retriever-plugin/](./go-retriever-plugin/) starts one pinned out-of-process plugin per call and speaks JSON-RPC
  2.0 with it. It imports the contract. It is the only module whose production code imports `os/exec`.

Each library folder is one level deep, directly under `libs/`. The root `package.json` lists `libs/*` as an npm
workspace pattern. Go does not read that pattern, so each module resolves its siblings through its own `replace`
directives.

## Before you change a library

- [Library layering](../docs/explanation/library-layering.md) states which module may import which, and why.
- [Go modules and tags](../docs/reference/go-modules-and-tags.md) lists the module paths, the Nx tags, the versions, and
  the tag format.
- [Add a connector](../docs/how-to/add-a-connector.md) lists the steps for a new source.
