package driver

import "github.com/system-inc/cohere/internal/settings/settings_file"

// searchSwiftProject is whether the settings file in directory governs a Swift project, asked by a run that has no
// discovery to answer it, through the walk that honours the ignores every reader of the repository honours: the
// governing chain's ignorePatterns and git's rules (settings_file.SearchSwiftProject, #r1wsj43). What the walk read is
// declared to the run cache, so deleting the last Package.swift it found, or ignoring its folder, misses a replay of
// a run whose swift block it justified, and the next run refuses the block.
//
// Mutates: invocation the walk's directories, ignore files and index are inputs of its run cache
func searchSwiftProject(invocation *cohereInvocation, directory string) (bool, error) {
	ignorePatterns, rootIgnorePatternsError := rootIgnorePatterns(directory)
	if rootIgnorePatternsError != nil {
		return false, rootIgnorePatternsError
	}
	search, searchError := settings_file.SearchSwiftProject(directory, ignorePatterns)
	if searchError != nil {
		return false, searchError
	}
	declareListedWalk(invocation, search.Directories, search.IgnoreFiles,
		trackedIgnoredIndex{index: search.Index, root: search.IndexRoot, scope: search.IndexScope})
	return search.Governs, nil
}
