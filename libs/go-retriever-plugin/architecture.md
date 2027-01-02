# go-retriever-plugin architecture

The plugin host is a library, so it uses ports and adapters without domain-driven design: the host logic depends on
small ports, each adapter implements one port, and one wiring file picks the production adapters. The domain types
come from `go-retriever-contract`, the shared kernel of the retrieval context.

## Layers

| Layer    | Where                                  | Holds                                                    |
| -------- | -------------------------------------- | -------------------------------------------------------- |
| Core     | root package `plugin`, but the wiring  | the call, pin check, framing, redaction, and gateway     |
| Ports    | `plugin.go`                            | `Files`, `Starter`, `Proc`, `Command`, the clock `After` |
| Adapters | `internal/osfiles`, `internal/process` | the real disk, and the plugin process group              |
| Wiring   | `defaults.go`                          | `Seams.withDefaults`: production in every unset seam     |

- The core imports the standard library and `go-retriever-contract` only. It does no file, process, or signal work of
  its own, and it reads no clock: every effect goes through `Seams`.
- `internal/osfiles` implements `Files`: the private folder, the copy with owner-only access, the SHA-256 of the copy,
  and the removal.
- `internal/process` builds the command that `Starter` runs: the plugin starts as the leader of its own process
  group, so the host can kill the plugin and every child it started.
- `defaults.go` is the only core file that names an adapter or `time.After`. A caller that passes a seam keeps it,
  which is how the unit tests run every path without a real file, process, or wait.

## Dependency direction

```mermaid
flowchart TD
  accTitle: Plugin library components
  accDescr: Wiring uses the core and two adapters that implement it. The core depends on the contract library.
  wiring["defaults.go (wiring)"] --> core["core: Call, Gateway"]
  wiring --> osfiles["internal/osfiles"]
  wiring --> process["internal/process"]
  core --> contract["go-retriever-contract"]
  osfiles -. implements .-> core
  process -. implements .-> core
  classDef default fill:#0173B2,stroke:#000000,color:#FFFFFF
```

The adapters import no other adapter and nothing of the core, and the core imports no adapter.

## Enforcement

- `architecture_test.go` parses every Go file of the module with `go/parser` and fails when a file breaks the rule of
  its layer: an effect package (`os`, `os/exec`, `syscall`, `net`, and the like) in the core, a reference to a
  clock function of `time` outside the wiring, an adapter that imports another adapter, or an import of a module
  the layer may not use. It embeds the source, so it is a hermetic unit test that runs in `test:unit`. Its own
  fixtures plant each kind of violation and check that the rule catches it.
- `layout_test.go` pins the one public package, the module root. It fails when any other production package sits
  outside `internal/`, when the root holds no production file, or when a folder or a package is named after a layer.
  Its fixtures plant each violation, and it runs in `test:unit`.
- `apps/retriever-cli/tests/architecture` checks the layering across the modules.
- Only the behaviour suites import the testkit, and only its `bddsuite` runner, which `depguard` lists for test files.
- The `lint` target runs the strict `.golangci.yml` of this module at zero findings, then NilAway over the module's
  packages with the `integration` and `e2e` tags.
- The `deps:audit` target runs govulncheck.
