# integration

The integration suite of the plugin's behaviour scenarios. Each test file has the `//go:build integration` tag and the
package `integration_test`. Run it with `go test -tags integration ./behaviour/integration/`.

`TestIntegrationBehaviours` runs every scenario that is not tagged `@integration-exempt`, one at a time. A scenario runs a
freshly written plugin copy, which a fork in a parallel scenario can hold open, and some run under short time limits.

The steps run real processes and real files. `TestMain` builds the fixture plugin from
[testdata/plugin-helper.go](../../testdata/plugin-helper.go) into a temporary folder and removes it afterwards. Other
steps write shell-script plugins into a temporary folder, and they wait on process IDs and marker files rather than on
fixed sleeps. No real file makes the wiring of a pipe fail on demand, so the three pipe rows of the start-failure
outline use the real disk and the real process command, and inject that one failure through the command seam.

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [support_test.go](./support_test.go): the fixture build, the real-disk `plugin.Files`, the credential double, the
  source builder, and the process-liveness checks.
- [world_test.go](./world_test.go): the state of one scenario, and the steps that several feature files share.
- [environment-and-secrets_test.go](./environment-and-secrets_test.go): the scrubbed environment of a real child, and
  the failures that start no child.
- [exchange-and-timeouts_test.go](./exchange-and-timeouts_test.go): real replies and real frame and error-output
  limits.
- [timeouts_test.go](./timeouts_test.go): the real time limit, cancellation, and the failures of the exchange.
- [gateway-mapping_test.go](./gateway-mapping_test.go): the read and write requests a real child receives.
- [gateway-failures_test.go](./gateway-failures_test.go): the failures a real child causes through each gateway method,
  and the identity it receives.
- [pinning-and-start_test.go](./pinning-and-start_test.go): the pin check on real bytes, the real copy, the start
  failures, and the kill of a real process group.
- [real-process_test.go](./real-process_test.go): the rules that only a real child can show.

A feature file with an integration exemption has its other scenarios named one by one above the suite test, because a
`*` there would also cover the exempt ones. Add the name of a new non-exempt scenario to that list.

The scenarios whose behaviour is a pure in-memory rule (the mapping of a reply shape, the redaction text, and the
default time limit) carry an `@integration-exempt` tag with their reason. Their proof is in [unit/](../unit/README.md).
