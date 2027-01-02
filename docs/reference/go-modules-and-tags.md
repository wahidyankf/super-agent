---
title: Go modules and tags
description: >-
  Module paths, Nx projects and tags, requirements, versions, and the tag format of the app and the seven libraries.
category: reference
tags:
  - reference
  - go
  - modules
  - tags
  - versions
---

# Go modules and tags

Eight Go modules sit in this repository: the app and seven libraries. Each module has its own `go.mod`. The
`go.work` file at the repository root joins them: it declares `go 1.27.5`, and its `use` block names all eight module
directories. A release build sets `GOWORK=off`, so each module resolves on its own `go.mod` and `go.sum`. This page
states the facts. The rules for imports are in [library layering](../explanation/library-layering.md).

## Modules

Every module path is `github.com/wahidyankf/super-agent/` followed by the module's directory. Every module declares
`go 1.27.5` and no `toolchain` line.

| Directory                          | Nx project                    | Type tag         | Source tag    |
| ---------------------------------- | ----------------------------- | ---------------- | ------------- |
| `apps/retriever-cli`               | `retriever-cli`               | `type:app`       | none          |
| `libs/go-retriever-contract`       | `go-retriever-contract`       | `type:contract`  | none          |
| `libs/go-retriever-runtime`        | `go-retriever-runtime`        | `type:runtime`   | none          |
| `libs/go-retriever-testkit`        | `go-retriever-testkit`        | `type:testkit`   | none          |
| `libs/go-retriever-connector-kiwi` | `go-retriever-connector-kiwi` | `type:connector` | `source:kiwi` |
| `libs/go-retriever-spec`           | `go-retriever-spec`           | `type:spec`      | none          |
| `libs/go-retriever-engine`         | `go-retriever-engine`         | `type:engine`    | none          |
| `libs/go-retriever-plugin`         | `go-retriever-plugin`         | `type:plugin`    | none          |

Every Nx project also carries `lang:go` and `domain:retriever`. The app also carries `platform:cli`. The type tag names
the module's kind, and the architecture test reads it. The `lang:go` tag makes the continuous-integration Go job run for
an affected project.

## Requirements

Each module names its sibling modules in its `go.mod`, at `v0.4.0`, except `go-retriever-spec` and
`go-retriever-engine`, which sit at `v0.6.0`. Each requirement has a `replace` directive to the sibling's folder, so a
build in this repository uses the working tree.

- `apps/retriever-cli` requires the libraries that it builds on, including `libs/go-retriever-spec` and
  `libs/go-retriever-engine`, which load and run connector specs, and the Kiwi connector. Pull request 17 retired
  `libs/retriever-connector-outline` and removed its directory, and pull request 39 retired
  `libs/retriever-connector-jira` and removed its directory; the architecture test fails on any new import of either.
  Its Nx `implicitDependencies` lists the same libraries.
- `libs/go-retriever-contract` requires no sibling.
- `libs/go-retriever-spec` requires `go-retriever-contract`, and `go-retriever-testkit` for its tests only.
- `libs/go-retriever-engine` requires `go-retriever-contract` and `go-retriever-spec`.
- `libs/go-retriever-runtime` requires `go-retriever-contract`, and `go-retriever-testkit` for its tests only.
- `libs/go-retriever-testkit` requires `go-retriever-contract` alone.
- `libs/go-retriever-plugin` requires `go-retriever-contract`, and `go-retriever-testkit` for its tests only.
- The Kiwi connector requires `go-retriever-contract` and `go-retriever-testkit`. It requires the testkit for its tests
  only. Its production code imports the contract alone.

The Nx `implicitDependencies` of each library name the siblings that its Go files import, tests included. The
architecture test checks that each list is complete.

## Versions

- The libraries sit at `v0.4.0`, except `libs/go-retriever-spec` and `libs/go-retriever-engine`, which sit at `v0.6.0`.
  The seven libraries are released in lockstep, so the next library release aligns them on one version. No `libs/` tag
  exists yet.
- `ContractVersion` in [contract.go](../../libs/go-retriever-contract/contract.go) is `0.4.0`. Its comment says that the
  value matches the release tag of the libraries.
- The app module has no version of its own. The app is released with the repository tag, and the latest tag is
  `v0.4.2`.

A contract change bumps the minor version in v0.x, because the project is alpha. The [changelog](../../CHANGELOG.md)
lists each change under the release that makes it.

## Tags

| Module  | Tag form             | Example                             |
| ------- | -------------------- | ----------------------------------- |
| app     | `vX.Y.Z`             | `v0.4.2`                            |
| library | `libs/<name>/vX.Y.Z` | `libs/go-retriever-contract/v0.4.0` |

The library tag has the module's folder as its prefix. Go reads a tag with a path prefix as a version of the module in
that folder, so the prefix must match the folder exactly.

- Create each tag as an annotated tag, as the app tags are.
- Tag the contract first. Tag each library that requires it after that, so every requirement names a tag that exists.
- A consumer outside this repository resolves a requirement from the tags, and it ignores the `replace` directives of
  its dependencies. A library tag must exist before an outside build can use it.
- A tag never moves. A version that has a tag is spent, so the next change takes the next version.

The tags that exist today are `v0.1.0`, `v0.2.0`, `v0.3.0`, `v0.4.0`, and `v0.4.1`. `v0.4.0` has a tag but no
release, and `v0.4.2` is the next app tag. No `libs/` tag exists yet. The
[cut an alpha pre-release](../how-to/cut-an-alpha-pre-release.md) guide covers the app tag only.
