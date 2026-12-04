package flagged

import "testing"

// A test's name is ours: only its Test prefix is go test's grammar.
func TestParseURL(test *testing.T) { // want `"TestParseURL" .* Use "TestParseUrl"`
	test.Parallel()
}

// A function named Examples is a helper, since go test reads Example followed by a lower-case letter as no example.
func ExamplesOfJSON() {} // want `"ExamplesOfJSON" .* Use "ExamplesOfJson"`

// Is after JSON is a word, not a plural s, so the rename keeps it a word of its own (#caysxb7).
func TestJSONIsMachineReadable(test *testing.T) { // want `"TestJSONIsMachineReadable" .* Use "TestJsonIsMachineReadable"`
	test.Parallel()
}
