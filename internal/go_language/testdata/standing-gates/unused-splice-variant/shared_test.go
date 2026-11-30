package gate

import (
	"testing"
	"unsafe"
)

type inner struct{ value int }

type target struct{ held inner }

type pointer *target

// address converts a named pointer type to unsafe.Pointer, which uses every field of the struct it points to and of
// the struct that holds: the host's U1000 records the body flagged, so it leaves the standing set of the test
// variant, `gate [gate.test]`, in windows's build.
func address(value pointer) unsafe.Pointer {
	// Unsafe: the conversion is the fixture's point, and nothing reads through the pointer.
	return unsafe.Pointer(value)
}

// answered stands in windows's build of the test variant beside Answer, a body of a _test.go file whose record is
// usable.
func answered() string { return Answer() }

// TestAnswer keeps answered and address used.
func TestAnswer(test *testing.T) {
	test.Parallel()
	if answered() != "a" || address(nil) != nil {
		test.Fatal("Answer is not a")
	}
}
