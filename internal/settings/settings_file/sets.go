package settings_file

import (
	"strings"
)

// The rule sets cohere carries in the binary (internal/settings/sets). A configuration names one in `extends` as
// `cohere:<name>`, and the name is the file's path under internal/settings/sets without `.json`:
// `cohere:typescript`, `cohere:system-inc/structure`.

// SetPrefix marks an `extends` entry as a rule set cohere carries rather than a path. Never a path:
// no file a project could write is named with it, so the two readings cannot collide.
const SetPrefix = "cohere:"

// IsSet reports whether a source names an embedded rule set rather than a file on disk.
func IsSet(source string) bool {
	return strings.HasPrefix(source, SetPrefix)
}

// OurTierPrefix names the sets that make a configuration one of ours: `cohere:system-inc/structure`,
// `cohere:system-inc/base`.
const OurTierPrefix = SetPrefix + "system-inc/"

// InOurTiers reports whether a configuration's chain (its sources, as settings_chain.SourcesOf returns them) reaches
// one of our tier sets.
//
// One predicate for the two readers that change behavior on it (#bfxz13m). Inside our tiers the lint
// loader refuses an off or a departure with no reason, and the format resolver takes the format block
// from the Nexus tier alone. Outside them a project goes its own way: an off needs no reason and its
// own `format` block applies. Two predicates would let a project be strict for one reader and free for
// the other.
func InOurTiers(sources []string) bool {
	for _, source := range sources {
		if strings.HasPrefix(source, OurTierPrefix) {
			return true
		}
	}
	return false
}

// SourcesOnDisk returns the sources that are files, leaving out the embedded sets.
//
// For a caller that stats or watches what it was handed: a set has no file, and it changes only when
// cohere does, which every cache already keys on.
func SourcesOnDisk(sources []string) []string {
	onDisk := make([]string, 0, len(sources))
	for _, source := range sources {
		if !IsSet(source) {
			onDisk = append(onDisk, source)
		}
	}
	return onDisk
}
