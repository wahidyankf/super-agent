//go:build integration

package integration_test

import (
	"runtime"
	"sync"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The integration level runs every scenario that is not exempt at this level, against real files and folders. The
// non-exempt scenarios are named one by one, because a `*` would also cover the exempt ones (B06).
//
// @scenario specs/libs/go-retriever-runtime/behaviours/catalog-loading.feature: A catalog file that is absent names where to set the path
// @scenario specs/libs/go-retriever-runtime/behaviours/catalog-loading.feature: A catalog file that is present is the whole catalog
// @scenario specs/libs/go-retriever-runtime/behaviours/catalog-loading.feature: A catalog path that is a symbolic link or a folder is refused
// @scenario specs/libs/go-retriever-runtime/behaviours/catalog-loading.feature: A catalog at the size limit is read and one byte over is refused
// @scenario specs/libs/go-retriever-runtime/behaviours/config-paths.feature: The first rule that applies sets the catalog path
// @scenario specs/libs/go-retriever-runtime/behaviours/config-paths.feature: A profile flag wins over the profile variable
// @scenario specs/libs/go-retriever-runtime/behaviours/config-paths.feature: A profile folder that is a symbolic link is refused
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: Every YAML spec file of the folder is read in name order with its digest
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: Entries that are not YAML spec files are skipped
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: An empty folder has no spec files
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: A spec file that is a symbolic link or a folder refuses the whole read
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: A spec file over the size limit refuses the read and names the file
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: A spec file of exactly the size limit is read
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: A folder that does not exist returns the no-folder error without a path
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: A folder that cannot be read returns the unreadable error, no path
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: The process value wins and the env file is not read
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: The env file value is read when the process has none
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: An empty process value counts as missing, so the file value is read
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A key missing from both places names its variable in the error
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A key whose env file is absent is a missing key
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A value in the env file is read with its quotes and comments taken off
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A repeated variable in the env file takes its last value
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A malformed env file line is refused and the error gives its number
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: An env file that is a symbolic link or a folder is refused
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: An account address held in the env file is read when the process has none
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A malformed account address is refused, naming the variable only
// @scenario specs/libs/go-retriever-runtime/behaviours/export-sink.feature: A write stores the file under the folder and returns its path
// @scenario specs/libs/go-retriever-runtime/behaviours/export-sink.feature: A write creates the folder when it is missing
// @scenario specs/libs/go-retriever-runtime/behaviours/export-sink.feature: A write replaces an existing file and leaves no temporary file
// @scenario specs/libs/go-retriever-runtime/behaviours/export-sink.feature: A file name that is not one plain .md name is refused before any folder
// @scenario specs/libs/go-retriever-runtime/behaviours/export-sink.feature: A folder that cannot be created returns the folder error
// @scenario specs/libs/go-retriever-runtime/behaviours/sources-use-cases.feature: An export writes the Markdown under a file name made from the ID
// @scenario specs/libs/go-retriever-runtime/behaviours/sources-use-cases.feature: An export whose file write fails returns the write error

// TestIntegrationBehaviours runs the scenarios several at once. The working directory belongs to the whole process, so
// the scenarios that change it take turns on one lock.
func TestIntegrationBehaviours(t *testing.T) {
	t.Parallel()
	var workingDirectory sync.Mutex
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-runtime-integration",
		FeatureDir:  "../../../../specs/libs/go-retriever-runtime/behaviours",
		FilteredTag: "@integration-exempt",
		ExcusedTag:  "@integration-exempt",
		Concurrency: runtime.GOMAXPROCS(0),
		Scenario: func(bind *bddsuite.Binder) {
			scene := newWorld(t, &workingDirectory)
			scene.register(bind)
			bind.Teardown(scene.restore)
		},
	})
}
