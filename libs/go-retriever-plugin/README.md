# go-retriever-plugin

The pinned plugin host of ADR 001. It starts one out-of-process connector plugin per call and speaks JSON-RPC 2.0
with it over the plugin's standard input and output. A plugin is the only path on which code runs (boundary B4), so
the host holds it tightly: the pin, the scrubbed environment, the time limit, the frame cap, and the redaction.

- Module path: `github.com/wahidyankf/super-agent/libs/go-retriever-plugin`.
- Nx project `go-retriever-plugin`, with the tags `type:plugin`, `lang:go`, and `domain:retriever`.

## Packages

The module is laid out as ports and adapters; see [architecture](./architecture.md).

- The root package `plugin` holds the host: `plugin.go` (the call, the pin check, the framing, the redaction, and
  the ports), `gateway.go` (the source ports over the call), and `defaults.go` (the wiring of the production
  adapters).
- `internal/osfiles` and `internal/process` are the adapters: the real disk, and the plugin process as a
  process-group leader. See [the adapters](./internal/README.md).

## Public surface

- `Call(ctx, cfg, method, params, seams)` runs one JSON-RPC call against the pinned plugin: it copies the file into
  a fresh private folder, hashes the copy, runs the copy only when the hash equals the pin, sends one request with
  id 1, and reads one reply under the time limit. The folder is removed on every path.
- `Gateway` serves one plugin source through `Call`: it implements `SourceGateway`, `SourceReader`, and
  `SourceWriter`, so the runtime sees one shape for engine and plugin kinds.
- `PinMismatchError` (`retriever.connector.plugin_pin_mismatch`), `ProtocolError`
  (`retriever.connector.plugin_protocol`), `StartError` (`retriever.connector.plugin_start_failed`), and
  `TimeoutError` (which unwraps to `contract.ErrTimedOut`, so the CLI exits `124`).

## Tests

- `plugin_internal_test.go` drives every path with fakes: no real file, process, or wait is touched.
- `plugin_integration_internal_test.go` runs real plugins: an env-printing plugin proves the scrubbed environment, and a
  silent plugin proves the kill and the timeout. It carries the `integration` tag.
- `gateway_internal_test.go` maps every reply shape with fakes; `plugin_integration_internal_test.go` also serves a
  source through a real plugin.
- `architecture_test.go` checks the dependency rule of every package; the adapters have their own unit tests.
- `behaviour/` runs every scenario of [the plugin specs](../../specs/libs/go-retriever-plugin/behaviours/) with godog,
  through the testkit's [suite runner](../go-retriever-testkit/bddsuite/README.md):
  `unit/` with injected seams, and `integration/` with real child processes and files. See
  [behaviour](./behaviour/README.md).
