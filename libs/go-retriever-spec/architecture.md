# go-retriever-spec architecture

The spec module is a library, so it uses ports and adapters without extra domain-driven design folders. It belongs to
the one bounded context of this repository, retrieval, and it is the language of a declarative connector inside it:
the model of a spec, its JSON Schema, the rules that refuse a bad spec, and the review of a good one. It takes bytes
and returns a model or findings, so it needs no port and holds no adapter. The app reads the spec file and the engine
turns a model into a gateway.

## Packages

| Package | Role          | Holds                                                                           |
| ------- | ------------- | ------------------------------------------------------------------------------- |
| root    | spec language | the model, the YAML reader, the JSON Schema check, the Go rules, and the review |

The `behaviour`, `schema`, `scripts`, and `testdata` folders hold the behaviour tests, the schema file, the coverage
exclusions, and the example spec. None of them is a Go package of the production code.

## Dependency rule

```mermaid
flowchart TD
  accTitle: Spec library dependencies
  accDescr: The spec package depends on the contract library, a YAML parser, and a JSON Schema validator.
  spec["spec (root)"] --> contract["libs/go-retriever-contract"]
  spec --> yaml["go.yaml.in/yaml/v3"]
  spec --> schema["santhosh-tekuri/jsonschema/v6"]
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

- The module is pure. No file imports a file, process, network, or randomness package of the standard library,
  `path/filepath`, or `io/fs`, and none calls a clock function of `time`. The schema and the example spec reach the
  code through `go:embed`, so no file is read at run time.
- The only module of the repository it imports is the contract, the shared kernel. It imports no engine, runtime,
  connector, or app package.
- Beyond the standard library, it imports the YAML library and the JSON Schema library alone. The JSON Schema library
  imports network and file packages itself, so the schema compiles with a loader that refuses every outside reference.

## Enforcement

- `architecture_test.go` parses every Go file of the module with `go/parser` and fails when a file breaks the rule
  of its package. It embeds the source, so it is a hermetic unit test that runs in `test:unit`. Its own fixtures
  plant each kind of violation and check that the rule catches it.
- `layout_test.go` pins the one public package, the module root. It fails when any other production package sits
  outside `internal/`, when the root holds no production file, or when a folder or a package is named after a layer.
  Its fixtures plant each violation, and it runs in `test:unit`.
- `apps/retriever-cli/tests/architecture` checks the layering across the modules.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
