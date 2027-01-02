# integration

The integration suite of the engine's behaviour scenarios. Each file here has the `integration` build tag and crosses a
boundary of the machine only through loopback: a loopback server, a real socket that a test opens on the loopback
address, or a refused dial. No test here needs a real secret, and none reaches a source outside the machine.

`TestIntegrationBehaviours` runs every scenario that is not tagged `@integration-exempt`, several at once. Each scenario
has its own state and closes its own servers when it ends.

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [world_test.go](./world_test.go): the state of one scenario, and the steps that several feature files share.
- [bindings_support_test.go](./bindings_support_test.go): the loopback servers, the spec builders, and the doubles.

Each other `*_test.go` file holds the steps of one feature file of
[the feature corpus](../../../../specs/libs/go-retriever-engine/behaviours/), and it takes the feature's name.
