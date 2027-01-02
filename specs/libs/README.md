# Library Behaviour Specifications

This tree holds the behaviour corpus of each library under `libs/`. A library corpus describes what a caller of the
library observes through its exported API: what it returns, refuses, writes, or exits with. It does not describe an
internal function.

The app's behaviour corpus lives in [behaviours/](../behaviours/). Each library has its own folder here, and
each folder holds a `behaviours/` folder of feature files.

## Libraries

- [go-retriever-contract/](go-retriever-contract/): the plain types, the validators, and the operation catalog.
- [go-retriever-spec/](go-retriever-spec/): the connector spec reader, its validation rules, model, and review text.
- [go-retriever-engine/](go-retriever-engine/): the reads and writes of a validated connector spec over a guarded
  transport.
- [go-retriever-plugin/](go-retriever-plugin/): the pinned out-of-process plugin host and its gateway.
- [go-retriever-connector-kiwi/](go-retriever-connector-kiwi/): the Kiwi TCMS connector over JSON-RPC.
- [go-retriever-runtime/](go-retriever-runtime/): the use cases, the catalog loader, the env file reader, the config
  path rules, and the export sink.
- [go-retriever-testkit/](go-retriever-testkit/): the stub servers, the in-memory file tree, the shared source
  contract suite, and the behaviour suite runner that the test suites import.

## Conventions

- A scenario describes one behaviour, in a caller's words. A variant is a Scenario Outline with Examples.
- Each inventory ID appears as `# Behaviour: <ID>` directly above a scenario. The prefixes are `CON` for the contract,
  `RUN` for the runtime, `TK` for the testkit, `SPC` for the spec library, `ENG` for the engine, `PLG` for
  the plugin host, and `KIW` for the Kiwi connector.
- Library feature files carry no old-style level tags. Each library runs its corpus through godog suites under
  `libs/<name>/behaviour/`, one suite test for each level it binds, and a scenario carries an exemption tag only where a
  level has no reach.
- Values are synthetic. Hosts are `example.test` names, keys are `EXAMPLE_*` names, and emails use `example.test`.
