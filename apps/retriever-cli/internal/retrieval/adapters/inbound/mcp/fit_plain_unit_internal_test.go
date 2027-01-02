package mcp

import "testing"

// TestFitPlainRowsFailsLoudlyOnARowThatCannotEncode checks the broken-invariant path: a row of plain strings always
// encodes, so a row that cannot encode panics, and the handler's guard reports it as the unexpected error.
func TestFitPlainRowsFailsLoudlyOnARowThatCannotEncode(t *testing.T) {
	t.Parallel()
	type row struct{ Bad chan int }
	if !panics(func() { fitPlainRows([]row{{Bad: make(chan int)}}, func(kept []row, _ bool) any { return kept }) }) {
		t.Fatal("a row that cannot encode must panic")
	}
}
