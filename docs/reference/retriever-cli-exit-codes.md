---
title: retriever exit codes
description: Every exit status that the retriever tool returns, what it means, and which commands return it.
category: reference
tags:
  - reference
  - cli
  - retriever
  - exit-status
---

# retriever exit codes

Exit statuses are a contract. A script or a harness may branch on them, so the set is closed. A new failure gets a new
error code in the [JSON error body](./retriever-cli-json-schemas.md), never a new number. Every command's `--help` page
lists the statuses it can return.

## The statuses

- `0`: the command completed, and the result is affirmative. A retry is not needed.
- `1`: a search completed and matched nothing. The empty result is still printed. This is not a failure.
- `2`: the command did not complete. The cause is a usage mistake, a configuration error, a failed request, or an
  internal failure. Retry only after a fix.
- `124`: a bounded wait elapsed before the command finished, such as a rate limit or a timeout. A retry is allowed.
- `125`: the environment refused before the command started. The cause is a loopback port that another process holds, or
  a path that the environment cannot name. Retry only after a change.
- `128+N`: the process was ended by signal `N`. `130` is an interrupt, and `143` is `SIGTERM`. Whether to retry depends
  on the caller.

The CLI returns `0`, `1`, `2`, `124`, `125`, and `141` from its own logic. It returns `130` and `143` only from
[`retriever mcp`](./retriever-cli-commands.md#mcp) and [`retriever serve`](./retriever-cli-commands.md), which report an
interrupt and `SIGTERM` as explicit statuses. Any other signal that ends the process shows up as `128+N` in the shell.

## Which commands return which statuses

- **Every command** can return `0`, `2`, `124`, and `125`.
- **Search reads** also return `1` when the result is empty. Today these are `outline documents search` and
  `outline documents search-titles`. Their help pages say so. An empty result is printed on standard output before the
  status is set, so a caller can read it.
- **`retriever mcp`** returns `0` when the client closes its input, `2` for a usage or setup error, `130` on an
  interrupt, and `143` on `SIGTERM`.
- **`outline attachments get` and `upload`** add refusals with reasons, listed in the JSON schemas page. They add no
  status of their own: each uses the statuses of the table above.
- **`retriever serve`** returns `0` when its server ends without a signal, `130` on an interrupt, `143` on `SIGTERM`,
  and `125` when the loopback port cannot be bound. Its help page lists `0`, `2`, `124`, `125`, `130`, and `143`.

The CLI starts a child process only for a plugin source, and a failed start exits `2`, never `126` or `127`: the
child's own statuses never surface. A plugin whose bytes differ from its pin fails with
`retriever.connector.plugin_pin_mismatch`, a refused reply fails with `retriever.connector.plugin_protocol`, and a
plugin that never answers is killed at the limit and exits `124`.

## Usage and configuration errors

Every usage mistake exits `2`. The connector specs add three configuration failures, each with exit status `2`. A spec
file that is refused stops the sources commands with `retriever.connector.spec_invalid`, which names the file and the
field, never a value. A catalog pin that does not match its spec file fails with
`retriever.connector.spec_pin_mismatch`, and no request goes out. An explicit `--connectors-dir` that does not exist or
cannot be read fails with `retriever.connector.folder_unavailable`. A missing default connectors folder is not an error.
With a profiles folder and no selected profile, every source command exits `2` with
`retriever.usage.profile_required` and reads no catalog; a refused profile selection exits `2` with
`retriever.usage.profile_invalid`. Both keep standard output empty.
`connector validate <spec>` and `connector test <spec>` check one spec file: an unreadable or oversized file fails
with `retriever.connector.spec_unreadable`, a refused spec with `retriever.connector.spec_invalid`, and a failed
replay with `retriever.connector.test_failed`. A source with a `plugin` block is served by its pinned plugin: a
plugin whose bytes differ from the pin fails with `retriever.connector.plugin_pin_mismatch`, a refused reply fails
with `retriever.connector.plugin_protocol`, and a failed start fails with
`retriever.connector.plugin_start_failed`. Every connector and plugin failure exits `2` with its diagnostics on
standard error and nothing on standard output.
See [add a spec connector](../how-to/add-a-spec-connector.md). This includes an unknown option, a missing argument, a bad `--output` or `--color` value,
an unknown source kind, a port outside `0` to `65535`, and a catalog that does not load. The message goes to standard
error, and standard output stays empty. A missing catalog is the same case. It exits `2` and names the three ways to
point at a catalog.

A change that read-only mode refuses exits `2` with `retriever.<area>.read_only`, before any request is sent. The
variable is described in [environment variables](./environment-variables.md).

A destructive command with no `--confirm`, or with a `--confirm` that is not its target, exits `2` with
`retriever.<area>.confirm_required` or `retriever.<area>.confirm_mismatch`, before any request is sent. Its text names no
value. Read-only mode is checked first.

## Panics

An internal panic exits `2` through a top-level handler. The handler prints no stack trace. In JSON mode it writes a
failure body with the code `retriever.panic`. In text mode it writes one line that ends with `(retriever.panic)`.

## Signals and closed pipes

`serve` and `mcp` both catch `SIGINT` and `SIGTERM`, shut down, and report them as `130` and `143`. A write to standard
output or standard error that meets a closed reader ends the command with `141`. The built binary ends by `SIGPIPE`,
which the shell reports as `141`, and the in-process form returns `141` itself. The unit, integration, and end-to-end
suites check that path.

## Supported platforms

retriever supports macOS and Linux. Windows is not supported, and no Windows build is tested or released. The exit
statuses `128+N` and the POSIX signals `SIGINT`, `SIGTERM`, and `SIGPIPE` are part of this contract. Windows does not
provide that signal and status behaviour. The end-to-end and conformance tests run on macOS and Linux only. See
[test gates](./retriever-cli-test-gates.md).

## Related

- [Commands](./retriever-cli-commands.md) lists the commands and their flags.
- [JSON schemas](./retriever-cli-json-schemas.md) lists the error body and its codes.
- [Migrating from Butler](./retriever-cli-migration-from-butler.md) maps the old exit codes to the new ones.
