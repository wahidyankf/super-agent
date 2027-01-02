//go:build integration

package integration_test

import "fmt"

// errorText returns the text of an error for a diagnostic, where the error may be missing.
func errorText(err error) string {
	if err == nil {
		return "no error"
	}
	return err.Error()
}

// as returns value as a T, and an error when value is not a T. A reply decoded into generic JSON is read through it, so
// a reply of the wrong shape fails with its value named instead of a panic.
func as[T any](value any) (T, error) {
	typed, isT := value.(T)
	if !isT {
		return typed, fmt.Errorf("the value %#v is a %T, want a %T", value, value, typed)
	}
	return typed, nil
}
