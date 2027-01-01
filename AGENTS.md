# super-agent: agent instructions

Instructions for coding agents and contributors. Use clear, simple English.

## Purpose

super-agent gives people and their coding tools one catalog of sources and one credential model. `retriever-cli`, in
`apps/retriever-cli`, is its command-line tool. Seven libraries live under `libs/`. The project is alpha, and breaking
changes are allowed. Each one is listed in [CHANGELOG.md](./CHANGELOG.md). This is a public MIT repository.

## Build and Test Commands

- Install with `pnpm install --frozen-lockfile`.
- Run each heavy local command through HIPPO, for example `./hippo run --class ephemeral --resource-tier standard
  --disk-path . -- pnpm exec nx run <project>:<target>`. Never bypass HIPPO or nest it. Exit `124` means the work was
  deferred: retry it.
- Run the pull-request gates through HIPPO and RHINO, with `<sha>` the commit of `origin/main`:

```bash
./hippo run --class ephemeral --resource-tier standard --disk-path . -- \
  ./rhino gate run --surface pull-request --base <sha> --head HEAD
```

- Targets are in each `project.json`, such as `lint`, `typecheck`, `test:unit`, `test:integration`,
  `test:conformance`, `test:behaviour:coverage`, and `build`.

## Safety

- Publish no secret, real catalog, `sources.yml`, or connector spec of a user (only `examples/` holds specs), private
  host name or address, personal path, personal e-mail address, or customer, employer, or tenant name. Use neutral
  examples such as `example.test` and `EXAMPLE_OUTLINE_API_KEY`.
- Never open a `.env*` file except `.env.example`, nor anything under `secrets/` or `credentials/`, nor a private key.
  Never read, copy, or summarise one. Keep real values in the uncommitted `.env.local`. `.env.example` is the only
  committed environment file, and it declares every name the program reads by name, except names that a user's own
  catalog gives. Agent tools follow the same rule.
- Never connect to, query, inspect, or change a production database or data store, even read-only. Hand the human the
  query to run. Authorized release tooling, health probes, and local or test data are not covered.
- Never set or change git identity or configuration. Never pass `-c user.name`, `-c user.email`, or `--author`. If a
  commit fails for lack of an identity, stop and report it.
- Commit no machine-specific value, such as a home path, a username, or a host address. Use a repository-relative
  path, a declared variable, or a placeholder.
- No secret enters a tracked file, not even in a private repository or a temporary commit. Rotate an exposed value
  first, then remove it from every reachable ref. See [If something
  leaks](docs/explanation/public-data-policy.md#if-something-leaks).

## Public Contract

The surfaces that must not change without a recorded break are listed in the [public
contract](docs/reference/public-contract.md). Name each breaking change in `CHANGELOG.md`, with its old form, its new
form, and the step that migrates a caller.

## Specifications and Testing

- Spec first. A behaviour change starts in `specs/`. Contract behaviour is a Gherkin scenario, and developer detail is
  a plain test beside the code. See [specs/README.md](specs/README.md).
- Test first. Follow Red, Green, Refactor, and see each new test fail before it passes. Start at the narrowest level
  that can prove the behaviour. Never weaken, skip, or delete a failing test to reach green.
- Coverage floor. Wherever a number can be measured, a project's unit-test coverage must be at least 99%. The figure
  covers every authored production file of the project, from one run of the unit tests and the unit scenario bindings.
  Integration and end-to-end tests carry no line target. Only generated files and test-support programs may be
  excluded, and each exclusion is recorded beside its reason in the coverage configuration. A repository may set a
  higher floor, never a lower one. Where no reliable instrument exists, native verification stands in. Never invent a
  surrogate number.

## Documentation and Architecture

- A behaviour change updates its docs in the same pull request: reference first, then guides, then indexes. Every link
  must resolve. See [docs/README.md](docs/README.md).
- The as-built C4 model belongs in `specs/architecture/`. Describe what exists, and label each planned item as
  planned.
- Draw each diagram as a Mermaid `flowchart TD` block with `accTitle` and `accDescr`.
- Keep Markdown lines within 120 columns, and keep this file within 1000 words.

## Local Context

When a task needs another repository, a notes folder, or another machine, run `./rhino context list` first. Obey each
entry's `when_to_use` and `access`. Never commit `agent-context.local.yml`, and never copy a value from it into a
commit, pull request, issue, or log.

## Delivery

- `main` is the only integration branch. Every change after the bootstrap commit reaches `main` through a pull request
  from a worktree at `worktrees/<task>`, never a sibling directory. One task has one worktree, one branch, and one
  pull request.
- Check `git status` before committing, and stage only the files you mean to commit.
- Use Conventional Commits: a lowercase type, an imperative subject, and no trailing period. Example: `chore:
  bootstrap repository`.
- Never use `--no-verify`, and never force-push.
- Before every push and every merge, a leak review run from the maintainer's command-center repository must pass.
- Keep generated output, caches, and local state out of Git. Hand the user only the steps that need the user.

### Merge

- Every merge needs all of these:
  - the `quality-gate` check is green on the current head, and it is a strict required status check on `main`;
  - the branch is up to date with `main`, and every review conversation is resolved; and
  - the leak review of that head passed.
- Only the code owner's account merges without the code owner's approval.
- An agent merges only a pull request that has been ready for review for at least 30 minutes. Only the owner waives
  this, for one named pull request.
- Squash with `--match-head-commit <head>`. Then remove the worktree and the branch.
- **Pipeline outage:** a run that is missing, cancelled, or failing because the CI service itself is down is not a
  pass. Check the service status, record what you saw, wait, and rerun. Never bypass the required check. A failure
  that persists across unrelated changes is a defect to fix, not an outage.
