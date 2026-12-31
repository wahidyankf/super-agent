# Behaviour runner

Runs the Gherkin specs in [specs/behaviours](../../../../specs/behaviours/README.md) with godog v0.16.0, in strict mode,
so an undefined or pending step fails the run. Each level has its own entry point. Every scenario runs at the unit
level. The integration level runs every scenario except those tagged `@integration-exempt`, and the end-to-end level
runs every scenario except those tagged `@e2e-exempt`. Each run fails when it executes a different number of scenarios
from the corpus count for its level.

- Unit (`go test ./tests/behaviour/ -run TestUnitBehaviours`): every scenario. The CLI runs in process with no source,
  so nothing reaches a gateway, a stub, or the network.
- Integration (`go test -tags integration ./tests/behaviour/ -run TestIntegrationBehaviours`): every scenario that is
  not `@integration-exempt`. The real adapters run in process, wired the way the composition root wires them, against
  loopback stubs.
- End-to-end (`go test -tags e2e ./tests/behaviour/ -run TestE2EBehaviours`): every scenario that is not
  `@e2e-exempt`. The test builds the binary once from the module root and runs it as a process, with the scenario's
  environment only.

The bindings of each scenario (which suite file names it) and the exemptions are checked by
`./rhino behaviour coverage validate`, which the `test:behaviour:coverage` target runs.

All levels share one set of step definitions. Scenarios run one at a time, because the integration level changes the
working directory and the process environment.

## Isolation

- Every scenario has its own folder. Its home and configuration folders point inside that folder.
- A stub starts when a step names it. Its seam variables then point the command at the stub.
- Every other outbound request goes through a proxy variable that names a closed loopback port, so it is refused at
  once and never reaches a real host.

## Files

- `world_internal_test.go`: the state of one scenario and the three levels it runs at.
- `backend_internal_test.go`: where a level keeps a scenario; the in-memory backend and its export sink.
- `backend_disk_internal_test.go`: the disk backend and the built binary, tagged `integration || e2e`.
- `inprocess_wiring_internal_test.go`: the in-process wiring, mirrored from `internal/wiring`.
- `stubs_internal_test.go`: the stub lifecycle and the seam variables. It loads the synthetic Outline replies.
- `process_internal_test.go`: the `serve` and `mcp` sessions and the GraphQL request.
- `steps_cli_internal_test.go`, `steps_stub_internal_test.go`, `steps_process_internal_test.go`,
  `steps_connectors_internal_test.go`: the step definitions.
- `steps_plugin_internal_test.go`: the step definitions for the plugin catalog, plugin-file, and process-count steps.
- `plugin_fakes_internal_test.go`: the in-memory plugin files, fake process, and start error the unit level uses.
- `typed_values_internal_test.go`: the helper that reads a JSON value as a type, or as its zero value.
- `connector_fixtures_internal_test.go`: the example wiki spec and its variants, which the connector steps write into
  the scenario.
- `spec_runtime_internal_test.go`: how the in-process levels reach a spec source. The unit level answers from the replay
  stubs in memory, behind a network that refuses every call.
- `spec_loopback_integration_internal_test.go`: the integration level's spec source, the loopback stub of
  `tests/specstub`. It is tagged `integration`, so the unit and end-to-end builds never import the stub.
- `suite_internal_test.go`, `unit_suite_internal_test.go`, `integration_suite_internal_test.go`,
  `e2e_suite_internal_test.go`: the suite entry points.
- The stub servers come from [libs/go-retriever-testkit](../../../../libs/go-retriever-testkit/README.md). The synthetic
  Outline replies for the write and admin methods are in
  [synthetic/](../../../../libs/go-retriever-testkit/synthetic/README.md).
