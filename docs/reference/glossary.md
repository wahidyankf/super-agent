---
title: Glossary
description: The terms super-agent uses with a fixed meaning, such as connector, source, catalog, API token, and alpha.
category: reference
tags:
  - reference
  - glossary
---

# Glossary

Terms are listed in alphabetical order. Each term has the same meaning throughout this repository.

**Alpha.** The release stage of super-agent before a stable 1.0. In alpha, commands, flags, file formats, connector
specifications, JSON output, and APIs may change in any release, including a patch release. Each breaking change is
named in the changelog.

**API token.** The credential that a source's service issues for a connector. The service decides what the token may
do. A connector keeps the key safe, and it adds no access level of its own.

**Catalog.** The user's list of sources, with each source's kind, its tags, and the names of the credentials it uses.
A catalog lives in the user's configuration directory, outside this repository. The repository never holds a real
catalog. A profile holds one catalog.

**Connector.** The code that talks to one kind of source and exposes its operations through the command-line tool and
the protocol server. A connector keeps keys and connections safe, and the source's API token decides what a change
may do. A declarative connector is described by a specification, and it runs through one shared engine.

**Conformance runner.** The check that runs the published contract of the command-line tool, including exit statuses,
error codes, flags, and JSON shapes, before a pull request merges.

**HIPPO.** A pinned, checksum-verified admission guard for local compute. It starts a build, test, or check only when
shared capacity and memory pressure allow it. See [Run the quality gates](../how-to/run-the-quality-gates.md).

**Local context.** The ignored file `agent-context.local.yml`, which says where one machine's notes and projects are.
Run `./rhino context list` to see the local context that applies to this machine.

**Profile.** A named set of one catalog and its credentials, which are the API tokens of its sources. Profiles keep work
and personal contexts apart, and one profile is active for each run. A profile is planned, not yet built.

**Public repository data policy.** The rule that this public repository never holds secrets, real names, host details,
personal paths, work or personal data, or contact details. The policy covers file content, names, commit messages,
history, and release assets. See [Public data policy](../explanation/public-data-policy.md).

**Pre-release.** A GitHub release marked as a pre-release. Releases of super-agent are `v0.x.y` pre-releases until the
owner decides otherwise.

**RHINO.** The pinned, checksum-verified tool that runs this repository's quality gates, as declared in
`repo-config.yml`.

**Source.** One configured system that a connector reaches: a document system, an issue tracker, a messaging channel, or
a local folder. A source has one kind, one address, its tags, and the names of its credentials.

**Super agent.** The product name of super-agent, which gives people and their tools one catalog of sources and one
credential model. The name does not stand for a single tool, and the repository never defines a catch-all tool by it.

**Worktree-to-PR.** The delivery path for every change: a task worktree, a commit, a pull request, the checks, a squash
merge when the rules allow it, and cleanup. See
[Deliver a change with a pull request](../how-to/deliver-a-change-with-a-pull-request.md).
