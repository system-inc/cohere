package standing_facts

import (
	"slices"

	"github.com/system-inc/cohere/internal/go_language/fact_reach"
)

// deprecationUsers is the host's side of the package with the users a deprecation has beside the bodies that use its
// object, for each object named for its deprecation. SA1019 judges a whole declaration, so it reads a deprecation in
// two places no body's uses hold: of what the declaration's signature names (#wzrvyyh), and of the function a use sits
// in, which may use deprecated objects when it is deprecated itself (deprecated_use's judge, #7v2bzvd). So one that
// differs takes out the bodies whose signature names the object, and a function's own body, not only the bodies that
// use it. Every other read is the host's.
type deprecationUsers struct {
	fact_reach.Host

	// named are the objects named for their deprecation, one the build could not read among them, by key.
	named map[fact_reach.Object]bool

	// declaring are the places that declare each of the package's own functions among named, by its key.
	declaring map[fact_reach.Object][]fact_reach.Place
}

// NamedForDeprecation is whether named is an object named for its deprecation, one that differs or one the build could
// not read. It is exported for the askers that never stand, which leave for an object's deprecation where they leave
// for nothing else of it.
func NamedForDeprecation(named fact_reach.Named) bool {
	return named.Reason == deprecationReason || named.Reason == unknownReason(deprecationReason)
}

// keepNamed keeps among named each object of differing, namings of pushed facts (pushedFacts.differing), that is named
// for its deprecation.
func (source deprecationUsers) keepNamed(differing []fact_reach.Named) {
	for _, each := range differing {
		if NamedForDeprecation(each) {
			source.named[each.Object] = true
		}
	}
}

// Users are the host's users of object, and, where it was named for its deprecation, the bodies whose signature names
// it and the places that declare it.
func (source deprecationUsers) Users(object fact_reach.Object) []fact_reach.Place {
	users := source.Host.Users(object)
	if !source.named[object] {
		return users
	}
	return slices.Concat(users, source.SignatureUsers(object), source.declaring[object])
}
