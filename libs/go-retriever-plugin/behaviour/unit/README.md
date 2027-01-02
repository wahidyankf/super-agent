# unit

The hermetic unit suite of the plugin's behaviour scenarios. `TestUnitBehaviours` runs every scenario of the corpus,
several at once. The tests are in the external package `unit_test` and call the library's exported API through the
`Seams` of `plugin.Call`, which inject the file copies, the process start, and the clock.

No step reads a real file, starts a process, or waits on the clock. The files, processes, and timers are doubles from
[doubles_test.go](./doubles_test.go). godog itself reads the feature files.

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [world_test.go](./world_test.go): the state of one scenario, and the steps that several feature files share.
- [doubles_test.go](./doubles_test.go): the in-memory files, the fake command and its pipes, and the timers.
- [environment-and-secrets_test.go](./environment-and-secrets_test.go): the scrubbed environment and the credentials.
- [redaction_test.go](./redaction_test.go): the redaction of a secret in a reply and on the error output.
- [exchange-and-timeouts_test.go](./exchange-and-timeouts_test.go): the one-request exchange, the reply shapes, and
  the frame and error-output caps.
- [timeouts_test.go](./timeouts_test.go): the time limit, a cancelled caller, and the failures of the exchange.
- [gateway-mapping_test.go](./gateway-mapping_test.go): the mapping of collections, trees, and documents.
- [gateway-read-write_test.go](./gateway-read-write_test.go): the read and write requests and their records.
- [gateway-failures_test.go](./gateway-failures_test.go): the failures through the gateway, its identity, and its
  ports.
- [pinning-and-start_test.go](./pinning-and-start_test.go): the pin check, the copy, the start failures, and the kill.
- [real-process_test.go](./real-process_test.go): the rules a real process must meet, bound through the doubles.
