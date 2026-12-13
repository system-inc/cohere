package driver

import "github.com/system-inc/cohere/internal/format/format_files"

// formatUniverse is every file the default format scope is drawn from: what the formatter handles in
// the repository the run writes, and nowhere else.
//
// It stops at the repository's own boundary. Each submodule the repository declares is formatted by the
// nested pass instead (checkNestedRepositories), walked as a run rooted there walks it, against its own
// format record, and left out when the root's ignorePatterns name it (#s1jv8bs).
type formatUniverse struct {
	// root is the repository's own walk; its nested repositories are named and not walked.
	root format_files.Enumeration

	files []string
}

// describe says what the universe walked, in the words describeEnumeration uses for one walk.
func (universe formatUniverse) describe() string {
	return describeEnumeration(universe.root, len(universe.root.Files))
}
