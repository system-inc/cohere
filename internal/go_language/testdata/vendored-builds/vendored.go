// Package vendored joins two parts of a path with the separator each platform uses, after a vendored module's
// greeting. Its module vendors its dependency, so go list -m -json all refuses under vendor mode, the lister's state
// fails, and every load lists by go list (#6tj6hxk). A file of separator only windows builds, so a run that checks
// every build the files name checks two, and its tests import a vendored package nothing else does, so each listing
// lists it by name in a second go list.
package vendored

import (
	"example.com/dependency/greeting"

	"example.com/vendored/internal/separator"
)

// Joined is first and second joined by the platform's separator, after the vendored greeting.
func Joined(first string, second string) string {
	return greeting.Greeting() + first + separator.Separator + second
}
