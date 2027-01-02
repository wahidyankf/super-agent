# go-retriever-testkit architecture

The test kit is a test-support library of the one bounded context of this repository, retrieval. Only tests import it.
It is a library and not a product: its stub command mains are test tools that no release ships. So it keeps no
end-to-end suite, and its integration suite runs the built stub commands as processes on the loopback address.
It does not use domain-driven design folders, because it holds no domain: each package is a test double, a shared
check, or a test runner. The stubs are fake servers that stand in for the outbound adapters' upstream systems, and the source contract
suite is the one behaviour check that every gateway adapter of the contract, the shared kernel, must pass.

## Packages

| Package              | Role                   | Holds                                                          |
| -------------------- | ---------------------- | -------------------------------------------------------------- |
| `jirastub`           | Jira fake server       | the REST routes, the faults, the request log, and loopback TLS |
| `kiwistub`           | Kiwi fake server       | the JSON-RPC methods, the faults, the request log, and TLS     |
| `outlinestub`        | Outline fake server    | the replay fixtures, the faults, the request log, and TLS      |
| `memfs`              | in-memory file tree    | a file system double that reaches no disk                      |
| `synthetic`          | embedded fixtures      | the synthetic Outline replies of the behaviour harness         |
| `sourcecontract`     | shared contract suite  | the gateway checks, the standard dataset, and a fake gateway   |
| `bddsuite`           | behaviour suite runner | the strict godog run, its scenario count, and its step use     |
| `internal/stubcmd/*` | stub composition roots | the flags, the host seams, and the run of one stub             |
| `internal/*stubcmd`  | stub mains             | the `main` that runs one stub command as a process             |

The `behaviour`, `scripts`, and `outlinestub/testdata` folders hold the behaviour tests, the coverage exclusions,
and the replay fixtures. None of them is a Go package of the production code.

The six stub command packages sit under [internal/](./internal/README.md), because only the testkit uses them. The other
packages are the public API that the tests of other modules import.

## Dependency rule

```mermaid
flowchart TD
  accTitle: Testkit library components
  accDescr: Stub mains run three stubs. One suite uses the contract, another godog. File systems use io/fs.
  mains["internal/*stubcmd mains"] --> commands["internal/stubcmd/<br/>jira, kiwi, outline"]
  commands --> stubs["jirastub, kiwistub, outlinestub"]
  suite["sourcecontract"] --> contract["libs/go-retriever-contract"]
  runner["bddsuite"] --> godog["godog"]
  memfs["memfs"] --> iofs["io/fs"]
  synthetic["synthetic"] --> iofs
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

- Each stub stands alone: it imports no other stub, no stub command, and no other module of the repository. A stub may
  use the network packages a TLS server needs and may name the real clock, because it is the outermost layer of a
  test. The Kiwi and Outline stubs may also write their CA file; the Jira stub reaches no file.
- Each stub command package is the composition root of one stub binary. It imports only its own stub, and the process
  packages it needs: `os`, `os/signal`, `syscall`, `io/fs`, and the network packages of its stub.
- Each main package imports only its own stub command package and `os`.
- `memfs` and `synthetic` use `io/fs` alone. They reach no disk, network, process, or clock.
- `sourcecontract` imports the contract alone, with no effect package and no real clock.
- `bddsuite` imports the standard library and godog alone, and it is the one package that imports godog. It reads no
  clock, and godog reads the feature files for it.
- No package of the module starts a process or imports a package of another module apart from the contract. Only the
  Kiwi stub command reads the environment, for the variable that holds its fixture key.

## Enforcement

- `architecture_test.go` parses every Go file of the module with `go/parser` and fails when a file breaks the rule of
  its package. It embeds the source, so it is a hermetic unit test that runs in `test:unit`. Its own fixtures plant
  each kind of violation and check that the rule catches it.
- `layout_test.go` pins the public packages `bddsuite`, `jirastub`, `kiwistub`, `memfs`, `outlinestub`,
  `sourcecontract`, and `synthetic`. It fails when any other production package sits outside `internal/`, when a
  pinned package holds no production file, or when a folder or a package is named after a layer. Its fixtures plant
  each violation, and it runs in `test:unit`.
- `apps/retriever-cli/tests/architecture` checks the layering across the modules.
- The `depguard` rules of `.golangci.yml` hold the third-party imports: godog in `bddsuite` alone.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
