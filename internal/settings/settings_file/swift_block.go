package settings_file

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The `swift` block is cohere-swift's, which reads it itself
// (swift_language/Sources/CohereSwift/Command/RuleConfiguration.swift), from the Cohere.ts beside the
// project's root or the one --lint-configuration names, and refuses what it does not read. That reader takes one
// file and never follows `extends`, so this loader leaves the block's insides alone and refuses only a block
// no Swift run would ever read, naming the file: a block that loads and configures nothing is the silent
// drop CheckTopLevelKeys exists to stop.

// swiftBlockKey is the top-level key cohere-swift reads.
const swiftBlockKey = "swift"

// CheckSwiftBlockPlacement refuses a swift block in a file cohere-swift never reads as its settings: a
// base another file extends, or a set cohere carries.
//
// Called from settings_chain.ReadLayers rather than from the lint configuration's loadLayers beside the other keys a
// base may not carry, because a Swift-only run never loads a lint configuration: the only read of its settings this
// side of the linter is discovery's, through settings_chain.IgnorePatternsOf, so a check made only on Load would never
// run where it matters most.
//
// chain is the files extending this one, nearest last, so a file read as a base has a non-empty chain.
func CheckSwiftBlockPlacement(path string, chain []string, present map[string]bool) error {
	if !present[swiftBlockKey] {
		return nil
	}
	if IsSet(path) {
		return fmt.Errorf("rule set %s declares \"swift\": cohere-swift reads its block from a settings file "+
			"on disk, beside a Swift project or named by --lint-configuration, never from a set, so the block would "+
			"configure nothing", path)
	}
	if len(chain) > 0 {
		return fmt.Errorf("lint config %s declares \"swift\", and it is extended by %s: cohere-swift reads its "+
			"block from one file and never follows \"extends\", so the block would configure nothing. Move it to "+
			"the settings file beside the Swift project", path, chain[len(chain)-1])
	}
	return nil
}

// CheckSwiftBlockHasAReader refuses a swift block in the settings file at path when the file governs no Swift
// project, since then no Swift run reads it: each file is judged by the Cohere.ts at its repository's root
// (#r1wsj43), so a root's swift block configures a Swift package anywhere below it in its repository, and the driver
// hands that package the root's file. governsSwiftProject answers whether one exists, asked only of a file that
// declares the block: from the projects discovery found, where the run has them, or else SearchSwiftProject's walk.
// A file with no swift block, or one that does not parse, is left to the loader.
//
// The rule lives here, with the key, but the command decides when to ask, and asks only of a settings file
// the command line did not name. cohere-swift reads the file --lint-configuration names wherever it sits, so a
// named file away from any Swift project is still read by every Swift run handed it. The loader cannot tell a
// named file from the one found beside a project, and refusing every file away from a Swift project would
// refuse that one wrongly.
func CheckSwiftBlockHasAReader(path string, governsSwiftProject func() (bool, error)) error {
	contents, readError := Read(path)
	if readError != nil {
		return fmt.Errorf("reading lint config %s: %w", path, readError)
	}
	var keyed map[string]json.RawMessage
	if json.Unmarshal(contents, &keyed) != nil {
		return nil
	}
	if _, declared := keyed[swiftBlockKey]; !declared {
		return nil
	}
	governs, governsSwiftProjectError := governsSwiftProject()
	if governsSwiftProjectError != nil {
		return governsSwiftProjectError
	}
	if governs {
		return nil
	}
	return fmt.Errorf("lint config %s declares \"swift\", and %s holds no Swift project at or below it in its "+
		"repository (a Package.swift, a project.yml, or exactly one .xcodeproj): cohere-swift reads the block only "+
		"from the settings file at the root of a Swift project's repository, or the one --lint-configuration names, "+
		"so nothing would read it. Move it to the settings file of the repository the Swift project is in, or "+
		"remove it", path, filepath.Dir(path))
}

// SearchSwiftProject reports whether a Swift project sits at directory, a settings file's, or in a folder below it
// that the same file governs and the run reads (#r1wsj43), the question CheckSwiftBlockHasAReader asks when no
// discovery answered it. ignorePatterns are the governing chain's, relative to directory.
//
// It is the walk discovery makes (WalkGoverned), with the same meaning: a directory git's rules leave out is never
// entered, and a project whose marker ignorePatterns match is no project, so a Package.swift under an ignored folder
// never justifies a swift block. It stops at the first project it meets, nearest first, and returns what it read on
// the way.
func SearchSwiftProject(directory string, ignorePatterns []string) (GovernedWalk, error) {
	return WalkGoverned(directory, ignorePatterns, func(listed GovernedDirectory) bool {
		return holdsSwiftProject(listed.Path, listed.Entries, listed.IgnoredByPatterns)
	})
}

// holdsSwiftProject reports whether directory, whose entries are given, is a Swift project's root by the linter's own
// rule (documentation/contract/Contract.md, the invocation): a regular file Package.swift, or a regular file
// project.yml, or exactly one entry ending .xcodeproj, a bundle the linter counts whatever its type. Two .xcodeproj the
// fix pass refuses, so they are no project. A marker ignored says, by its name, is the ignorePatterns' and counts for
// nothing, as discovery refuses such a marker rather than run it.
func holdsSwiftProject(directory string, entries []os.DirEntry, ignored func(marker string) bool) bool {
	for _, name := range []string{"Package.swift", "project.yml"} {
		if ignored(name) {
			continue
		}
		if information, statError := os.Stat(
			filepath.Join(directory, name),
		); statError == nil && information.Mode().IsRegular() {
			return true
		}
	}
	bundles := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".xcodeproj") && !ignored(entry.Name()) {
			bundles++
		}
	}
	return bundles == 1
}
