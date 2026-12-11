//go:build integration

package conformance

import (
	"encoding/json"
	"os"
	"testing"
)

// loadFixture reads and decodes the contract fixture.
func loadFixture(t *testing.T) fixture {
	t.Helper()
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read the conformance fixture: %v", err)
	}
	var fx fixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("decode the conformance fixture: %v", err)
	}
	return fx
}

// TestContractChecks runs every published check. A check that fails is a failure, unless the fixture lists it under
// knownGaps. A listed gap that passes is also a failure, so a fixed gap must be removed from the list.
//
//nolint:cyclop // one flow checked step by step; each branch is one assertion on the result.
func TestContractChecks(t *testing.T) {
	t.Parallel()
	fxt := loadFixture(t)
	if fxt.SchemaVersion != 1 {
		t.Fatalf("the fixture schemaVersion is %d, want 1", fxt.SchemaVersion)
	}
	closed := map[int]bool{}
	for _, status := range fxt.ClosedExitStatuses {
		closed[status] = true
	}
	ids := map[string]bool{}
	for _, a := range fxt.Assertions {
		ids[a.ID] = true
	}
	gaps := map[string]bool{}
	for _, g := range fxt.KnownGaps {
		if !ids[g] {
			t.Errorf("knownGaps names %q, which no assertion has", g)
		}
		gaps[g] = true
	}
	for _, check := range fxt.Assertions {
		t.Run(check.ID, func(t *testing.T) {
			t.Parallel()
			if !closed[check.ExitStatus] {
				t.Fatalf("exit status %d is outside the closed set %v", check.ExitStatus, fxt.ClosedExitStatuses)
			}
			fails := runCheck(check)
			if gaps[check.ID] {
				if len(fails) == 0 {
					t.Errorf("%s is listed in knownGaps but passes; remove it from the list", check.ID)
				}
				return
			}
			for _, f := range fails {
				t.Error(f)
			}
		})
	}
}
