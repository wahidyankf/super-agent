# unit

The hermetic unit bindings of the go-retriever-connector-kiwi library. Each test is an external test of the library's
exported API, in the package `unit_test`. The doubles are in-memory: a scripted round tripper, the testkit's
in-process Kiwi stub, a fake clock, and fake credential ports. The test-only seam of the library is reached through
its exported `ClientFromPEM` function, which takes the base address and the bytes of the CA file. No test here opens a
socket, reads a real file, or reads a real environment variable.

Each `*_test.go` file covers one feature file of [the feature
corpus](../../../../specs/libs/go-retriever-connector-kiwi/behaviours/), and it takes the feature's name. The
identifiers file also binds one writes scenario, because both features name the same refusal. Shared doubles and
builders live in `support_test.go`.
