---
title: Environment variables
description: The environment variable names super-agent reads or plans to read. Names only; no page holds a value.
category: reference
tags:
  - reference
  - environment
  - secrets
---

# Environment variables

This page lists variable names only. Values never belong in a tracked file.

## Where values go

- `.env.example` is tracked. It declares every name the program reads, and every value in it is empty.
- `.env.local` holds real values on your machine. Git ignores it. Copy `.env.example` to `.env.local` before you
  fill in values.
- Any other `.env*` file is refused from staging by the `env-validate` gate.

## Command-line tool variables

The `retriever` command-line tool reads these variables. Each one is optional.

- `RETRIEVER_CATALOG`: the path of the sources catalog. It is used when `--catalog` is not given.
- `RETRIEVER_ENV_FILE`: the path of the env file that holds source keys. It is used when `--env-file` is not given.
- `RETRIEVER_PROFILE`: the active profile. It is used when `--profile` is not given, and the flag wins over it. With
  a profiles folder one of the two is required.
- `RETRIEVER_READ_ONLY`: turns on read-only mode when it is set to any value other than empty, `0`, or `false`, in any
  letter case. Each change is then refused before any request, with exit status `2` and the code
  `retriever.<area>.read_only`. Reads are not affected, and the MCP server offers no write tool. Only the process
  environment sets it. A line in the env file has no effect.
- `XDG_CONFIG_HOME`: the base folder for the user configuration. The tool reads `retriever/` inside it. When it is unset
  or empty, the tool reads `~/.config/retriever`.
- `HOME`: the home folder. The tool reads it only when `XDG_CONFIG_HOME` is unset or empty, to find
  `~/.config/retriever`.

The tool reads no variable named `NO_COLOR`. Its output has no colour, so it has nothing to switch off.

### Source keys

A source's key variable is named by the catalog, in the `credential_env` field, and a Jira source also names an account
e-mail variable in `identity_env`. The names must match `*_API_KEY` or `*_API_TOKEN`, and `*_EMAIL` for an e-mail. The
example catalog uses these names, which hold no value:

- `EXAMPLE_OUTLINE_API_KEY`
- `EXAMPLE_KIWI_API_KEY`
- `EXAMPLE_JIRA_API_TOKEN`
- `EXAMPLE_JIRA_EMAIL`

The program names these four in its code, so `.env.example` lists them. Your own catalog names its own variables; the
code does not name them, so `.env.example` cannot list them. See
[the catalog format](./retriever-cli-catalog-format.md).

### Test seams

Nine variables are test seams. The shipped code reads them, so `.env.example` lists them, but only the
repository's tests set them. Each source kind has three: `RETRIEVER_<KIND>_TEST_BASE_URL`,
`RETRIEVER_<KIND>_TEST_CA_FILE`, and `RETRIEVER_<KIND>_TEST_TIMEOUT`, where `<KIND>` is `OUTLINE`, `KIWI`, or
`JIRA`. They
point that kind at a local HTTPS test server, and they accept a loopback host only. Do not set them in a real
environment. They are not a supported setting.

## Names read by repository tooling

Repository tooling reads no variable for another machine's details. Those facts come from this machine's local
context, which is a file rather than a variable. See [Local Context](../../AGENTS.md#local-context).

## Contract

- `.env.example` is the only committed environment file. It lists every name that the shipped code reads by name, with
  an empty value and a comment that says what the variable is for. It leaves out names that only the repository's Go
  tests read, such as `RETRIEVER_MAIN_CHILD`; names that a user's catalog gives; and names that only the Go runtime or
  the standard library reads on its own, such as `PWD`. Real values live in `.env.local`, which Git ignores, or in a
  platform secret store.
- A name that a program reads but the template does not declare is a defect. Two gates check it. `env-validate` checks
  the contract in `repo-config.yml` against the program: each declared name needs a literal `os.Getenv` call in the file
  that the detector lists, and each literal call needs a declared name. `env-template` checks the template against the
  same contract: each declared name is listed once with an empty value, and the template lists no other name. The
  `tracked-paths` gate refuses any real environment file in the index.
- To add a name, change four places in one commit: the literal `os.Getenv` call and the name in `snapshotNames` in
  `internal/retrieval/adapters/outbound/host/environment.go`, the name in the test list of
  `environment_internal_test.go`, the name under `environment.contracts` in `repo-config.yml`, and the line in
  `.env.example`. Each place has a check. `env-validate` fails when the contract and the literal reads differ.
  `env-template` fails when the template and the contract differ. The host unit test fails when a read's key is not its
  own name, or when the reads, `snapshotNames`, and the test list differ.
- Use upper snake case. Prefix every setting the tool owns with `RETRIEVER_`. Use the `EXAMPLE_` prefix only for
  placeholders. Name a credential for its purpose and its source kind, never with a number or a generic word.
- Read and validate each variable in one configuration adapter at startup. `ReadEnvironment` in
  `internal/retrieval/adapters/outbound/host/environment.go` reads every name the program reads by name and checks the
  test seams from those values, and the composition root passes the result inward. The PEM and TLS step comes after that
  check: each seam package's `ClientFromPEM` builds its client from the CA bytes and refuses bytes with no certificate,
  and the adapter builds no TLS configuration. A name that a user catalog gives is read live through the same lookup,
  because no startup read can name it. The program has no required variable. A test seam with a bad value stops every
  command with an error that names the variable. Never print a value in a diagnostic, a log, or a machine-readable body.
- Precedence is a flag, then the environment, then a file, then a default.

## Agent access to real files

Agent tools must not read, write, or edit a real environment file, meaning every `.env*` file except `.env.example`.
The same rule covers the contents of `secrets/` and `credentials/`. An agent that needs a setting names the variable
it needs and asks the owner to set the value. It does not open the file to check. Search indexes and file listings
exclude the same paths, and a compute-admission exemption never waives this rule. An ignore rule alone is not a guard,
so the staged-file rule also refuses the commit of a real environment file.

## Local context

Facts about one machine live in `agent-context.local.yml` at the repository root, which Git ignores. Read them with
`./rhino context list`, not by guessing a path or a host name. `context: none` means this machine declares nothing:
ask, or do without. Never substitute a guess. Never commit the file, and never copy a value from it into published
text.
