package outlinestub_test

import "testing"

// as returns value as a T, and fails the test when value is not a T. A reply decoded into generic JSON is read through
// it, so a reply of the wrong shape fails with its value named instead of a panic.
func as[T any](tb testing.TB, value any) T {
	tb.Helper()
	typed, isT := value.(T)
	if !isT {
		tb.Fatalf("the value %#v is a %T, want a %T", value, value, typed)
	}
	return typed
}
