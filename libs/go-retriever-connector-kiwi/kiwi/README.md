# kiwi

The Kiwi TCMS source, a test-management server. It speaks JSON-RPC 2.0 over HTTPS. It reads products, documents, test
cases, and plans, and it writes only through the three methods on its closed write list.

Production files:

- `kiwi.go` holds the package entry point and the source type.
- `client.go` makes the JSON-RPC calls over HTTPS.
- `methods.go` maps each operation to its JSON-RPC method.
- `reader.go` implements the read operations.
- `writer.go` implements the write operations.
- `lookups.go` resolves names to IDs.
- `decode.go` decodes the replies.
- `markdown.go` renders a test case or a plan as Markdown.
- `ids.go` validates the IDs.
- `errors.go` maps a server error to a source error.
- `seam.go` holds the client of the test-only seam, built from the bytes of the CA file. The app's configuration adapter
  reads and checks the seam's variables, and the seam accepts a loopback host only.
- `seam_methods.go` holds the test-only exports that the behaviour bindings reach: the closed method list, the write
  list, the argument guard, and one call through the same path as the adapter's own calls.

Tests sit beside the code. `transport_integration_internal_test.go` and `seam_internal_test.go` carry the `integration`
build tag. `transport_integration_internal_test.go` runs the source against a stub server. `contract_internal_test.go`
checks the reply contract with the [source contract](../../go-retriever-testkit/sourcecontract/README.md) suite.
