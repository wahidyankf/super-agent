# go-retriever-engine architecture

The engine is a library, so it uses ports and adapters without extra domain-driven design folders. It belongs to the
one bounded context of this repository, retrieval, and it is one outbound adapter of that context: a gateway driven by a
connector spec, which runs the operations the spec declares over HTTPS and implements the gateway ports of the
contract, the shared kernel. The use cases call it through those ports, and the app's composition root builds it and
passes it the clock, the credentials, the identities, and the network through `Ports`.

## Packages

| Package         | Role                  | Holds                                                                      |
| --------------- | --------------------- | -------------------------------------------------------------------------- |
| `engine`        | spec gateway adapter  | the reads, the writes, the request renderer, the sender, the network guard |
|                 |                       | and its transport, the reply mapper, paging, the converters, and the codes |
| `engine/replay` | replay network double | an `http.RoundTripper` that answers from the examples of a spec            |

The `behaviour`, `scripts`, and `engine/testdata` folders hold the behaviour tests, the coverage exclusions, and the
spec fixture. None of them is a Go package of the production code.

## Dependency rule

```mermaid
flowchart TD
  accTitle: Engine library dependencies
  accDescr: The replay double and the engine adapter use the spec and contract libraries and standard networking.
  replay["engine/replay (test double)"] --> engine["engine (adapter)"]
  replay --> spec["libs/go-retriever-spec"]
  engine --> contract["libs/go-retriever-contract"]
  engine --> spec
  engine --> network["net, net/http,<br/>crypto/tls, crypto/x509"]
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

- The only modules of the repository the engine imports are the contract and the spec. It imports no runtime, plugin,
  connector, testkit, or app package, and it does not import its own replay double.
- The engine may use the network packages an HTTPS client needs: `net`, `net/http`, `net/http/httptrace`,
  `crypto/tls`, and `crypto/x509`. It imports no file, process, environment, or randomness package, nor
  `path/filepath` or `io/fs`, and no file of it names the real clock. The time, the waits, the key, and the dialer
  reach it through `Ports`.
- The replay double builds on the engine and the spec, and it may import `net/http` for the round tripper it is. It
  opens no socket and reads no file.

## Enforcement

- `architecture_test.go` parses every Go file of the module with `go/parser` and fails when a file breaks the rule of
  its package. It embeds the source, so it is a hermetic unit test that runs in `test:unit`. Its own fixtures plant
  each kind of violation and check that the rule catches it.
- `layout_test.go` pins the public packages `engine` and `engine/replay`. It fails when any other production package
  sits outside `internal/`, when a pinned package holds no production file, or when a folder or a package is named
  after a layer. Its fixtures plant each violation, and it runs in `test:unit`.
- `apps/retriever-cli/tests/architecture` checks the layering across the modules.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
