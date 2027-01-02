//go:build integration

package host

import (
	"slices"
	"testing"
)

// This test reads the real process environment through ReadEnvironment, so it lives behind the integration tag. The unit
// level checks the same names from the source of ReadEnvironment, without reading any variable.

// TestReadEnvironmentSnapshotsExactlyTheProgramNames pins the names that the startup read covers.
func TestReadEnvironmentSnapshotsExactlyTheProgramNames(t *testing.T) {
	t.Parallel()
	got := make([]string, 0, len(wantNames))
	for name := range ReadEnvironment().snapshot {
		got = append(got, name)
	}
	slices.Sort(got)
	if !slices.Equal(got, wantNames) {
		t.Fatalf("ReadEnvironment snapshots %q, want %q", got, wantNames)
	}
}
