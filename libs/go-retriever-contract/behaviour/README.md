# behaviour

The behaviour suite of the scenarios in
[specs/libs/go-retriever-contract/behaviours](../../../specs/libs/go-retriever-contract/behaviours/). The scenarios run
with [godog](https://github.com/cucumber/godog), which is the only binding mode. One suite test runs the feature files,
with a fresh world for each scenario and step definitions for the sentences. Its `@scenario` comments are what RHINO's
coverage check reads, and it is listed under `policies.behaviour.whole-file` in
[repo-config.yml](../../../repo-config.yml).

- [unit/](./unit/README.md) holds the hermetic suite. Every scenario runs here.
- [integration/](./integration/README.md) holds the suite that crosses the machine boundary. This library has none, so
  each scenario carries a reasoned exemption instead.

There is no end-to-end folder. The library has no end-to-end boundary of its own; the application's end-to-end suite
drives it, and each scenario says so in its exemption.
