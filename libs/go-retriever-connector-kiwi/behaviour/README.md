# behaviour

The behaviour suites of the go-retriever-connector-kiwi library. Each one is a
[godog](https://github.com/cucumber/godog) run of
[the feature corpus](../../../specs/libs/go-retriever-connector-kiwi/behaviours/) through
[bddsuite](../../go-retriever-testkit/bddsuite/README.md). Every scenario runs at the unit level under
[unit/](./unit/README.md). A scenario whose behaviour crosses the wire or touches a file also runs under
[integration/](./integration/README.md). A scenario that does not run there carries an `@integration-exempt` tag that
gives its reason. Every scenario carries an `@e2e-exempt` tag, because the library has no process of its own.

Steps are strict. An undefined, pending, or ambiguous step fails the run, and so does a step definition that matches no
step, or a run that does not execute exactly the scenarios of its level. Each scenario, and each Examples row, gets a
fresh world.

The suite test of each level, `suite_test.go`, names its scenarios in `@scenario` comment lines, which the
repository's behaviour coverage check reads. A new scenario needs step definitions. At the integration level, a new
scenario in a feature file that holds an exempt scenario also needs its own comment line.
