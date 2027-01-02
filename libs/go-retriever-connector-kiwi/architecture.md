# go-retriever-connector-kiwi architecture

The Kiwi connector is a library, so it uses ports and adapters without extra domain-driven design folders. It belongs
to the one bounded context of this repository, retrieval, and it is one outbound adapter of that context: a JSON-RPC
over HTTPS gateway for a Kiwi TCMS server that implements the gateway ports of the contract, the shared kernel. The
use cases call it through those ports, and the app's composition root builds it.

## Packages

| Package | Role                     | Holds                                                                          |
| ------- | ------------------------ | ------------------------------------------------------------------------------ |
| `kiwi`  | JSON-RPC gateway adapter | the gateway, its client, reader, writer, decoders, Markdown renderer, and seam |

The `behaviour` and `scripts` folders hold the behaviour tests and the coverage exclusions. Neither is a Go package
of the production code.

## Dependency rule

```mermaid
flowchart TD
  accTitle: Kiwi connector dependencies
  accDescr: The kiwi adapter depends on the contract library and on standard networking packages.
  kiwi["kiwi (adapter)"] --> contract["libs/go-retriever-contract"]
  kiwi --> network["net, net/http, net/url,<br/>crypto/tls, crypto/x509"]
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

- The only module of the repository the production code imports is the contract. The testkit serves the tests only,
  and the production code imports no stub, runtime, engine, or app package.
- The adapter may use the network packages a JSON-RPC client needs: `net`, `net/http`, `net/http/httptrace`,
  `net/url`, `crypto/tls`, and `crypto/x509`. It imports no file, process, environment, or randomness package, nor
  `path/filepath` or `io/fs`. The test seam holds only the client, which `ClientFromPEM` builds from the base address
  and the bytes of its CA file. The app's configuration adapter reads and checks its variables.
- Only `kiwi.go` names the real clock: it holds the default clock and sleep of a gateway. Every other file takes the
  time and the waits from the gateway's fields, which the `WithClock` and `WithSleep` options replace in a test.

## Enforcement

- `architecture_test.go` parses every Go file of the module with `go/parser` and fails when a file breaks the rule
  of its package. It embeds the source, so it is a hermetic unit test that runs in `test:unit`. Its own fixtures
  plant each kind of violation and check that the rule catches it.
- `layout_test.go` pins the one public package, `kiwi`. It fails when any other production package sits outside
  `internal/`, when `kiwi` holds no production file, or when a folder or a package is named after a layer. Its
  fixtures plant each violation, and it runs in `test:unit`.
- `apps/retriever-cli/tests/architecture` checks the layering across the modules.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
