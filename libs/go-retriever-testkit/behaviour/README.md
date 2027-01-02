# behaviour

The behaviour bindings of the go-retriever-testkit library. The [godog](https://github.com/cucumber/godog) runner of
[bddsuite](../bddsuite/README.md) runs each scenario of
[the feature corpus](../../../specs/libs/go-retriever-testkit/behaviours/) at the unit level under
[unit/](./unit/README.md). A scenario whose behaviour crosses a boundary of the machine also runs under
[integration/](./integration/README.md), where the command scenarios run the built test-only stub commands as processes.

The kit is a library: it ships no built program of its own, so it has no end-to-end level. Every scenario of its corpus
carries `@e2e-exempt`.

Each level is one suite test in its `suite_test.go`. That file carries the `@scenario` comment lines, which the
repository's behaviour coverage check reads. It filters out the scenarios that a `@<level>-exempt` tag leaves out, and
the run fails on an undefined, ambiguous, or pending step, and on a step definition that matches no step.

Each level has a `world_test.go`, which holds the state of one scenario. Every scenario gets a new one, so scenarios
run at once. The step definitions of one feature file live in the `*_test.go` file that takes the feature's name.
