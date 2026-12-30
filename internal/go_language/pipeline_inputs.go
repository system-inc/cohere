package go_language

import (
	"maps"
	"os"
	"path/filepath"
	"slices"

	"honnef.co/go/tools/config"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/settings"
	"github.com/system-inc/cohere/internal/go_language/staticcheck_configuration"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// inputsRecord is the run's inputs record (contract.InputsRecord says what it is for and the rule it holds): what
// the load read, which load.Inputs names, and what the run read around it to decide which files are ours, which rules
// run and which generated files are judged.
//
// Reading the workspace, taking its census and looking for a generated file's generator name what they ask the disk as
// they ask it (describedProject.diskReads), so nothing here lists it again: the root's go.work and go.mod, every
// directory a module's walk listed, at its real path, and for each repository a module lies in, not the root's alone,
// its ignore files, its info/exclude, its index and every `.git` looked for on the way to it. git's global excludes
// file is not one: the census never reads it (see package gitignore). An index is named again under TrackedIgnored with
// the repository and the directory walked, so the driver keys it on what it decides for the census rather than on
// bytes git rewrites on every `git status` (#m1daxxk).
//
// Beside them are the settings file, the settings the ignorePatterns came from with every file they extend and each
// Cohere.ts looked for on the way there, and each file of ours that could not be read, named as a file, so a replay
// that cannot read it either runs cold.
//
// The rules read more: staticcheck's config analyzer reads a staticcheck.conf in each analyzed package's directory,
// or where a `//line` directive above its package clause says the file is, and every directory above it, to the
// filesystem's root, so each is named, there or absent.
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
	asked := pipeline.described.diskReads.Named()
	for _, file := range asked.Files {
		files[file] = true
	}
	for _, path := range asked.Absent {
		absent[path] = true
	}
	for _, directory := range asked.Directories {
		// go writes the build cache during the run, so a listing in one inside a module would never replay, as the
		// load's own directories leave it out (load.Inputs).
		if !staticcheck_configuration.InBuildCache(filepath.Join(directory, "entry")) {
			directories[directory] = true
		}
	}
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
	// The build files that kept a name from a rename, so a replay that would refuse it again misses once one moves.
	for _, file := range pipeline.renameKeptBy {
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

	// Where the config analyzer starts from for each analyzed package, as its key reads it (clauseFiles): its
	// files' directories, and where a `//line` above a package clause says one is.
	var starts []string
	for _, analyzed := range loaded.Packages {
		if analyzed.Dir != "" {
			starts = append(starts, filepath.Clean(analyzed.Dir))
		}
		starts = append(starts, pipeline.clauses.configurationStarts(analyzed.GoFiles, analyzed.OtherFiles)...)
	}
	// Another build analyzes a package of ours the host's never loads when every file of it is one only that build
	// compiles, so the directory of each file it compiled is one the rules read staticcheck.conf from too.
	for _, run := range pipeline.buildRuns {
		starts = append(starts, pipeline.clauses.configurationStarts(slices.Sorted(maps.Keys(run.compiled)), nil)...)
	}
	// A placed package is analyzed at its directory, while the config analyzer starts from the directory of its first
	// file on the disk, so each is read from. Its directory is named absent (placedInputs), and a staticcheck.conf
	// there would have to create it, so its chain is named from its module's directory up.
	for _, placed := range pipeline.described.placed {
		starts = append(starts, placed.ModuleDirectory)
		for _, file := range placed.Files {
			starts = append(starts, filepath.Dir(file.Real))
		}
	}
	for _, directory := range configurationDirectories(starts) {
		fileOrAbsent(filepath.Join(directory, config.ConfigName))
	}

	// A path in a directory whose listing is named needs no entry of its own to be absent: its appearing moves the
	// listing. One in a directory only probed keeps its own, since nothing there watches the listing.
	maps.DeleteFunc(absent, func(path string, _ bool) bool { return directories[filepath.Dir(path)] })
	trackedIgnored := make([]contract.TrackedIgnoredScope, 0, len(asked.IndexWalks))
	for _, walk := range asked.IndexWalks {
		scope, relativeError := filepath.Rel(walk.Repository, walk.Directory)
		if relativeError != nil {
			// Keyed on its bytes, as an index not named here is.
			continue
		}
		if scope == "." {
			scope = ""
		}
		trackedIgnored = append(trackedIgnored,
			contract.TrackedIgnoredScope{Index: walk.Index, Root: walk.Repository, Scope: filepath.ToSlash(scope)})
	}

	return contract.InputsRecord{
		Files:       slices.Sorted(maps.Keys(files)),
		Directories: slices.Sorted(maps.Keys(directories)),
		Probed: slices.DeleteFunc(asked.Probed, func(directory string) bool {
			return directories[directory]
		}),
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
