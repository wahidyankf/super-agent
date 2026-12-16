---
title: "ADR 005: Outline write guards"
description: Decides three write guards: a read-only switch, a global dry-run, and a required confirmation on destructive commands.
category: explanation
tags:
  - explanation
  - decision
---

# ADR 005: Outline write guards

**Status:** accepted on 2026-12-17, by the owner. All three decisions are built: read-only mode (D18), the global
dry-run (D19), and the required confirmation (D20, breaking). This record supersedes the statements that retriever has
no confirmation flag and no dry-run: decision D1 and decision D3 of [ADR
001](./001-user-defined-connectors-and-profiles.md), and decision D11 of [ADR 002](./002-spec-language-extensions.md).
It also reverses the removal of the confirmation and preview gates in v0.3.0, which the CHANGELOG records.

## Context

[ADR 001](./001-user-defined-connectors-and-profiles.md) and [ADR 002](./002-spec-language-extensions.md) left the API
token of each source as the only guard on a change. Release v0.3.0 removed the confirmation and preview gates on
purpose, so the token decided alone. A token can allow more than a run needs, and an operator who wants a run to
change nothing has no switch that works for every command. The owner asked for three guards on Outline writes, to
match the write safety of a sibling Outline tool.

## Decision

- **D18. Read-only mode (built).** The environment variable `RETRIEVER_READ_ONLY` turns on read-only mode when it
  holds any value other than empty, `0`, or `false`, in any letter case. In that mode each change is refused before
  the source is looked up and before any request is sent. The refusal has the code `retriever.<area>.read_only` and
  exit status `2`, and its text names no argument or value. The MCP server offers no write tool, and reads keep
  working. Only the process environment sets the switch. An env file cannot.
- **D19. Global dry-run (built).** `--dry-run` is a global switch, accepted anywhere on the command line. On a write
  it plans the change and sends no request. The plan names the command, the operation, the effect, the source, and
  each argument that was set. An argument shows its value only when the value is an identifier, a switch, a number, or
  a choice. A URL shows its host alone. A credential-like name, such as `code`, and free text show no value. A plan
  works in read-only mode, because a plan changes nothing, and it exits `0` when the arguments and the source are
  valid. With `-o json` it prints a versioned document with `"dry_run": true`. A read refuses `--dry-run` with a usage
  error.
- **D20. Confirmation of destructive commands (built, breaking).** A command whose effect is destructive takes
  `--confirm <value>`. The value must equal the command's target: its positional argument, or the `--source` ID for
  `outline documents empty-trash`, which takes no positional argument. A missing value exits `2` with
  `retriever.<area>.confirm_required`, and a different value exits `2` with `retriever.<area>.confirm_mismatch`. Both
  refusals come before any request, and their texts name no value. Read-only refusal is checked first, so a read-only
  run reports `read_only`. A dry run needs no `--confirm`, and its plan states that a real run will need one. The
  MCP server takes no `confirm` input. Its destructive tools stay guarded by read-only mode, the token, and the
  destructive hints that each tool declares. Spec-defined operations whose effect is destructive take `--confirm` too,
  because they share the same command builder.
- **D21. No new exit status.** Each refusal reuses exit status `2` with a new reason code. A new number would change
  the exit list of every leaf command.

## Options considered

- **Per-command flags for read-only.** Rejected. One process switch covers every command and the MCP server, and it
  adds no flag to any help page.
- **The token as the only guard.** Rejected by the owner. A token may allow more than the run needs.
- **A new exit status for refusals.** Rejected. It would change the exit list of every leaf command.
- **Read-only mode set in the env file.** Rejected. A credentials file should not change how the tool behaves.
- **A `--yes` flag for destructive commands.** Rejected. A flag that repeats no target passes in a script that has
  the wrong target, so the check would be a formality.
- **A `confirm` input on each destructive MCP tool.** Rejected. An agent chooses the arguments itself, so a repeated ID
  adds no check. It would change the schema of 29 tools and their goldens, and v0.3.0 removed the `dry_run` input from
  the MCP tools for the same reason.

## Consequences

- Read-only mode stops every change of every source, because every change passes through one write use case. It is an
  operator guard, not a security boundary. Whoever sets the environment can unset it, so the token's access stays the
  last guard.
- The default MCP tool list does not change, so the MCP golden stays as it is. The CLI help of each destructive command
  shows its `--confirm` option, and the stored CLI golden was updated by hand to match.
- The confirmation is breaking. A script that runs a destructive command without `--confirm` fails with exit status
  `2`, and the CHANGELOG lists the change under Breaking.

## Out of scope

- Changing what a token may do, or any service's permissions.
- A confirmation for an MCP tool call. The MCP decision above stays until a later record changes it.

## Migration order

1. Read-only mode (built). 2. Global `--dry-run` (built). 3. Required `--confirm <value>` on destructive commands
   (built, breaking). Each step has its own entry in the CHANGELOG.
