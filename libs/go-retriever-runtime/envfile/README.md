# envfile

Supplies source keys and account e-mails. A value comes from the process environment first, and then from the local env
file. An empty value counts as missing. A value is never printed.

- `dotenv.go` parses the `KEY=VALUE` format: comments, an optional `export` prefix, quotes, and the last value of a
  repeated key.
- `credentials.go` looks up a key by its variable name. The composition root passes the file system of the env file's
  folder.
- `new_internal_test.go`, `dotenv_internal_test.go`, `outline_ref_internal_test.go`, and `faults_internal_test.go` run
  without a build tag.
- `credentials_internal_test.go`, `identity_internal_test.go`, and `helpers_internal_test.go` carry the `integration`
  build tag. So does `openfile_integration_internal_test.go`, which opens a real file.
