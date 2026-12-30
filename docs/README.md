# Documentation

super-agent is in alpha. The repository holds its skeleton: quality gates, repository rules, this documentation, and an
empty plans folder. It also holds the first command-line tool, `retriever`, in `apps/retriever-cli`. Read the pages
below to learn the project and to use the tool.

## Start here

New to super-agent? Read [What super-agent is](./explanation/what-super-agent-is.md) first. It explains the name and
the scope. Then read [Stability and versioning](./explanation/stability-and-versioning.md) before you depend on the
project. To use the command-line tool, read
[Add a source from the example catalog](./how-to/add-a-source-from-the-example-catalog.md).

## Find the right kind of help

This documentation follows the [Diátaxis framework](https://diataxis.fr/). Pick the section that matches your
question.

| Section                       | Use it when                                                         |
| ----------------------------- | ------------------------------------------------------------------- |
| [Tutorials](./tutorials/)     | You are new and want to learn by doing. None exist yet.             |
| [How-to guides](./how-to/)    | You have a goal and need the steps to reach it.                     |
| [Reference](./reference/)     | You need an exact name, gate id, command, or the repository layout. |
| [Explanation](./explanation/) | You want to understand why the project is shaped the way it is.     |

## What each section holds

- [Tutorials](./tutorials/) has no pages yet.
- [How-to guides](./how-to/) are directions for tasks you already decided to do:
  - [Add a source from the example catalog](./how-to/add-a-source-from-the-example-catalog.md)
    builds `retriever`, sets a
    key, and reads a document.
  - [Deliver a change with a pull request](./how-to/deliver-a-change-with-a-pull-request.md) covers worktrees, CI
    polling, and the merge rules.
  - [Run the quality gates](./how-to/run-the-quality-gates.md) runs the gates through HIPPO and RHINO.
  - [Repin HIPPO and RHINO](./how-to/repin-hippo-and-rhino.md) moves the checksum pins to a new release.
  - [Cut an alpha pre-release](./how-to/cut-an-alpha-pre-release.md) lists the steps for a GitHub pre-release.
  - [Add a connector](./how-to/add-a-connector.md) lists the steps to add a source connector as a library module.
  - [Add a spec connector](./how-to/add-a-spec-connector.md) adds a source kind with one YAML spec file, without a
    Go change.
- [Reference](./reference/) states facts exactly:
  - [Repository layout](./reference/repository-layout.md) shows the real directory tree.
  - [Environment variables](./reference/environment-variables.md) lists variable names and where values go.
  - [Quality gates](./reference/quality-gates.md) lists every gate id in `repo-config.yml`.
  - [Scripts overview](./reference/scripts-overview.md) summarises the wrapper scripts.
  - [retriever commands](./reference/retriever-cli-commands.md) lists the command-line tool's commands and flags.
  - [retriever exit codes](./reference/retriever-cli-exit-codes.md) lists every exit status.
  - [retriever JSON schemas](./reference/retriever-cli-json-schemas.md) lists the JSON documents and error codes.
  - [retriever configuration](./reference/retriever-cli-configuration.md) gives the catalog and env-file precedence.
  - [Sources catalog format](./reference/retriever-cli-catalog-format.md) describes the sources file.
  - [Migrating from Butler to retriever](./reference/retriever-cli-migration-from-butler.md) maps each old behaviour to
    the new one.
  - [Connector spec fields](./reference/connector-spec-fields.md) and [Profile layout](./reference/profile-layout.md)
    describe what is built: the spec fields of `go-retriever-spec`, and the profile folders of v0.3.0.
- [Explanation](./explanation/) gives the reasons behind the project:
  - [What super-agent is](./explanation/what-super-agent-is.md) describes the super agent and its scope.
  - [The sourcing layer](./explanation/sourcing-layer.md) explains why the command-line tool works as it does.
  - [Who guards what](./explanation/who-guards-what.md) explains which checks retriever and the API token make.
  - [Stability and versioning](./explanation/stability-and-versioning.md) explains what alpha means for you.
  - [Public data policy](./explanation/public-data-policy.md) explains why the repository is public and what stays
    out.
  - [Software-factory note](./explanation/software-factory-note.md) records a later direction. It is out of scope
    now.
  - [Decision records](./explanation/decisions/) hold the architecture decisions. ADR 001 covers user-defined connectors
    and profiles, ADR 002 the spec language extensions, ADR 003 the Kiwi gaps, and ADR 004 the Jira gaps. ADR 001 and
    ADR 002 are accepted, and ADR 003 and ADR 004 are decided. Each record labels its planned work.

## Keep the docs current

When behaviour changes, the docs that describe it change in the same pull request. A page that stays behind the code
misleads the reader it was written for.

| The change                              | Pages that must change                                   |
| --------------------------------------- | -------------------------------------------------------- |
| a command, subcommand, or flag          | the command reference, and any tutorial that uses it     |
| an exit status or error code            | the exit-code and error-code reference                   |
| a configuration key or environment name | the configuration reference and the environment template |
| a file or JSON format                   | the format reference, with its schema version            |
| a workflow or a release step            | the how-to guide for that task                           |
| a design choice or boundary             | the explanation page, and the architecture specification |

1. **Find the affected pages.** Search `docs/` for the name of each changed item.
2. **Update the reference first.** The reference states the exact facts, so change it before any guide that links to
   it.
3. **Update each guide and tutorial.** Run each step to check that it still works.
4. **Update the indexes.** A new page is listed in its folder's README with one annotated line.
5. **Check the links.** Every link resolves, and no link points to a page that was moved without updating its
   references.

A change does not move a page to another category to avoid editing it. A tutorial that no longer works is fixed or
removed, never left to fail. Where a reference page can be generated from the source, such as the help text of a
command, generate it and check it in a gate. Where it cannot, write it by hand and review it against the source in the
same change. The markdown gates check headings, links, naming, and the index of each folder.

## Related

- [Specifications](../specs/README.md) hold the executable description of the command-line tool's behaviour.
- [Plans](../plans/README.md) record planned work.
- [AGENTS.md](../AGENTS.md) gives the rules for coding agents and contributors.
- [CHANGELOG.md](../CHANGELOG.md) lists each release and its breaking changes.
