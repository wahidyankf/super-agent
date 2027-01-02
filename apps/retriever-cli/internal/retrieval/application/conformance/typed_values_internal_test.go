package conformance

import "fmt"

// mustBe returns v as a T. A value of another type is a broken fixture, so the call panics and fails the test, as a
// plain type assertion does.
func mustBe[T any](v any) T {
	typed, isT := v.(T)
	if !isT {
		panic(fmt.Sprintf("got a %T, want a %T", v, typed))
	}
	return typed
}
