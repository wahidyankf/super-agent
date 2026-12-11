package connectorspec

// panics reports whether call panics. A test checks only that the call fails loudly, so the value is not kept.
func panics(call func()) bool {
	panicked := false
	func() {
		defer func() { panicked = recover() != nil }()
		call()
	}()
	return panicked
}
