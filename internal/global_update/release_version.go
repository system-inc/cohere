package global_update

import (
	"strconv"
	"strings"
)

// releaseVersion is a plain release version, major.minor.patch, compared by number so 0.2.10 is above 0.2.9.
type releaseVersion struct {
	major, minor, patch uint64
}

// parseVersion reads a plain major.minor.patch, and reports false for anything else, a prerelease like 0.3.0-rc.1
// or build metadata among them, which the updater never installs.
func parseVersion(text string) (releaseVersion, bool) {
	parts := strings.Split(text, ".")
	if len(parts) != 3 {
		return releaseVersion{}, false
	}
	var numbers [3]uint64
	for index, part := range parts {
		// ParseUint alone would take a leading sign, so each part is held to digits first.
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return releaseVersion{}, false
		}
		number, parseError := strconv.ParseUint(part, 10, 64)
		if parseError != nil {
			return releaseVersion{}, false
		}
		numbers[index] = number
	}
	return releaseVersion{major: numbers[0], minor: numbers[1], patch: numbers[2]}, true
}

// above reports whether this version is a later release than other.
func (candidate releaseVersion) above(other releaseVersion) bool {
	if candidate.major != other.major {
		return candidate.major > other.major
	}
	if candidate.minor != other.minor {
		return candidate.minor > other.minor
	}
	return candidate.patch > other.patch
}
