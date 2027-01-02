# internal/retrieval/adapters/inbound/mcp

The Model Context Protocol server. It exposes the source use cases as tools. Standard output carries only the protocol,
and each tool call writes one log line to standard error. The tools are limited by `--tools`, and the `list_sources`
tool is always offered.

Source files:

- `mcp.go` runs one protocol session over standard input and standard output.
- `operation_tools.go` builds one tool for each operation row of the service's catalog, with its input schema and its
  handler. The catalog holds the built-in rows and the rows of each loaded connector spec whose `mcp` is on, so a spec
  adds its tools without a Go change. Its `ToolsJSON` renders the same tools as text, which the composition root passes
  to the command-line interface for `connector test`.
- `tools.go` defines the hand-written tools, such as `list_sources`, and binds each one to its use case.
- `fit.go` fits a result to the size that a client accepts.
- `page.go` pages a list result.

Test files:

- `tools_internal_test.go` and `profile_internal_test.go` test the tool set and the tool profile.
- `input_keys_internal_test.go` and `input_names_internal_test.go` test the input keys and names.
- `source_arg_internal_test.go` tests the source argument.
- `kind_sources_internal_test.go` and `kind_error_internal_test.go` test the source kinds and their errors.
- `identity_error_internal_test.go` and `public_errors_internal_test.go` test the identity errors and the public error
  texts.
- `fit_internal_test.go` and `fit_cap_internal_test.go` test the size fitting.
- `page_internal_test.go` tests the paging.
- `serve_internal_test.go` tests the server session.
- `stage_b_internal_test.go` and `stage_c4_internal_test.go` hold the tests of two groups of tools. Their names carry
  the group label.
- `fixtures_internal_test.go` holds the fixtures that the tests share. `typed_values_internal_test.go` and
  `panics_internal_test.go` hold the type-assertion and panic helpers of the tests.
- `spec_tools_internal_test.go` tests that the tool list comes from the service's composed catalog, so a spec row
  becomes a tool.
