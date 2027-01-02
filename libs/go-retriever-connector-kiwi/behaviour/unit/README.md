# unit

The hermetic unit suite of the go-retriever-connector-kiwi library. `TestUnitBehaviours` in `suite_test.go` runs every
scenario of the corpus against the library's exported API, in the package `unit_test`. The doubles are in-memory: a
scripted round tripper, the testkit's in-process Kiwi stub, a fake clock, and fake credential ports. The test-only seam
of the library is reached through its exported `ClientFromPEM` function, which takes the base address and the bytes of
the CA file. No scenario here opens a socket, reads a real file, or reads a real environment variable.

- `world_test.go` holds the state of one scenario, its registration, and the steps that several features share.
- `support_test.go` holds the doubles and builders.
- Each other `*_test.go` file holds the steps of one feature file of [the feature
  corpus](../../../../specs/libs/go-retriever-connector-kiwi/behaviours/), and it takes the feature's name. A step that
  two features word alike is defined once.
