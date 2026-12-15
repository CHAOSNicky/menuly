package identity

// CountDummyVerify makes DummyVerify count its calls into n until restore.
func CountDummyVerify(n *int) (restore func()) {
	prev := dummyVerify
	dummyVerify = func() {
		*n++
		prev()
	}
	return func() { dummyVerify = prev }
}
