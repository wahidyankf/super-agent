# unit

The hermetic unit suite of the engine's behaviour scenarios. `TestUnitBehaviours` runs every scenario of the corpus,
several at once, each with its own state. The tests are in the external package `unit_test` and call the library's
exported API, with in-memory doubles for its seams: a fake clock, a scripted round tripper, a resolver and dialer
double, and fake credential and identity ports.

No step reads a real file, an environment variable, or the clock, opens a socket, or starts a process. godog itself
reads the feature files.

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [world_test.go](./world_test.go): the state of one scenario, and the steps that several feature files share.
- [bindings_support_test.go](./bindings_support_test.go): the spec builders and the doubles.

Each other `*_test.go` file holds the steps of one feature file of
[the feature corpus](../../../../specs/libs/go-retriever-engine/behaviours/), and it takes the feature's name.
