package directives

import (
	"slices"
	"testing"
)

// Every honored spelling is seen in a text, in each of its shapes, so no file that holds a directive is passed over.
func TestMayHoldSeesEverySpelling(test *testing.T) {
	test.Parallel()
	for _, spelling := range slices.Concat(disableDirectives, enableDirectives) {
		for _, comment := range []string{
			"/* " + spelling + " */",
			"// " + spelling,
			"/*\n * " + spelling + "-line a\n */",
		} {
			if !MayHold("a();\n" + comment + "\nb();\n") {
				test.Errorf("%q isn't seen", comment)
			}
		}
	}
	if MayHold("const disable = 1; // enable\n") {
		test.Error("a text with no spelling is said to hold one")
	}
}

// A spelling with another tail, or with none, is searched for by what it has.
func TestTailsOf(test *testing.T) {
	test.Parallel()
	got := tailsOf([]string{"a-disable", "b-disable", "c-off", "quiet"})
	if want := []string{"-disable", "-off", "quiet"}; !slices.Equal(got, want) {
		test.Errorf("tails %q, want %q", got, want)
	}
}
