# integration

The integration bindings of the go-retriever-testkit library. Each file here has the `integration` build tag.
`TestIntegrationBehaviours` in `suite_test.go` runs every scenario that does not carry `@integration-exempt`, and
names each one in an `@scenario` comment. A scenario here crosses a boundary of the machine only through loopback: a TLS
server on the loopback address, a real connection that a client opens to it, or a file that a step writes under the
scenario's own temporary directory. No step here needs a real secret, and none reaches a host outside the machine.

Each step file covers the boundary scenarios of one feature file of
[the feature corpus](../../../../specs/libs/go-retriever-testkit/behaviours/), and it takes the feature's name. Shared
steps and helpers for running a command in process live in `commands_helpers_test.go`, and the helpers that send a
request with a context and close its reply live in `reply_helpers_test.go`.
