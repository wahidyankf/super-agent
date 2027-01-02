# unit

The hermetic unit suite of the runtime's behaviour scenarios. `TestUnitBehaviours` runs every scenario of the corpus,
several at once. The tests are in the external package `unit_test` and call the exported API of the runtime and of the
contract.

No step reads a disk, a variable, a clock, or a process. The folders are in-memory `fs.FS` values, the variables are
maps, and the file calls of the sink are fakes, so each one can fail on demand. godog itself reads the feature files.

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [world_test.go](./world_test.go): the state of one scenario, and the step that several feature files share.
- [doubles_test.go](./doubles_test.go): the in-memory folder, the variable lookup, the source and reply builders, the
  wiki gateway that counts its calls, and the export sink recorder.
- [catalog-loading_test.go](./catalog-loading_test.go): loading the sources catalog from an in-memory file.
- [config-paths_test.go](./config-paths_test.go): the rules that choose the catalog, env file, and connectors paths.
- [connector-spec-folder_test.go](./connector-spec-folder_test.go): reading the connector spec folder through an `fs.FS`.
- [env-file_test.go](./env-file_test.go): the source key and account address from the variables and the env file.
- [export-sink_test.go](./export-sink_test.go): the Markdown export sink over an in-memory folder that fails on demand.
- [gateway-registry_test.go](./gateway-registry_test.go): the registry that builds and keeps one gateway per source.
- [sources-use-cases_test.go](./sources-use-cases_test.go): the read, write, export, and list use cases over the registry.
