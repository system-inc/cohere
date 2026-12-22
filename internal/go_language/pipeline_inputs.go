package go_language

import (
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// inputsRecord is the run's inputs record (contract.InputsRecord says what it is for and the rule it holds): what
// the load read, which load.Inputs names, and what describing the project read before it to decide which files are
// ours and which rules run. That is the root's go.work and go.mod, the settings file, the settings the
// ignorePatterns came from with every file they extend and each Cohere.ts looked for on the way there, each file of
// ours that could not be read (named as a file, so a replay that cannot read it either runs cold), and what the
// census reads git's
// ignore rules from: the nearest repository at or above the root, so each directory above the root and below it
// has no `.git`; that repository's `.git` when it is a file, a worktree's or a submodule's pointer to its git
// directory; its info/exclude, a worktree's being the one in the common directory it shares; and a `.gitignore` in
// each directory from the repository down to the root and in each directory the load names inside the repository.
// git's global excludes file is not one: the census never reads it (see package gitignore). The census also reads
// the repository's index, since a path git tracks is never ignored, and at a go.work root for its gitlinks too, so
// the index is named, there or absent, and when there, named again under TrackedIgnored with the repository and the
// root below it, so the driver keys it on what it decides for the census rather than on bytes git rewrites on
// every `git status` (#m1daxxk).
//
// The rules read more: staticcheck's config analyzer reads a staticcheck.conf in each analyzed package's directory
// and every directory above it, to the filesystem's root, so each is named, there or absent.
//
// In a run of every build the record is every build's (#e4b08k7): each build's load is named, and the directories of
// the files each build compiled are read for staticcheck.conf, so a replay misses when anything any build read moves.
//
// A run that checked a placed package names what it read in its module (#hkd0np1, placedInputs): its load's reads at
// the paths on the disk, its files, its module's go.mod, the directories its patterns listed, and its directory,
// which no disk holds, as absent. Its package is analyzed at that directory and its files read for staticcheck.conf
// where they are, so the directories above it and each file's directory are read for staticcheck.conf too.
func (pipeline *pipeline) inputsRecord(loaded *load.Loaded) contract.InputsRecord {
	files := map[string]bool{}
	absent := map[string]bool{}
	directories := map[string]bool{}
	// In a run of every build each build's load is named beside the host's (#e4b08k7): another build reads files the
	// host's never does, the standard library's and a module's that only its platform builds among them, and its
	// verdict is the run's as much as the host's is, so a replay keyed on the host's load alone would serve a stale
	// verdict after an edit to one of them. A placed package's load, and what resolving it read, are named alike.
	for _, inputs := range slices.Concat([]load.Inputs{loaded.Inputs()}, pipeline.buildInputs(),
		pipeline.placedInputs()) {
		for _, file := range inputs.Files {
			files[file] = true
		}
		for _, path := range inputs.Absent {
			absent[path] = true
		}
		for _, directory := range inputs.Directories {
			directories[directory] = true
		}
	}
	fileOrAbsent := func(path string) {
		cleaned := filepath.Clean(path)
		if _, statError := os.Lstat(cleaned); statError == nil {
			files[cleaned] = true
			return
		}
		absent[cleaned] = true
	}

	root := pipeline.described.workspace.Root
	fileOrAbsent(filepath.Join(root, "go.work"))
	fileOrAbsent(filepath.Join(root, "go.mod"))
	if pipeline.request.lintConfiguration != "" {
		fileOrAbsent(pipeline.request.lintConfiguration)
	} else {
		// Each name the governing settings file may have, and each name in every folder on the way up to it, so the
		// other one appearing, or one in a plain folder, which is refused, misses the replay (#r1wsj43). An error is a
		// refusal Load already ended the run on, so it is never met here, and the root's own names stand for it.
		candidates, candidatesError := settings.Candidates(pipeline.request.root)
		if candidatesError != nil {
			candidates = settings_file.CandidatesIn(pipeline.request.root)
		}
		for _, candidate := range candidates {
			fileOrAbsent(candidate)
		}
	}
	// The settings the census's ignorePatterns came from, which may lie above the root and extend others, and each
	// Cohere.ts it looked for between them and found absent (project.IgnoresFor, #en9z6vh).
	for _, file := range pipeline.described.ignoreReads.Files {
		fileOrAbsent(file)
	}
	for _, path := range pipeline.described.ignoreReads.Absent {
		fileOrAbsent(path)
	}
	for _, file := range pipeline.described.assemblyReads {
		fileOrAbsent(file)
	}
	for _, unreadable := range pipeline.described.unreadable {
		files[filepath.Clean(unreadable.File)] = true
	}
	// The overlay the go flags name and each of its members' replacements, which the census read (#b5shc3f), so a
	// replay misses when either moves, and each member's virtual name, absent, since a file there refuses the run
	// (project.ReadFlagsOverlay).
	if pipeline.described.flagsOverlay.File != "" {
		fileOrAbsent(pipeline.described.flagsOverlay.File)
		for _, file := range pipeline.described.flagsOverlay.Files {
			fileOrAbsent(file.Real)
			fileOrAbsent(file.Virtual)
		}
		// Each entry outside the workspace's modules too, the file on the disk and its replacement, which go compiles
		// in its place, so a replay misses when either moves (#81c012z).
		for _, file := range pipeline.described.flagsOverlay.Outside {
			fileOrAbsent(file.Virtual)
			if file.Real != "" {
				fileOrAbsent(file.Real)
			}
		}
	}

	// The directories the census's ignore rules are read down through, from the root up to the repository's.
	var above []string
	repository := ""
	var trackedIgnored []contract.TrackedIgnoredScope
	for directory := filepath.Clean(root); ; directory = filepath.Dir(directory) {
		above = append(above, directory)
		marker := filepath.Join(directory, ".git")
		information, statError := os.Lstat(marker)
		if statError == nil {
			repository = directory
			if !information.IsDir() {
				files[marker] = true
			}
			if excludePath, _ := gitignore.ExcludeFileOf(marker, information.IsDir()); excludePath != "" {
				fileOrAbsent(excludePath)
			}
			index := filepath.Clean(gitignore.IndexFile(marker, information.IsDir()))
			fileOrAbsent(index)
			// The census asks the index only which of the files below the root the ignore rules exclude are tracked,
			// and a go.work root which of its paths are gitlinks, so the index is keyed on that, below the root.
			scope, relativeError := filepath.Rel(directory, filepath.Clean(root))
			if files[index] && relativeError == nil {
				if scope == "." {
					scope = ""
				}
				trackedIgnored = append(trackedIgnored,
					contract.TrackedIgnoredScope{Index: index, Root: directory, Scope: filepath.ToSlash(scope)})
			}
			break
		}
		absent[marker] = true
		if filepath.Dir(directory) == directory {
			break
		}
	}
	if repository != "" {
		for _, directory := range above {
			fileOrAbsent(filepath.Join(directory, ".gitignore"))
		}
		for _, directory := range slices.Sorted(maps.Keys(directories)) {
			// A `.gitignore` appearing here changes the directory's listing, which is named already, so only one
			// that is there is named, as a file.
			if !insideScope(directory, []string{repository}) {
				continue
			}
			ignoreFile := filepath.Join(directory, ".gitignore")
			if _, statError := os.Lstat(ignoreFile); statError == nil {
				files[ignoreFile] = true
			}
		}
	}

	analyzedDirectories := map[string]bool{}
	for _, analyzed := range loaded.Packages {
		if analyzed.Dir != "" {
			analyzedDirectories[filepath.Clean(analyzed.Dir)] = true
		}
	}
	// Another build analyzes a package of ours the host's never loads when every file of it is one only that build
	// compiles, so the directory of each file it compiled is one the rules read staticcheck.conf from too.
	for _, run := range pipeline.buildRuns {
		for file := range run.compiled {
			analyzedDirectories[filepath.Dir(filepath.Clean(file))] = true
		}
	}
	// A placed package is analyzed at its directory, while the config analyzer starts from the directory of its first
	// file on the disk, so each is read from. Its directory is named absent (placedInputs), and a staticcheck.conf
	// there would have to create it, so its chain is named from its module's directory up.
	for _, placed := range pipeline.described.placed {
		analyzedDirectories[placed.ModuleDirectory] = true
		for _, file := range placed.Files {
			analyzedDirectories[filepath.Dir(file.Real)] = true
		}
	}
	for start := range analyzedDirectories {
		for directory := start; ; directory = filepath.Dir(directory) {
			fileOrAbsent(filepath.Join(directory, "staticcheck.conf"))
			if filepath.Dir(directory) == directory {
				break
			}
		}
	}

	return contract.InputsRecord{
		Files:          slices.Sorted(maps.Keys(files)),
		Directories:    slices.Sorted(maps.Keys(directories)),
		Absent:         slices.Sorted(maps.Keys(absent)),
		TrackedIgnored: trackedIgnored,
	}
}

// buildInputs is what every build beside the host's loaded, in the order the merge was handed them, and nil for a run
// of one build, each waited for here, since each build's load collected its inputs beside it (load.Loaded.Inputs).
// The host's run is first in pipeline.buildRuns and carries the host's load's inputs, which the record names already.
func (pipeline *pipeline) buildInputs() []load.Inputs {
	if len(pipeline.buildRuns) < 2 {
		return nil
	}
	inputs := make([]load.Inputs, 0, len(pipeline.buildRuns)-1)
	for _, run := range pipeline.buildRuns[1:] {
		inputs = append(inputs, run.inputs())
	}
	return inputs
}
