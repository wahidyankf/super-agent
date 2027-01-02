# behaviour

The behaviour suite of the scenarios in
[specs/libs/go-retriever-engine/behaviours](../../../specs/libs/go-retriever-engine/behaviours/). The scenarios run with
[godog](https://github.com/cucumber/godog), which is the only binding mode. Each level has one suite test that runs the
feature files through the testkit's [suite runner](../../go-retriever-testkit/bddsuite/README.md), with a fresh world
for each scenario and step definitions for the sentences.

- [unit/](./unit/README.md) holds the hermetic suite. Every scenario runs here.
- [integration/](./integration/README.md) holds the suite that crosses the machine boundary through loopback. Scenarios
  whose behaviour needs no such boundary carry a reasoned exemption instead.

There is no end-to-end folder. The library has no end-to-end boundary of its own; the application's end-to-end suite
drives it, and each scenario says so in its exemption.

## What a suite checks

- It is strict, so an undefined, pending, or ambiguous step fails the run.
- It counts the scenarios that godog ran, one for each Examples row, against the corpus. A scenario that godog leaves
  out fails the run.
- It fails when a step definition matches no step of the run.

The `@scenario` comments above each suite test are what RHINO's coverage check reads. Both suites are listed under
`policies.behaviour.whole-file` in [repo-config.yml](../../../repo-config.yml).
