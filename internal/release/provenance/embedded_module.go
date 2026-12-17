package provenance

import (
	"regexp"
	"runtime/debug"
	"strings"
)

// coherePath is the path of cohere's own module, which a program that embeds cohere requires.
const coherePath = "github.com/system-inc/cohere"

// embeddedModule is cohere's own module as a program that embeds it was built with it, which is the only build info
// that names cohere's version, sum and commit there: the build's `vcs.revision` and `vcs.modified` are the host's.
type embeddedModule struct {
	// Version is the module's version in the host's go.mod, a tag or a pseudo-version, "(devel)" or "" for a local
	// directory it was replaced by.
	Version string
	// Sum is the module's go.sum hash, empty for a directory it was replaced by.
	Sum string
	// Commit is the commit a pseudo-version names, twelve hex characters, empty for a tag or a directory.
	Commit string
	// Modified is whether the version says it was built from a tree with uncommitted changes (`+dirty`).
	Modified bool
}

// pseudoVersionCommit matches the end of a pseudo-version, `-` and the twelve-character commit, with Go's `+dirty`.
var pseudoVersionCommit = regexp.MustCompile(`-([0-9a-f]{12})(\+dirty)?$`)

// embeddedModuleOf is cohere's module in information, and whether the build is a host's: false when cohere's own
// module is the main one, or the build info names none, where the build's own VCS settings are cohere's.
func embeddedModuleOf(information *debug.BuildInfo) (embeddedModule, bool) {
	if information == nil || information.Main.Path == coherePath || information.Main.Path == "" {
		return embeddedModule{}, false
	}
	for _, dependency := range information.Deps {
		if dependency.Path != coherePath {
			continue
		}
		// A replacement is the module the host built.
		if dependency.Replace != nil {
			dependency = dependency.Replace
		}
		module := embeddedModule{Version: dependency.Version, Sum: dependency.Sum}
		if matched := pseudoVersionCommit.FindStringSubmatch(dependency.Version); matched != nil {
			module.Commit = matched[1]
			module.Modified = matched[2] != ""
		}
		return module, true
	}
	return embeddedModule{}, false
}

// line is how the provenance names cohere's module as a host built it, empty when it was not.
func (module embeddedModule) line() string {
	return strings.TrimSpace(coherePath + " " + module.Version + " " + module.Sum)
}
