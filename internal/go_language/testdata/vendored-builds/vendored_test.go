package vendored

import (
	"testing"

	"example.com/dependency/helper"

	"example.com/vendored/internal/separator"
)

// TestJoined holds Joined to what the vendored helper expects.
func TestJoined(test *testing.T) {
	test.Parallel()
	if joined := Joined("first", "second"); joined != helper.Expected("first", "second", separator.Separator) {
		test.Errorf("Joined read %q", joined)
	}
}
