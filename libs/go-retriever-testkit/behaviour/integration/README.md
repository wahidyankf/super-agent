# integration

The integration bindings of the go-retriever-testkit library. Each file here has the `integration` build tag.
`TestIntegrationBehaviours` in `suite_test.go` runs every scenario that does not carry `@integration-exempt`, and
names each one in an `@scenario` comment. A scenario here crosses a boundary of the machine only through loopback: a TLS
server on the loopback address, a real connection that a client opens to it, a stub command that runs as a child
process, or a file that a step writes under the scenario's own temporary directory. No step here needs a real secret,
and none reaches a host outside the machine.

A command scenario builds one of the test-only stub commands with `go build` into its own temporary directory, runs it
as a process, and checks its exit status, its standard output and error, and the files and TLS connections it makes. A
command that a scenario leaves running is stopped when the scenario ends.

Each step file covers the boundary scenarios of one feature file of
[the feature corpus](../../../../specs/libs/go-retriever-testkit/behaviours/), and it takes the feature's name. Shared
steps and process helpers live in `commands_helpers_test.go`, the helpers that send a request with a context and close
its reply live in `reply_helpers_test.go`, and the checked type assertion and error text helpers live in
`assert_helpers_test.go`.
