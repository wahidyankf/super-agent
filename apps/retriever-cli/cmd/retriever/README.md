# cmd/retriever

The `main` package of the `retriever` binary. It is as thin as it can be: `main.go` hands the arguments after the
program name to `wiring.Main`, and exits with the status that it returns. The composition root lives in
[internal/wiring](../../internal/wiring/README.md), and the real host calls live in
[internal/retrieval/adapters/outbound/host](../../internal/retrieval/adapters/outbound/host/README.md).

- `main_test.go` replaces the `exit` and `start` seams and checks that `main` passes the arguments and the status on.
- `main_integration_test.go` carries the `integration` build tag. It runs the test binary itself as a child process
  through the real `main`, and checks that `--version` exits 0.
