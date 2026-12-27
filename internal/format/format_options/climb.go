package format_options

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Climb is one directory the walk up asked for settings, what it found there, and the climb from the directory above,
// nil where the walk ended. Every other name it asks for wasn't there, since finding one is a refusal that ends the
// run. Each directory of a tree has one, so it says what it found and no more.
type Climb struct {
	directory     string
	holdsSettings bool
	holdsManifest bool
	isRepository  bool
	above         *Climb
}

// refusedNames is the base name of each file whose presence in a directory the walk up refuses: settings by a name
// cohere has retired, and Prettier config. A package.json is refused only for what it says.
var refusedNames = func() []string {
	names := slices.Clone(prettierConfigurationFiles)
	for _, retired := range settings_file.Retired {
		names = append(names, retired.OldName)
	}
	return names
}()

// LookedForAbove is each file the walk up asked for in a directory above root: those that were there, whose contents
// decide the options, and those that weren't, any of which would decide them by appearing. A `.git` that was there is
// in neither, since nothing written inside one moves where the walk ends.
func (climb *Climb) LookedForAbove(root string) (read []string, missing []string) {
	below := strings.TrimSuffix(root, string(filepath.Separator)) + string(filepath.Separator)
	for step := climb; step != nil; step = step.above {
		if step.directory == root || strings.HasPrefix(step.directory, below) {
			continue
		}
		say := func(name string, isThere bool) {
			path := filepath.Join(step.directory, name)
			if isThere {
				read = append(read, path)
			} else {
				missing = append(missing, path)
			}
		}
		say(settings_file.FileName, step.holdsSettings)
		say("package.json", step.holdsManifest)
		if !step.isRepository {
			say(".git", false)
		}
		for _, name := range refusedNames {
			say(name, false)
		}
	}
	return read, missing
}
