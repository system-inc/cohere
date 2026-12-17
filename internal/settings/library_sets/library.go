package library_sets

import (
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Library is one library set to write: the set's file under internal/settings/sets, the library's name as a reason
// says it, a file of the library's from its own root that every consumer chain is resolved on, and its consumers.
type Library struct {
	SetFile            string
	Name               string
	RepresentativeFile string
	Consumers          []Consumer
}

// SetName is the library set's name as `extends` names it: `cohere:system-inc/nexus`.
func (library Library) SetName() string {
	return settings_file.SetPrefix + strings.TrimSuffix(library.SetFile, ".json")
}
