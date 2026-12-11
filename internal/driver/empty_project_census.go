package driver

import (
	"fmt"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// checkEmptyProject refuses an empty project, a config the compiler says matched no input (TS18003), when the
// directory holds TypeScript or JavaScript files after cohere's own ignores. The compiler's word says only that the
// config's include, files and exclude matched nothing, not that there is no file of the language: an include with a
// typo, or an exclude that takes every file, leaves files unchecked beneath a green run. So the project passes as
// one with no file only when discovery's census finds none under its root that nothing ignores and no nested program
// owns, and otherwise fails naming how many the config left out.
func checkEmptyProject(invocation *cohereInvocation, location projectLocation) error {
	ignoreEntries, ignoreEntriesError := rootIgnoreEntries(location.Root)
	if ignoreEntriesError != nil {
		return ignoreEntriesError
	}
	census, discoverProjectsError := walkProjects(
		location.Root,
		settings_file.IgnorePatternsFrom(ignoreEntries),
		keptForTypes(ignoreEntries),
	)
	if discoverProjectsError != nil {
		return discoverProjectsError
	}
	left := census.typeScriptFilesOwnedByRoot()
	// Only here are the `.a` files opened, on an empty project's run alone: discovery runs on every run and reads none.
	for _, candidate := range census.adamicCandidatesOwnedByRoot() {
		if !isStaticArchive(candidate) {
			left++
		}
	}
	// A run that passes here is recorded, and replayed while its inputs hold. What it concluded was read from every
	// directory the census walked, and from the `.a` files it opened, so a file added to one of those must miss the
	// recording: they are declared as the format walk's are (declareFormatWalk).
	if left == 0 && invocation.runCache != nil {
		invocation.runCache.extraDirectories = append(invocation.runCache.extraDirectories, census.Walked...)
		invocation.runCache.extraFiles = append(invocation.runCache.extraFiles, census.adamicCandidatesOwnedByRoot()...)
	}
	if left > 0 {
		return fmt.Errorf(
			"the config matched no file, but %s under %s: check its include, files and exclude",
			counted(left, "TypeScript file is", "TypeScript files are"),
			location.Root,
		)
	}
	return nil
}

// keptForTypes answers whether a path some ignore entry matches is still type-checked: a `"check": "Types"` entry
// matches it and no entry that leaves it wholly unchecked does. Such a file is no less a TypeScript file left out by
// an empty project's config.
func keptForTypes(entries []settings_file.IgnoreEntry) func(string) bool {
	var typesPatterns []string
	var wholePatterns []string
	for _, entry := range entries {
		if entry.Check == settings_file.IgnoreCheckTypes {
			typesPatterns = append(typesPatterns, entry.Pattern)
		} else {
			wholePatterns = append(wholePatterns, entry.Pattern)
		}
	}
	return func(filePath string) bool {
		return settings_file.MatchAny(typesPatterns, filePath) && !settings_file.MatchAny(wholePatterns, filePath)
	}
}
