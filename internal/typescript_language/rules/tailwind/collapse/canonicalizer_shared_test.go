package tailwind

import "testing"

// Every ask for a class index whose build panics panics, so each rule that needs it is named as crashed and none reads
// a missing index (#hx41vaa). A canonicalizer over no design system is the crash.
func TestAClassIndexThatPanickedPanicsForEveryAsker(test *testing.T) {
	test.Parallel()
	shared := newCanonicalizerShared(nil)
	for _, asker := range []string{"first", "second"} {
		func() {
			defer func() {
				if recover() == nil {
					test.Errorf("the %s ask was answered, want it to panic as the build did", asker)
				}
			}()
			shared.classIndex()
		}()
	}
}
