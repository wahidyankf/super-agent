# unit

The hermetic unit suite of the library's behaviour scenarios. `TestUnitBehaviours` runs every scenario of the corpus
with godog, several at once, and each Examples row runs as a scenario of its own. The tests are in the external package
`unit_test` and call only the library's exported API.

No step reads a file, a clock, an environment variable, a process, the network, or a random source. The values come from
the sentences of the scenario, and the errors come from the library's own constructors and validators. godog itself
reads the feature files.

The library may not import the testkit, tests included, so this package has its own small suite runner. A run fails
when:

- a step is undefined, pending, or ambiguous, or a step or scenario fails;
- godog did not run exactly the scenarios that the corpus holds;
- a step definition matches no step of the run; or
- the corpus holds no scenario, or does not parse.

## Files

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [runner_test.go](./runner_test.go): the suite runner and its rules.
- [runner-guards_test.go](./runner-guards_test.go): the proof of the rules, over feature files held in memory. It has
  no pending step, because the module's placeholder check bans one in every test file; strict mode refuses it.
- [world_test.go](./world_test.go): the state of one scenario, and the steps that several feature files share.
- [support_test.go](./support_test.go): the helpers that build the sources that the scenarios name.
- [arguments-and-binding_test.go](./arguments-and-binding_test.go): binding the arguments of one call to one row.
- [contract-version_test.go](./contract-version_test.go): the version constant of the contract.
- [endpoints_test.go](./endpoints_test.go): source endpoints, which are HTTPS host names only.
- [identifiers_test.go](./identifiers_test.go): collection, document, source, UUID, and share IDs.
- [tags_test.go](./tags_test.go): tags and tag sets, from `identifiers.feature`.
- [identity-and-credentials_test.go](./identity-and-credentials_test.go): identity and credential variable names, and
  redacted key and address values.
- [operation-catalog_test.go](./operation-catalog_test.go): operation rows, kinds, closed lists, effects, and resources.
- [plugin-pins_test.go](./plugin-pins_test.go): plugin references and their SHA-256 pins.
- [public-errors_test.go](./public-errors_test.go): which error texts a presenter may show.
- [records-and-pages_test.go](./records-and-pages_test.go): bound arguments, result records, and pages.
- [source-kinds_test.go](./source-kinds_test.go): source kinds, kind sets, and kind-specific error texts.
- [sources-and-catalog_test.go](./sources-and-catalog_test.go): catalog construction, lookup, filters, and selection.
- [text-values_test.go](./text-values_test.go): the value checks for text, numbers, times, and lists.
