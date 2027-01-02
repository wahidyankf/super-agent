# behaviour

The unit and integration bindings of the behaviour scenarios in
[specs/libs/go-retriever-runtime/behaviours](../../../specs/libs/go-retriever-runtime/behaviours/). They run with
[godog](https://github.com/cucumber/godog), which is the only binding mode. Each level has one suite test that runs the
feature files through the testkit's [suite runner](../../go-retriever-testkit/bddsuite/README.md), a fresh world for each
scenario, and step definitions for the sentences.

- [unit/](./unit/README.md) holds the hermetic suite. Every scenario runs here, through in-memory folders, fake
  variables, and injected file calls.
- [integration/](./integration/README.md) holds the suite that crosses the file boundary. It uses real temporary folders
  and real symbolic links. Scenarios whose rule is already proven in memory, or whose fault cannot be made on a real
  disk, carry a reasoned exemption instead.

There is no end-to-end folder. The runtime is built into the retriever binary; the application's end-to-end suite drives
it, and each scenario says so in its exemption.

## What a suite checks

- It is strict, so an undefined, pending, or ambiguous step fails the run.
- It counts the scenarios that godog ran, one for each Examples row, against the corpus. A scenario that godog leaves
  out fails the run.
- It fails when a step definition matches no step of the run.

The `@scenario` comments above each suite test are what RHINO's coverage check reads. A suite that is named whole is
listed under `policies.behaviour.whole-file` in [repo-config.yml](../../../repo-config.yml).
