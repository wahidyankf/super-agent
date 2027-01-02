# unit

The hermetic unit bindings of the go-retriever-testkit library. `TestUnitBehaviours` in `suite_test.go` runs every
scenario that does not carry `@unit-exempt`. The steps are external tests of the library's exported API. They use the
library's own in-memory seams: an in-memory file tree, in-process round trippers of the stubs, a fixed clock, and a
fixed entropy source for the stub certificates. No step here reads a file, an environment variable, the real clock, a
socket, or a process. The suite runner itself reads the feature files.

Each step file covers one feature file of [the feature
corpus](../../../../specs/libs/go-retriever-testkit/behaviours/), and it takes the feature's name. The command features
run the logic of the command packages under [internal/stubcmd/](../../internal/stubcmd/README.md) with fake hosts. A fake host replaces
the files, the clock, the TLS server, and the stop signal, so a command scenario opens no socket and runs no TLS. Steps
that several command features share live in `commands_helpers_test.go`, and the checked type assertion and error text
helpers live in `assert_helpers_test.go`.
