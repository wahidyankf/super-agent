# behaviour

The bindings of the `go-retriever-spec` [behaviour corpus](../../../specs/libs/go-retriever-spec/behaviours/README.md).
[godog](https://github.com/cucumber/godog) runs the feature files through the testkit's shared
[bddsuite](../../go-retriever-testkit/bddsuite/README.md) runner. It is the only binding mode: a suite test names the
feature files in `@scenario` comments, and no scenario has a Go test of its own. An undefined, pending, or ambiguous
step, a step definition that no scenario uses, or a run that differs from the corpus fails the suite.

- [unit/](./unit/README.md): the hermetic suite, which calls the exported API with bytes held in memory. It runs every
  scenario.

The module reads no file, process, or network at run time, so no scenario has an integration binding. Each scenario is
tagged `@integration-exempt` and `@e2e-exempt` in the corpus, with the reason.
