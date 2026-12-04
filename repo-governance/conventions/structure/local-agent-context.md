---
description: >-
  Keeps one machine's facts, such as where notes and other projects are and which machines may take work, in an ignored,
  validated file that agents read through a listing command and never publish.
when_to_use: >-
  Use when a task needs another repository, a notes folder, or another machine, or when adding an entry to this
  machine's agent context.
---

# Local Agent Context

Facts about one machine that an agent needs live in `agent-context.local.yml` at the repository root. Git ignores it.
The agent reads it through `./rhino context list` instead of guessing a path or a host name, and no tracked file names
those facts. Copied by explicit change from the shared catalog (commit `3fc68b4`).

## What It Holds

| Key             | Holds                                                                                                 |
| --------------- | ----------------------------------------------------------------------------------------------------- |
| `projects_root` | optional: where this machine keeps projects                                                           |
| `contexts`      | places: `name`, `when_to_use`, `path`, `access`, and optional `notes` and `hosts`                     |
| `machines`      | dispatch targets: `name`, `when_to_use`, `ssh`, `path`, and optional `notes`, `hosts`, and `hostname` |

- `when_to_use` bounds when an entry may be used, and `access` says whether it may be written.
- `ssh` is a destination that the machine's own SSH configuration resolves.
- `hosts` limits an entry to named machines, so one synchronized file can serve several.
- Give each machine entry its `hostname`. The entry that matches this machine is reported as `self` and is not a target.

## Requirements

1. When a task needs another place or machine, read the listing first.
2. `context: none` means this machine declares nothing: ask, or do without. Never substitute a guess.
3. Obey each entry's `when_to_use` and `access`.
4. Do not open the file directly. The listing is validated and filtered for this machine.
5. Never commit the file, and never copy a value from it or from the listing into a commit, pull request, issue, log, or
   other published text.
6. [Remote Dispatch](../../development/practice/resource-aware-development/remote-dispatch.md) takes its targets only
   from the listing's `machines`.

## The Example

The tracked `agent-context.local.example.yml` shows the shape, and every name, path, and host in it is made up.
`./rhino context list --example` prints it. Copy it to `agent-context.local.yml`, edit the copy, and keep it writable by
its owner only. A linked worktree without its own file reads the primary checkout's.

## Scope

This covers what an agent needs to know about a machine. It holds no secret, no run-time setting a program reads, and no
rule: a rule that only one machine knows binds nobody else. Run-time values stay in the homes that [Environment Variable
Contract](../security/environment-variable-contract.md) names, and model choices in the local override of
[Multi-Harness Binding](multi-harness-binding.md).

## Principles

This convention implements [Explicit Over Implicit](../../principles/explicit-over-implicit.md), because an agent acts
on a declared fact rather than a guess, and [Consumer Independence](../../principles/consumer-independence.md), because
the rules stay portable while each machine supplies its own facts.

## Enforcement

The `tracked-paths` gate and the adapter validator refuse a staged or tracked context file, and the listing refuses an
invalid one. Reading the listing before guessing, obeying an entry, and keeping its values unpublished are unenforced by
decision: they depend on what a task needs and what a text means, which review judges.
