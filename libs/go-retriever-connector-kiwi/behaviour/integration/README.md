# integration

The integration suite of the go-retriever-connector-kiwi library. Each file here has the `integration` build tag.
`TestIntegrationBehaviours` in `suite_test.go` runs every scenario that is not tagged `@integration-exempt`. A
scenario runs the testkit's Kiwi stub behind a real TLS listener on the loopback address. The certificate names the
endpoint host and the loopback address, so the adapter's TLS name check runs against a real handshake. A scenario that
reads a CA file writes it into a temporary directory of its own. No step needs a real secret, and none reaches a host
outside the machine.

- `world_test.go` holds the state of one scenario, its registration, and the steps that several features share. The
  servers and files of a scenario are closed when it ends.
- `support_test.go` holds the server, certificate, and handler-wrapper helpers.
- Each other `*_test.go` file holds the steps of one feature file of
  [the feature corpus](../../../../specs/libs/go-retriever-connector-kiwi/behaviours/), and it takes the feature's name.
  `documents-and-text.feature` and `identifiers.feature` are exempt whole, so they have no file here.
