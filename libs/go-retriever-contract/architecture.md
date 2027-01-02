# go-retriever-contract architecture

The contract is a library, so it uses ports and adapters without extra domain-driven design folders. It is the shared
kernel of the one bounded context of this repository, retrieval: every module builds on its types, and it builds on
none of them. It has no adapters of its own: the modules that use it implement its ports.

## Packages

| Package      | Role                | Holds                                                                           |
| ------------ | ------------------- | ------------------------------------------------------------------------------- |
| root         | shared-kernel model | value objects, the `Catalog` aggregate, the kind set, errors, `ContractVersion` |
| `operations` | operation catalogue | the rows of every operation, and `Bind`, which checks the arguments             |
| `ports`      | ports               | the interfaces the use cases depend on: gateways, credentials, files            |

## Dependency rule

```mermaid
flowchart TD
  accTitle: Contract library packages
  accDescr: The operations and ports packages depend on the root package, which holds the shared-kernel model.
  operations["operations"] --> root["root (contract)"]
  ports["ports"] --> root
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

- The module is pure. No package imports a file, process, network, or randomness package of the standard library,
  `path/filepath`, or `io/fs`, and none calls a clock function of `time`.
- The root depends on nothing else of the module. `operations` and `ports` depend on the root only.
- The module imports no other module of the repository.

## Enforcement

- `architecture_internal_test.go` parses every Go file of the module with `go/parser` and fails when a file breaks
  the rule of its package. It embeds the source, so it is a hermetic unit test that runs in `test:unit`. Its own
  fixtures plant each kind of violation and check that the rule catches it.
- `layout_internal_test.go` pins the public packages: the root, `operations`, and `ports`. It fails when any other
  production package sits outside `internal/`, when a pinned package holds no production file, or when a folder or a
  package is named after a layer. Its fixtures plant each violation, and it runs in `test:unit`.
- `apps/retriever-cli/tests/architecture` checks the layering across the modules.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
