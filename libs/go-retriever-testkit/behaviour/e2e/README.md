# e2e

The end-to-end bindings of the go-retriever-testkit library. Each file here has the `e2e` build tag.
`TestEndToEndBehaviours` in `suite_test.go` runs every scenario of the command features that does not carry
`@e2e-exempt`. A scenario builds one of the test-only stub commands with `go build` into its own temporary directory,
runs it as a process, and checks its exit status, its standard output and error, and the files and TLS connections it
makes on the loopback address. A command that a scenario leaves running is stopped when the scenario ends.

Each step file covers one command feature of
[the feature corpus](../../../../specs/libs/go-retriever-testkit/behaviours/), and it takes the feature's name. Shared
steps and process helpers live in `commands_helpers_test.go`, and the helpers that send a request with a context and
close its reply live in `reply_helpers_test.go`.
