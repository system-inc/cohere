package withtest

// planted implements Shape in the test build alone.
type planted struct{}

func (planted) shape() {}

// testName is a switch of a test file, which can name planted, so it is asked for it.
func testName(value Shape) string {
	switch value.(type) { // want "has no case for .planted. and no"
	case Circle, Square:
		return "ordinary"
	}
	return ""
}
