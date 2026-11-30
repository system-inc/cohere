//go:build darwin || linux

package guard

import "testing"

// The overlay guards read their parent's command line with no child of their own, so they still read it under a PATH
// that holds nothing, as an integration's keyed run gives them: a ps child found nothing there and refused nothing.
// Not parallel: it empties this process's PATH with test.Setenv.
func TestTheOverlayGuardsReadTheirParentWithNoChild(test *testing.T) {
	test.Setenv("PATH", "")
	parent, commandError := parentCommandLine()
	if commandError != nil || parent == "" {
		test.Fatalf("with no PATH, the parent's command line read %q, %v", parent, commandError)
	}
}
