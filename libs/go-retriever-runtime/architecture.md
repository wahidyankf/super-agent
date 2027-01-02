# go-retriever-runtime architecture

The runtime is a library, so it uses ports and adapters without extra domain-driven design folders. It belongs to the
one bounded context of this repository, retrieval: it holds the use cases of that context and the outbound adapters
that load its configuration. The use cases depend on the ports of the contract, the shared kernel, and the catalog,
env file, and export adapters each implement one of those ports. The app's composition root wires the adapters to the
real file system and environment.

## Packages

| Package         | Role                 | Holds                                                                     |
| --------------- | -------------------- | ------------------------------------------------------------------------- |
| `sources`       | use cases            | the source use cases: list, read, write, export, and the operation list   |
| `registry`      | gateway registry     | the `ports.GatewayResolver` that builds one gateway for each source       |
| `configpaths`   | path decisions       | the rules that pick the catalog, env file, connectors folder, and profile |
| `catalog`       | catalog file adapter | the `ports.CatalogLoader` that reads and checks the sources catalog       |
| `envfile`       | env file adapter     | the `ports.Credentials` and `ports.Identities` over a local env file      |
| `markdownfiles` | export sink adapter  | the `ports.ExportSink` that writes one Markdown file atomically           |
| `specfolder`    | spec folder adapter  | the reader of the connector spec files of one folder, with their digests  |

The `behaviour` and `scripts` folders hold the behaviour tests and the coverage exclusions. Neither is a Go package
of the production code.

## Dependency rule

```mermaid
flowchart TD
  accTitle: Runtime library components
  accDescr: Use cases, registry, and adapters depend on the contract library. The catalog also uses a YAML parser.
  sources["sources (use cases)"] --> contract["libs/go-retriever-contract"]
  registry["registry"] --> contract
  catalog["catalog (adapter)"] --> contract
  catalog --> yaml["go.yaml.in/yaml/v3"]
  envfile["envfile (adapter)"] --> contract
  markdownfiles["markdownfiles (adapter)"] --> contract
  configpaths["configpaths"]
  specfolder["specfolder (adapter)"]
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

- No package imports another package of the module. The app joins them in its composition root.
- `sources` and `registry` are pure: they import no file, process, network, or randomness package of the standard
  library, nor `path/filepath` or `io/fs`, and they call no clock function of `time`.
- `configpaths` is string logic over `path/filepath`. It reads the environment, the working directory, and the
  folders only through the functions its caller passes in.
- `catalog`, `envfile`, and `specfolder` read through the `io/fs` file system they are given, so none of them
  opens a disk path itself. `markdownfiles` writes through the folder calls and the temporary-file function it is
  given; it imports `os` only for the file mode type.
- The only module of the repository the runtime imports is the contract. It imports no engine, connector, spec, or
  app package.

## Enforcement

- `architecture_test.go` parses every Go file of the module with `go/parser` and fails when a file breaks the rule
  of its package. It embeds the source, so it is a hermetic unit test that runs in `test:unit`. Its own fixtures
  plant each kind of violation and check that the rule catches it.
- `layout_test.go` pins the public packages `catalog`, `configpaths`, `envfile`, `markdownfiles`, `registry`,
  `sources`, and `specfolder`. It fails when any other production package sits outside `internal/`, when a pinned
  package holds no production file, or when a folder or a package is named after a layer. Its fixtures plant each
  violation, and it runs in `test:unit`.
- `apps/retriever-cli/tests/architecture` checks the layering across the modules.
- Only the behaviour suites import the testkit, and only its `bddsuite` runner, which `depguard` lists for test files.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
