package type_predicates

import (
	"go/types"
	"testing"
)

// A hidden field's kind is written, since the representation gives a field a literal leaves out the zero of its kind:
// a uintptr and an int of one size are alike in every other property, as a handle's type on two platforms is.
func TestAHiddenFieldsKindIsWritten(test *testing.T) {
	test.Parallel()
	sizes := types.SizesFor("gc", "amd64")
	handle, integer := Observe(types.Typ[types.Uintptr], sizes), Observe(types.Typ[types.Int], sizes)
	if handle == integer {
		test.Errorf("a uintptr and an int are both written %q", handle)
	}
}
