package library_sets

import (
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Library is one library set to write: the set's file under internal/settings/sets, the library's name as a reason
// says it, a file of the library's from its own root that every consumer chain is resolved on, and those chains.
type Library struct {
	SetFile            string
	Name               string
	RepresentativeFile string
	Consumers          []ConsumerChain
	// OwnSettingsFile is the settings file the library's own root keeps, `Cohere.ts`, or empty when it keeps none. A
	// library that keeps one says its own debt there, as a consumer does, so its set holds every rule of the union and
	// no Offs row may name it: an off copied into its set would turn the rule off where its own file holds it on.
	OwnSettingsFile string
}

// SetName is the library set's name as `extends` names it: `cohere:system-inc/nexus`.
func (library Library) SetName() string {
	return settings_file.SetPrefix + strings.TrimSuffix(library.SetFile, ".json")
}
