package behaviour

// asOrZero returns v as a T, or the zero T when v is not one, as a comma-ok type assertion does. The check that reads
// the result refuses a zero value where the test needs a real one.
func asOrZero[T any](v any) T {
	typed, isT := v.(T)
	if !isT {
		var zero T
		return zero
	}
	return typed
}
