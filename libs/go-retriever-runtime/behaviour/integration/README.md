# integration

The integration suite of the runtime's behaviour scenarios. Each test file has the `//go:build integration` tag and the
package `integration_test`. Run it with `go test -tags integration ./behaviour/integration/`.

`TestIntegrationBehaviours` runs every scenario that is not tagged `@integration-exempt`, several at once. The working
directory belongs to the whole process, so the scenarios that change it take turns on one lock.

The steps use real files and folders. Each one works in a temporary folder and makes a real symbolic link or folder where
a scenario needs one. A path that a feature file names, such as `/exports` or `/work`, stands for a folder in a
temporary folder. Each reader gets a lookup that holds only the variables its scenario names, so no variable of the
caller's environment reaches a result.

- [suite_test.go](./suite_test.go): the suite test, its `@scenario` comments, and the settings of the run.
- [world_test.go](./world_test.go): the state of one scenario, and the step that several feature files share.
- [support_test.go](./support_test.go): the file writer, the padding to an exact size, the gateway of one document, and
  the real-disk export sink.
- [catalog-loading_test.go](./catalog-loading_test.go): the catalog file on disk: absent, present, a link or a folder,
  and the size limit.
- [config-paths_test.go](./config-paths_test.go): the rules over the real working directory, home folder, and profiles
  folder, and a profile folder that is a symbolic link.
- [connector-spec-folder_test.go](./connector-spec-folder_test.go): a real spec folder, with links, folders, and files
  at the size limit.
- [env-file_test.go](./env-file_test.go): a real env file, read with the variables each scenario gives.
- [export-sink_test.go](./export-sink_test.go): the Markdown export sink writing into a real folder.
- [sources-use-cases_test.go](./sources-use-cases_test.go): an export through the real sink, and an export into a folder
  that cannot be created.

A feature file with an integration exemption has its other scenarios named one by one above the suite test, because a
`*` there would also cover the exempt ones. Add the name of a new non-exempt scenario to that list.

The scenarios that stay in memory (the rules over the parsed catalog, the path choice over given values, the registry
cache, and the formatting of a value) carry an `@integration-exempt` tag with their reason. Their proof is in
[unit/](../unit/README.md).
