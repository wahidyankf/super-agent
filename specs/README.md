# Specifications

This tree holds the executable description of what retriever does. Code and tests implement these specifications, and
a change to behaviour starts here.

## What lives here

```text
specs/
├── README.md              this index
├── behaviours/            Gherkin feature files, one folder per behaviour area
│   ├── cli/               the command-line contract: flags, exit statuses, failure bodies
│   ├── catalog/           the sources catalog and how a command finds it
│   ├── credentials/       where each source's key comes from, and where it may go
│   ├── transport/         HTTPS, redirects, timeouts, retries, and reply limits
│   ├── outline/           Outline reads, writes, critical actions, and reply redaction
│   ├── kiwi/              Kiwi product, plan, and case operations
│   ├── jira/              Jira Cloud reads and their rendering
│   ├── export/            export to plain Markdown files in a chosen folder
│   ├── graphql/           the read-only GraphQL server started by `serve`
│   └── mcp/               the MCP tool server started by `mcp`
├── libs/                  the behaviour corpora of the libraries, one folder for each library
├── e2e-exemption-reasons.tsv  each end-to-end exemption reason with its review verdict
└── fixtures/              synthetic data and conformance data that tests and feature files read
    └── cli-conformance/   the published contract checks that run before merge
```

- [behaviours/](behaviours/) holds the feature files, and [fixtures/](fixtures/) holds the synthetic data they read.
- [libs/](libs/) holds the behaviour corpora of the libraries under `libs/`, indexed by [its README](libs/README.md).
- [e2e-exemption-reasons.tsv](e2e-exemption-reasons.tsv) holds one line for each distinct end-to-end exemption
  reason: the reason, a tab, and the verdict of its last review against the code.
- **Architecture specifications** are C4 diagrams with prose in `architecture/`. A pull request that records the
  architecture adds that folder.
- **Feature files** cover one behaviour area each, and each file holds one `Feature:`. Every scenario runs at the unit
  level. A scenario that does not run at the integration or end-to-end level carries `@integration-exempt` or
  `@e2e-exempt`, with an `Exemption` comment above the tag that names its alternative proof.
- **Fixtures** are small and synthetic. Hosts are `example.test` names, keys are `EXAMPLE_*` names, and issue keys are
  `EXAMPLE-n`.
- **Run by** the runners in [apps/retriever-cli/tests](../apps/retriever-cli/tests/README.md). The step vocabulary is
  documented there.

## Rules

- A pull request adds only the folders it needs. A folder that does not exist yet is not listed as if it did.
- Every owner with runtime code, a library included, keeps one corpus: the application in `behaviours/`, and each
  library in `libs/<name>/behaviours/`. A script keeps plain tests. A test project that runs a built binary implements
  that application's corpus and keeps none of its own.
- A feature file covers one behaviour area and holds one `Feature:`.
- A feature describes contract behaviour at the public boundary: a command, a tool exposed over the protocol server,
  a connector contract, or a library's exported API. It does not describe internal functions or other developer
  details.
- A scenario has a stable name. Renaming a scenario changes the contract, so it follows the [public
  contract](../docs/reference/public-contract.md) rules.
- A fixture is small and synthetic, and it follows the [public data
  policy](../docs/explanation/public-data-policy.md).
- Each folder has a README.md that indexes its files, with one annotated line for each file.
- Specs change in the same change as the behaviour they describe.

## Scenario or plain test

Behaviour is written once as Gherkin in the corpus of its owner. The same examples drive every test level that can
prove them, and they are the contract for the command line, the protocol servers, and each library's exported API. Who
notices a break decides how a behaviour is proved:

- **Contract behaviour** changes what a user, operator, or caller sees when it breaks: command-line output, exit
  codes, machine-readable bodies, protocol results, and access and safety rules. It must be a Gherkin scenario in
  `specs/`.
- **A developer detail** is noticed only by a developer: a branch, an internal helper, a configuration mapping, a
  structure rule. It must be a plain test beside the code, never a scenario.

A detail written as a scenario buries the contract in noise. A contract left as a plain test can change unseen. In
`behaviours/`, a scenario that needs both an integration exemption and an end-to-end exemption is a detail: only the
unit level proves it, so it becomes a plain test beside the code. A library scenario can carry both, because a library
ships no command of its own and its exported API can be a pure in-memory rule. Its unit binding is then its proof.

## One corpus, three levels

An application is anything with an entry point a user, operator, or caller reaches, such as a command-line tool or a
protocol server. It and each library keep one canonical Gherkin corpus in one directory tree, discovered recursively.
Nothing registers feature files in a list, which would drift. A test project that runs a built binary implements the
corpus of the application it tests, so a behaviour never has two competing statements.

- **Unit.** The scenario exercises a decision with its dependencies replaced by test doubles. It runs in-process, on
  every change.
- **Integration.** The scenario exercises an adapter against a real local resource, such as a temporary directory or a
  local stub server. It runs on every pull request.
- **End-to-end.** The scenario exercises the built binary through its public boundary. Keep these few. They run in the
  scheduled or main workflow, not on each pull request. A case that a narrower level can prove moves down to it.

A scenario carries a tag for each level it must run at. A scenario that runs at every level needs no exemption.

## Writing scenarios

- Write from the outside: the command typed, the input given, and the output and exit status observed.
- Keep one behaviour in each scenario, and use `Scenario Outline` for a table of inputs that share it.
- Name each scenario so that a failure reads as a sentence.
- Use synthetic data only, as the [public data policy](../docs/explanation/public-data-policy.md) requires.
- Steps are strict. An undefined or pending step fails the run, and a pending step never counts as a pass.
- A step definition is a thin adapter. The logic it calls lives in the code under test.
- Scenarios run with [godog](https://github.com/cucumber/godog), the Cucumber runner for Go, pinned at v0.16.0 in the
  application's `go.mod`.

## Bindings and exemptions

A binding connects a sentence to a check. When it can pass without the check running, the scenario becomes
documentation that claims to be a test.

- Every step resolves to exactly one binding at each level the scenario runs at. An undefined step, an ambiguous step,
  a duplicate binding for the same expression, and an unused binding each fail the run. Each expanded row of a
  scenario outline counts as a scenario of its own.
- A binding never asserts a value it was handed instead of one the subject produced, never returns early or does
  nothing, never remains a stub or pending placeholder, and never passes without invoking the subject under test. Each
  of these is a defect even when the run is green.
- An exemption excuses one scenario from one level, and only for a boundary reason: that level cannot reach the
  behaviour at all. Every exemption carries a written reason and its alternative proof. Difficulty, runtime, speed,
  flakiness, cost, and unfinished work such as a TODO are never valid reasons.
- An exemption never applies to a `Feature`, a `Rule`, or a `Background`, never to the unit level, and never removes
  all proof of a behaviour. An exemption is reviewed whenever its file changes, and it lapses when its reason no
  longer holds.
- An exemption is a tag on the scenario, `@integration-exempt` or `@e2e-exempt`, with a comment directly above the
  tag:

```gherkin
# Exemption(e2e): <why>; alternative-proof: <reference>
@e2e-exempt
Scenario: <scenario name>
```

- The reason names the boundary that the level cannot reach.
- The alternative proof is one or more references, separated by a comma and a space. Each is `<project>:<target> <TestName>`: an Nx
  project, `test:unit`, `test:integration`, or `test:e2e`, and a Go test function that the target runs at that level.
  The build tag and the folder of a test file give its level. A bare target or a sentence is not a proof.
- A library scenario names its own library's suite at the integration level when it runs there, and at the unit level
  otherwise. An application scenario names the suite in `apps/retriever-cli/tests/behaviour` that runs it.
- The reason and the reference must not be empty. A tag without a valid comment fails, and so does a stale exemption
  whose scenario already has a binding at the exempted level. There is no unit exemption tag.
- A test covers a scenario with a comment line in its own language's comment syntax, `@scenario <feature-path>:
  <scenario name>`. The name is the scenario's name, verbatim. The level of a binding comes from the test file's
  location.

## Compliance

Green bindings prove that steps resolve and pass. They do not prove that a scenario's words match what the code does,
which needs review.

The behaviour-coverage check is `rhino behaviour coverage validate`. It fails on each of these:

- a scenario with no binding at a level it is not exempt from; and
- an exemption with no valid reason and target, and a stale exemption whose level is already bound.

RHINO accepts a scenario that is exempt at both the integration and end-to-end levels. For `behaviours/` alone, the
application's conformance test
[`exemption_pairs_internal_test.go`](../apps/retriever-cli/tests/conformance/exemption_pairs_internal_test.go) fails on
one, and `test:conformance` runs it. No check applies that rule to the library corpora under `libs/`.

The alternative-proof check, `scripts/check-alternative-proofs.mjs`, reads every feature file under `specs/`. It
fails on each of these:

- an alternative proof that names no test;
- a named test that the named project does not hold at the named level; and
- a behaviour suite, whose file carries `@scenario` comments, that does not bind the scenario at that level. A suite
  binds no scenario that is exempt at its own level.

It also fails on an exemption comment that does not lead to a scenario. It is a pull-request gate with no input, so it
reads the whole tree whatever projects a change affects.

Neither check executes a scenario, and neither judges whether a
binding tests what its sentence says. Review does that after a material change to scenarios or their implementation.
Integration tests run on the pull request. End-to-end tests run in the scheduled or main workflow, so a slow suite
never blocks a merge, and no commit hook runs either level.

## Test-first cycle

Behaviour changes follow the Red, Green, Refactor cycle. The test comes first, and someone must see it fail before it
passes.

1. **Red.** Write the test for one behaviour and run it. Record what it reported. A test that was never seen failing
   proves nothing.
2. **Green.** Write the smallest change that makes the test pass. Do not add behaviour that the test does not ask for.
3. **Refactor.** Improve the structure while every test still passes. Run the tests after each step.

- A defect fix starts with a test that reproduces the defect and fails on the current code.
- A test that is wrong is corrected, and the change says why. No failing test is weakened, skipped, or deleted to
  reach green.
- A test checks behaviour through the public interface, not private state. Each error path has its own test.
- A plan may group several cycles into one pull request. Each cycle still records its own red and green results, and
  the pull request names each new test with the result it recorded when it first ran red. A red result that was never
  recorded is not rebuilt later; a check that asks for it records current behaviour instead.

## Architecture specifications

The model in `architecture/` is the as-built model of super-agent. It uses the C4 model: system context, containers,
and components. The model says what exists now.

- Describe what has been built. A boundary drawn because it was planned, and never built, misleads the next design
  decision. Label a planned item as planned, or leave it out.
- Draw each conceptual diagram as a Mermaid block, and put every relationship the diagram shows in the prose beneath
  it.
- Record each constraint that shapes the design in the model, not only in code. An example is "the core never reads
  the network".
- Update the model in the same change as the structure it describes.
- **Context** shows super-agent, its users (people and their tools), and the sources it reaches. **Containers** show
  the command-line tool, its protocol servers (`retriever serve` and `retriever mcp`), the connector engine, and the
  configuration files. **Components** show the parts inside one container.
- A reviewer compares each diagram with the code's entry points and imports. A diagram that disagrees with the code is
  a defect, in the same way that a failing test is a defect.

## Status

Every feature is written to the public contract. A scenario that a build does not yet satisfy fails; it is not removed
or marked pending.

## Related

- [Apps](../apps/retriever-cli/README.md) holds the implementation.
- [Documentation](../docs/README.md) explains the project for people who use it.
- [AGENTS.md](../AGENTS.md#specifications-and-testing) sets the spec-first and test-first rules that apply here.
