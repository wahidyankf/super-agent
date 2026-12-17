---
title: retriever commands
description: The commands, options, and flags of the retriever command-line tool, as the binary prints them.
category: reference
tags:
  - reference
  - cli
  - retriever
---

# retriever commands

`retriever` is the sourcing command-line tool in `apps/retriever-cli`. It reads and, where a source allows it,
writes content of configured sources: Outline wikis, Kiwi test management, and Jira Cloud. This page lists the
commands. The binary prints the same facts with `retriever --help` and `retriever <command> --help`.

It is alpha. Breaking changes are allowed, and each one is listed in the [changelog](../../CHANGELOG.md).

## Synopsis

```text
retriever [global options] <command> [command options]
retriever help <command>
retriever --version
```

## Global options

- `-o, --output <format>`: `text` (default) or `json`. JSON prints one document with a `schemaVersion` field. The
  option is accepted before or after the command name.
- `--color <when>`: `auto` (default), `always`, or `never`. Output never contains escape sequences, so the value changes
  nothing today. No colour is emitted yet, so the `NO_COLOR` environment variable has no effect: a test checks that its
  set and empty values leave the output unchanged.
- `--dry-run`: plans a write and sends no request. It works in read-only mode and is refused by read commands. See [Changes and API tokens](#changes-and-api-tokens).
- `--catalog <path>`: the sources catalog file. See [configuration](./retriever-cli-configuration.md).
- `--env-file <path>`: the local env file that holds source keys. See [configuration](./retriever-cli-configuration.md).
- `--connectors-dir <path>`: the folder of connector specs. A loaded spec adds a command group named by its kind, such as
  `example-wiki docs list`. See [configuration](./retriever-cli-configuration.md) and
  [add a spec connector](../how-to/add-a-spec-connector.md).
- `--profile <name>`: the active profile (default: `RETRIEVER_PROFILE`). With a profiles folder one profile is
  required, and explicit paths are refused. See [configuration](./retriever-cli-configuration.md).
- `--values <file>`: reads the flags and the positional arguments of the command from one JSON object in `<file>`. A key is
  a flag name without its dashes, such as `"collection-id"`, and the key `args` holds the positional arguments as a list.
  A flag given on the command line and in the file is refused. So are an unknown key, a reserved key (`dry-run`, `output`,
  `env-file`, `catalog`, `values`, `confirm`, `help`, `profile`, `connectors-dir`, `color`, `version`), and a file over 1 MiB.
  The read stops one byte past 1 MiB, so a larger file is never held whole. A flag that takes a list accepts a JSON array,
  which is joined with commas, as well as comma-joined text.
- `-h, --help`: show help for the command it follows. Help wins over other options.

`--version` prints two lines, for example `retriever 0.4.2` and `ALPHA: expect breaking changes`.

`-v`, `-q`, and `--no-color` do not exist. Passing one is a usage error with exit status `2`.

## Text from standard input

A text flag of a write command, one that changes the source, takes `-` to read its value from standard input, such as
`--text -`. The input is read once, up to 1 MiB, and only one text flag of a command may read it. The input must be UTF-8
text with no NUL byte; other input is refused before any request. A `--values` file may also hold `-` for a text flag. An
input that is exactly `-` is refused, because the catalog refuses the text `-` as a value. Read commands never read
standard input, and MCP tools cannot read it.

## Command groups

- `sources`: lists the configured sources. `sources list` is the only subcommand.
- `document`: reads one document of any source kind. `document get` is the only subcommand.
- `outline`: Outline wiki commands. About 35 groups, such as `collections`, `documents`, and `export`.
- `kiwi`: Kiwi test-management commands: `export`, `products`, `documents`, `test-cases`, and `plans`.
- `jira`: Jira Cloud commands: `export`, `whoami`, `projects`, `issues`, and `comments`.
- `serve`: serves the read-only GraphQL API on the loopback address.
- `connector`: checks one connector spec file. `connector validate` runs the static checks, and `connector test`
  replays every example and prints the conformance report.
- `mcp`: serves the source catalog to a Model Context Protocol client over standard input and output.
- `help`: prints the help page of a command, such as `retriever help sources list`.

For the full list of `outline` groups and their subcommands, run `retriever outline --help` and then
`retriever outline <group> --help`. The list is generated from the operation catalog, so this page does not copy it.

## Connector conformance

`retriever connector validate <spec>` checks that the spec is valid and every operation carries an example. It prints
the validation report with the review a person reads before the engine runs the spec. `retriever connector test
<spec>` also replays every example through the engine, checks each mapped field against the expected fields, and
prints the full report with the CLI, MCP, and README texts derived from the spec. Secrets the spec declares never
reach the report: every occurrence reads `[REDACTED]`.

A passing run exits `0` with the report on standard output. A failing run exits `2` with the diagnostics on standard
error and nothing on standard output: a missing example names the operation, and an unproduced expected field names
the operation, the example, and the field. In JSON mode the passing run prints one versioned document, and a failure
prints the standard failure body. The suite also runs over every bundled spec, where the derived texts must equal the
stored texts byte for byte.

## Changes and API tokens

A command that changes a source runs the change that it names, unless read-only mode is on. With `RETRIEVER_READ_ONLY`
set to a value other than empty, `0`, or `false`, each change exits `2` with `retriever.<area>.read_only` before any
request is sent, and the MCP server offers no write tool. Reads still run. That includes `export`: it changes no
source, so read-only mode does not stop it, but it writes a Markdown file on this machine and replaces a file of the same
name. A wrapper that must not write local files has to refuse `export` itself.

A destructive command takes `--confirm <value>`, which must equal its target: the positional argument, or the
`--source` ID when the command takes no positional argument. A missing or different value exits `2` with
`retriever.<area>.confirm_required` or `retriever.<area>.confirm_mismatch`, before any request is sent. Read-only mode
is checked first. `--dry-run` plans a write and sends nothing, and it is accepted anywhere on the command line.

`retriever` does not check an access level. The API token of each source decides what that source allows, so give
each token only the rights that you want the tool to use. [Who guards
what](../explanation/who-guards-what.md) explains the split.

## Source selection

Commands that read a source accept `--source <id>` and, where the kind is not implied, `--kind <kind>`. The kind is
`outline`, `kiwi`, or `jira`. When more than one source of the kind exists, `--source` is required. Without it the
command fails with `retriever.<area>.ambiguous_source`.

## Commands in detail

### sources list

```text
retriever sources list [--kind <kind>] [--tag <tag[,tag...]>]
```

Lists the configured sources, sorted by source ID. `--kind` keeps one kind. `--tag` keeps the sources that have every
tag given, as a comma-separated list. In text mode the first line is the count, then one row per source. With a
profiles folder the count line names the active profile, such as `2 sources (profile: personal)`.
In JSON mode the
document is described in [JSON schemas](./retriever-cli-json-schemas.md).

### document get

```text
retriever document get <documentId> [--kind <kind>] [--source <id>]
```

Prints one document. In text mode it prints the Markdown body. In JSON mode it prints `schemaVersion`, `id`, `title`,
`url`, `markdown`, and `collectionId`. `--kind` defaults to `outline`.

### outline collections

```text
retriever outline collections [--source <id>]
```

Lists the collections of an Outline wiki.

### outline documents list

```text
retriever outline documents list [--collection-id <id>] [--backlink-document-id <uuid>] [--sort <field>] [--direction <asc|desc>] [--offset <n>] [--limit <n>] [--source <id>]
```

Lists one page of documents. Use `--offset` with the `next_offset` value that the previous page reported. `--backlink-document-id` lists the documents that link to the given document, by its UUID; a value that is not a UUID exits `2`. `--sort` takes `createdAt`, `updatedAt`, `publishedAt`, `index`, `title`, or `popularityScore`. `--direction` takes `asc` or `desc`. Filters by parent document, user, and status are not offered yet. Each JSON row carries `createdAt`, `updatedAt`, and `publishedAt`.

### outline documents create, update, and move

```text
retriever outline documents create --title <value> [--text <value>] [--publish <value>] [--full-width <value>] [--source <id>]
retriever outline documents update <documentId> [--title <value>] [--text <value>] [--full-width <value>] [--insights <value>] [--source <id>]
retriever outline documents move <documentId> [--parent-document-id <uuid>] [--source <id>]
```

`create` drafts the document unless `--publish true` is given. Some other Outline command-line tools publish by default, so this one differs from them. `--full-width` and `--insights` are sent only when given. `update` with no field to change exits `2` with `retriever.outline.missing_argument` and sends no request. `move` with an empty `--parent-document-id` moves the document to the top of its collection. A document cannot be its own parent: when the two IDs are equal, or the same UUID in another letter case, `move` exits `2` with `retriever.outline.same_document`, before any request. Other spellings of one document, such as a URL slug and its UUID, are not resolved locally; they reach Outline, which decides.

`comments create` takes the document as a full UUID. It does not accept a URL slug.

### outline documents search

```text
retriever outline documents search <query> [--offset <n>] [--limit <n>] [--source <id>]
```

Searches documents by title and text, one page at a time. `--limit` takes `1` to `100` and defaults to `25`. This is a
search command, so an empty result exits `1`. See [exit codes](./retriever-cli-exit-codes.md).

### outline export

```text
retriever outline export <documentId> --out <dir> [--source <id>]
```

Writes one Outline document as a Markdown file into the folder named by `--out`. The folder is created when it is
missing. The file is named by the document ID, `<documentId>.md`, with no title in the name. The file is plain Markdown
with no front matter. A file of the same name is always replaced: the write goes through a temporary file and a rename,
and no check for a collision runs. Text mode prints `Wrote <path>`. JSON mode prints `schemaVersion` and `location`.

### outline attachments get

```text
retriever outline attachments get <attachmentId> --out <path> [--source <id>]
```

Downloads one attachment of an Outline source to the file named by `--out`. The folder is created when it is missing.
An existing regular file at that path is replaced: the write goes through a temporary file and a rename. A download
larger than 25 MiB is refused. A redirect to another host is followed once, with no credential, under the rules of [ADR
006](../explanation/decisions/006-outline-attachments.md). A failed reply from that host exits `2` with the reason
`attachment_redirect_failed`. Read-only mode does not stop it, because it changes nothing in the wiki. A dry run is
refused. Text mode prints `Wrote <path>`. JSON mode prints `schemaVersion` and `location`. A wrapper that must not write local files has to refuse
`attachments get` itself, as it must for `export`.

### outline attachments upload

```text
retriever outline attachments upload <file> --document-id <uuid> [--name <name>] [--content-type <type>] --source <id>
```

Uploads one local file as an attachment of an Outline document. A file larger than 25 MiB is refused before any
request. The name defaults to the file's base name, and the type defaults to `application/octet-stream`; the type is
never guessed from the extension. Read-only mode refuses the upload. `--dry-run` checks the file with a stat and plans
the upload with no request. The command takes no `--confirm`. The file bytes go to the upload address that the create reply names, which may be a
storage host other than the source's own, such as a presigned upload target. The API key is sent only to the source's own
host. Text mode prints `changed: outline attachments upload`
and the attachment ID. JSON mode prints `schemaVersion` and `attachmentId`. See [ADR
006](../explanation/decisions/006-outline-attachments.md).

### kiwi export and jira export

```text
retriever kiwi export <documentId> --out <dir> [--source <id>]
retriever jira export <documentId> --out <dir> [--source <id>]
```

The same export as `outline export`, for a Kiwi or a Jira document.

### describe

```text
retriever describe
```

Prints every command of the tree: its path, its summary, its `effect` (`read`, `additive`, `update`, or `destructive`, or `none` for a command with no catalog row), whether it changes the source (`writes`; export writes local files and reports `false`), its positional arguments, and its flags with the placeholder, help, and whether each is required. With `-o json` it prints one document with `schemaVersion` and a `commands` list. The tree includes the commands of every loaded connector spec.

### serve

```text
retriever serve [--port <port>]
```

Serves the GraphQL API on `127.0.0.1` only. Port `0` (the default) picks a free port. The first line on standard output
names the address: `retriever serve listening on 127.0.0.1:<port>`. The API is read-only. It exposes the `sources`,
`collections`, `collectionTree`, and `document` queries and has no mutation. Introspection is off.

A request is checked in this order, and a refused request never reaches a source. The `Host` header must name a loopback
host with the served port. The method must be `POST`, and the content type must be JSON. A request that carries an
`Origin` header is refused, and the server sends no `Access-Control-` header. The body is capped at 1 MiB. A query over
the depth, complexity, or size limit is refused before any source is called. The served schema is described in
[the sourcing layer](../explanation/sourcing-layer.md).

`serve` stops on `SIGINT` or `SIGTERM` after a graceful shutdown. It exits `130` on `SIGINT` and `143` on `SIGTERM`, the
same statuses as `mcp`. It exits `0` when its server ends without a signal.

### mcp

```text
retriever mcp [--tools <resource,...>]
```

Runs one Model Context Protocol session over standard input and standard output. The session offers every tool of the
catalog, each with its read-only and destructive hints. `--tools` keeps the tools of the named resources, such as
`documents` or `comments`. The `list_sources` tool is always offered, and its answer names the active profile. A tool
call with a `profile` argument is an unknown argument: the run keeps the profile its process started with. The
`--max-access` flag was removed, and passing
it exits `2`. Standard output carries only the protocol. Each tool call writes
one log line to standard error. The session ends when the client closes its input (exit `0`), on `SIGINT` (exit `130`),
or on `SIGTERM` (exit `143`).

## Related

- [Exit codes](./retriever-cli-exit-codes.md) lists every status a command can return.
- [JSON schemas](./retriever-cli-json-schemas.md) lists the fields of each JSON document and the error codes.
- [Configuration](./retriever-cli-configuration.md) gives the precedence of the catalog and env-file paths.
- [Environment variables](./environment-variables.md) lists the variable names.
- [Catalog format](./retriever-cli-catalog-format.md) describes the sources file.
- [Migrating from Butler](./retriever-cli-migration-from-butler.md) maps the old commands and flags.
