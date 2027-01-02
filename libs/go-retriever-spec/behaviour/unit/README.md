# unit

The hermetic unit suite of the behaviour scenarios of `go-retriever-spec`. `TestUnitBehaviours` runs every scenario
of the corpus, and each row of an Examples table, several at once, with a fresh world for each one. The package is
`unit_test`, so each step calls only the exported API, as a caller does.

No step reads a file, the environment, the clock, the network, a process, or random numbers. godog itself reads the
feature files.

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [world_test.go](./world_test.go): the state of one scenario, and the steps that several feature files share.
- [fixtures_test.go](./fixtures_test.go): the shared documents and the helpers that build a document from a base.
- [testdata/](./testdata/README.md): the bundled example spec that the tests embed with `go:embed`.

One file holds the steps of one feature file, and it takes the feature's name:

- [access-and-post-reads_test.go](./access-and-post-reads_test.go): the access matrix, the POST read marker, and the
  POST body limits.
- [bundled-specs_test.go](./bundled-specs_test.go): the bundled loader and the built-in catalog.
- [configuration_test.go](./configuration_test.go): the settings a user writes.
- [document-layouts_test.go](./document-layouts_test.go): the Markdown document layout.
- [document-reading_test.go](./document-reading_test.go): reading one document and its plain YAML form.
- [fallbacks_test.go](./fallbacks_test.go): the fallback reads and pointers.
- [hand-built-models_test.go](./hand-built-models_test.go): the checks of a model built in code.
- [key-echo_test.go](./key-echo_test.go): the key echo.
- [pagination_test.go](./pagination_test.go): the paging rules.
- [parameters-and-keys_test.go](./parameters-and-keys_test.go): the parameters, query keys, built keys, and converters.
- [record-fields_test.go](./record-fields_test.go): the nested records, flag maps, and format names.
- [refusals-and-findings_test.go](./refusals-and-findings_test.go): the refusals and the findings.
- [response-shapes_test.go](./response-shapes_test.go): the reply shapes.
- [review-text_test.go](./review-text_test.go): the plain-text review.
- [schema-shape_test.go](./schema-shape_test.go): the shape of a spec, and its schema.
- [semantic-rules_test.go](./semantic-rules_test.go): the rules that compare two fields.

## Prepared documents

A Given sentence names a document. Its step file holds a table from the sentence, or from its Examples cells, to one
base document and the text it replaces. A name that a table does not hold, or a replaced text that the base lacks,
fails the scenario, so a new row cannot pass on the document of another row.
