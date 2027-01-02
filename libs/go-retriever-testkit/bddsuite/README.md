# bddsuite

The runner of one behaviour suite: one level of one library's feature corpus, run with
[godog](https://github.com/cucumber/godog). It holds the strictness that every suite shares. Only tests import it.

## What a run requires

- The corpus holds at least one scenario that does not carry the excused tag. A suite that executes nothing fails.
- Every step is defined and unambiguous, and no step or teardown returns an error.
- godog runs exactly the scenarios that do not carry the excused tag, one for each Examples row.
- Every step definition matches a step of the run.

The count comes from the same feature directory. A suite names its feature files in `@scenario` comments, which RHINO's
coverage check reads.

## Use

The suite test keeps the `@scenario` comments and fills a `Suite`:

```go
bddsuite.Run(t, bddsuite.Suite{
    Name:        "go-retriever-<library>-unit",
    FeatureDir:  featureDir,
    FilteredTag: "@unit-exempt",
    ExcusedTag:  "",
    Concurrency: runtime.GOMAXPROCS(0),
    Scenario: func(bind *bddsuite.Binder) {
        scene := &world{}
        scene.register(bind)
        bind.Teardown(scene.restore)
    },
})
```

- `Scenario` runs once for each scenario. It builds a fresh world and registers its steps with `Given`, `When`, and
  `Then`. `Teardown` is optional.
- `FilteredTag` names the scenarios that are not run. `ExcusedTag` names those that the expected count leaves out. A
  level with exemptions sets both to its exemption tag. A level without them leaves `ExcusedTag` empty, so a scenario
  that gains the filtered tag fails the run.
- `Run` runs each scenario as a subtest. `Check` runs outside any test and returns an error that wraps `ErrCorpus`,
  `ErrNoScenario`, `ErrSuiteFailed`, `ErrScenarioCount`, or `ErrUnusedStep`.
- `Features` and `Output` stay nil to read the disk and write to the standard output.

The package imports the standard library and godog alone. The contract's tests may not import the testkit, so they
cannot use this runner.
