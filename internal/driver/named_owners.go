package driver

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// A run that names paths gives each to the project that owns it, by the rule a run naming none uses (#sx0kc64). It
// once built the tsconfig the walk up located and nothing else, so one file had two answers: at a solution root,
// `files: []` with references, the build stopped on "matched no files" where a run naming no path checked the file
// in its own project, and a file the root excludes and a nested tsconfig includes read as outside the program where
// that run checked it in the nested one.
//
// So such a run discovers from the root a run naming none would, and resolves ownership as it does (ownership.go).
// A named file goes to the nearest tsconfig that includes it, and a named directory, or a file no tsconfig includes,
// to the nearest project that holds it, the one whose format walk would format it: its run formats the path and
// explains, as it always has, that its program leaves it out. When every path's owner is the located project, the
// run goes on in this process, exactly as before. Otherwise each owner checks its paths in a run of its own, as a
// discovered project does (runProjects), and the run exits with the worst of their codes. A path no TypeScript
// project holds, beside a solution tsconfig say, goes to the format project of the root when the run formats, as a
// run naming none would format it, and is explained as in no program here.
//
// A run the walk up located at a Go workspace or module or a Swift package routes too, since that root's JSON and
// Markdown are its format project's alone (#4wjhppw), and its own run reads its language and no other: `cohere
// --format-only policy/Shouting.json` at cohere's root once ran the Go project over that one file, which checked
// nothing and failed, where a run naming none formats it (#39znbsr). There a file the house formatter handles goes
// to its owner as above, and every other path, a Go or Swift file or a directory, stays the located project's, as it
// always did. A JSON or Markdown file the format project formats is checked whole, as discovery's run checks it.

// routesNamedPaths reports whether a run's named paths go to the projects that own them: a run the walk up located,
// that names paths, given no tsconfig, directory or child, nothing that answers about one project (narrowingFlags),
// no language choice, whose named run checks its one project (chooseNamedRunLanguages), and none of goOnlySwitches,
// which the run in this process refuses by name and a TypeScript project's run is never handed. Not one whose only
// path is its root, which is the bare run (#xd2q11d), judged as its project's whole run is.
func routesNamedPaths(
	invocation *cohereInvocation,
	given map[string]bool,
	arguments []string,
	location projectLocation,
	locateError error,
	choice languageChoice,
) bool {
	if len(arguments) == 0 || locateError != nil || given["directory"] ||
		invocation.environmentValue(projectKindVariable) != "" || choice != nil {
		return false
	}
	if slices.ContainsFunc(narrowingFlags, func(name string) bool { return given[name] }) {
		return false
	}
	for name := range goOnlySwitches {
		if given[name] {
			return false
		}
	}
	return !namesOnlyTheRoot(arguments, location.ArgumentBase, location.Root)
}

// namedPathsMayLeaveTheLocatedProject reports whether a named path could belong to a project other than the one the
// walk up located, which only discovery can answer. With no reference in the located tsconfig and no tsconfig.json
// between a named path and the root, the located project is the nearest that holds every path, so it owns each it
// includes, and one it leaves out no nearer project holds, which its run explains as it always has. That costs a byte
// search of one tsconfig and a stat for each directory between a path and the root, where discovery walks the
// repository and reads every tsconfig in it, so a repository of one project names paths at the cost it always did. A
// path outside the root is the located project's, as it always was.
//
// At a Go or Swift project's root only a file the house formatter handles can leave it, so a run naming Go or Swift
// files and directories alone never discovers, and costs what it always did.
func namedPathsMayLeaveTheLocatedProject(location projectLocation, arguments []string) bool {
	if location.Kind != projectKindTypeScriptProgram {
		return slices.ContainsFunc(arguments, func(name string) bool {
			return isFormattedFile(absoluteFrom(location.ArgumentBase, name))
		})
	}
	if mentionsReferences(location.ConfigurationFileName) {
		return true
	}
	root := filepath.Clean(location.Root)
	for _, name := range arguments {
		directory := absoluteFrom(location.ArgumentBase, name)
		if information, statError := os.Stat(directory); statError != nil || !information.IsDir() {
			directory = filepath.Dir(directory)
		}
		relative, relativePathError := filepath.Rel(root, directory)
		if relativePathError != nil || relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		for ; directory != root; directory = filepath.Dir(directory) {
			if isRegularFile(filepath.Join(directory, projectMarker)) {
				return true
			}
		}
	}
	return false
}

// checkNamedPathOwners gives each named path to the project that owns it and, unless that is the located project for
// every one, checks each owner's paths in a run of its own and reports them as one, with the merged exit code; checked
// is then true. Otherwise the run goes on in this process.
//
// lintConfigFileName is the lint config the command line named, absolute, or empty, and formats is whether the run
// formats, as checkDiscoveredProjects reads them. flags are the run's arguments less its paths, each owner's run
// getting them and its own paths after them, and arguments are the paths as they were typed.
func checkNamedPathOwners(
	invocation *cohereInvocation,
	location projectLocation,
	workingDirectory string,
	lintConfigFileName string,
	formats bool,
	flags []string,
	arguments []string,
) (int, bool, error) {
	if !namedPathsMayLeaveTheLocatedProject(location, arguments) {
		return 0, false, nil
	}
	root := discoveryRoot(location, nil, workingDirectory)
	ignoreEntries, rootIgnoreEntriesError := rootIgnoreEntries(root)
	if rootIgnoreEntriesError != nil {
		return 0, false, rootIgnoreEntriesError
	}
	found, discoverProjectsError := discoverProjects(root, settings_file.IgnorePatternsFrom(ignoreEntries))
	if discoverProjectsError != nil {
		return 0, false, discoverProjectsError
	}
	var resolveOwnershipError error
	if found.Ownership, resolveOwnershipError = resolveOwnership(&found); resolveOwnershipError != nil {
		return 0, false, resolveOwnershipError
	}
	// Nothing was read when discovery found one TypeScript program with no references, or none: there is no other
	// program for a path to belong to, and the located program's run answers for every path as it always has. A Go or
	// Swift project's root reads none and still has its format project.
	if location.Kind == projectKindTypeScriptProgram && found.Ownership.Reads == nil {
		return 0, false, nil
	}
	if formats && len(found.Projects) > 0 {
		found.addRootFormatProject()
	}

	located := found.locatedIndex(location)
	owned := map[int][]string{}
	var outside []string
	inProcess := located >= 0
	atProgram := location.Kind == projectKindTypeScriptProgram
	for _, name := range arguments {
		named := absoluteFrom(location.ArgumentBase, name)
		owner := namedPathOwner(found, named, located)
		// At a Go or Swift root, a path no other project takes stays the located project's, as it always was.
		if !atProgram && (owner < 0 || !isFormattedFile(named)) {
			owner = located
		}
		inProcess = inProcess && owner == located
		// The format project checks a format's file whole there, as discovery's run does, so only a language's file
		// it formats, which no program type-checks or lints, is in no program. At a TypeScript root its every path is.
		if owner < 0 || found.Projects[owner].Kind == projectKindFolder &&
			(atProgram || kindOfFile(named).flag != formatsFlagName) {
			outside = append(outside, name)
		}
		if owner >= 0 {
			owned[owner] = append(owned[owner], named)
		}
	}
	if inProcess {
		return 0, false, nil
	}
	everyPathOutside := len(outside) == len(arguments)
	if len(owned) == 0 {
		return 0, false, namedPathsOutsideEveryProgramError(found.Root, location.ArgumentBase, outside)
	}
	// On standard error, where a run says what it left unchecked, so every view says it. A run with nothing else to
	// check says it once, as its failure, after its format project's run.
	if len(outside) > 0 && !everyPathOutside {
		fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", sentence.Of("some of the named paths are in no "+
			"program here, so no type check or lint reads them: "+
			explainNamedPathsOutsideEveryProgram(found.Root, location.ArgumentBase, outside)))
		showWarning(invocation)
	}

	// The owners in discovery's order, so the report reads as a run naming none does, each named by the label that
	// keys what it yields.
	routed := found
	routed.Projects = nil
	routed.Folders = nil
	routed.NamedPaths = map[string][]string{}
	// The format project's run formats a path no program holds and reads green over it, so the verdict line takes its
	// gap from here: a run of a formatted file and nothing else once printed a green over no type check and no lint.
	routed.UncheckedNamedPaths = len(outside)
	routed.NoNamedPathChecked = everyPathOutside
	var routedPaths [][]string
	for index, project := range found.Projects {
		if paths, owns := owned[index]; owns {
			routed.Projects = append(routed.Projects, project)
			routedPaths = append(routedPaths, paths)
		}
	}
	// By the label each run goes by, since a Go workspace and the format project beside it share their directory's,
	// and keyed by that alone the format project's paths were the workspace's too.
	for index, label := range runLabels(routed.Projects) {
		routed.NamedPaths[label] = routedPaths[index]
	}
	exitCode := runProjects(invocation, routed, childArguments(flags, lintConfigFileName, false),
		location.ArgumentBase, invocation.streams.output)
	if everyPathOutside {
		return exitCode, true, namedPathsOutsideEveryProgramError(found.Root, location.ArgumentBase, outside)
	}
	return exitCode, true, nil
}

// isFormattedFile reports whether a named path, absolute, is a file the house formatter handles, by its extension,
// read without regard to case: a path that names no directory, a missing one included, as namedPathOwner reads it.
func isFormattedFile(named string) bool {
	if information, statError := os.Stat(named); statError == nil && information.IsDir() {
		return false
	}
	return formattableExtensions[strings.ToLower(filepath.Ext(named))]
}

// namedPathOwner is which of the projects found owns a named path, absolute, by its index among them, or -1 when none
// does. A file goes to the nearest tsconfig that includes it (nearestIncluder), a tsconfig that could not be read
// including every file under its directory, as resolveOwnership decides. A directory, or a file no tsconfig includes,
// goes to the deepest TypeScript project whose directory holds it, whose format walk would format it, and failing one
// to the root's format project, when there is one. A path outside the root is the located project's, as it always
// was, located being its index or -1.
func namedPathOwner(found discovery, named string, located int) int {
	relative, relativePathError := filepath.Rel(found.Root, named)
	if relativePathError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return located
	}
	// A directory holds itself, and a file is held by its directory.
	held := filepath.ToSlash(relative)
	if information, statError := os.Stat(named); statError != nil || !information.IsDir() {
		held = path.Dir(held)
		var includers []int
		for index, project := range found.Projects {
			read, isRead := found.Ownership.Reads[projectLabel(project)]
			switch {
			case project.Kind != projectKindTypeScriptProgram || !isRead:
			case read.readError != nil:
				if holdsDirectory(project.Directory, held) {
					includers = append(includers, index)
				}
			case slices.Contains(read.configuration.FileNames, named):
				includers = append(includers, index)
			}
		}
		if len(includers) > 0 {
			return nearestIncluder(found, named, includers)
		}
	}
	// The deepest, and of two tsconfigs in one directory the first, the one whose walk formats it (resolveOwnership).
	owner := -1
	for index, project := range found.Projects {
		if project.Kind == projectKindTypeScriptProgram && holdsDirectory(project.Directory, held) &&
			(owner < 0 || isBelow(project.Directory, found.Projects[owner].Directory)) {
			owner = index
		}
	}
	if owner >= 0 {
		return owner
	}
	return slices.IndexFunc(found.Projects, func(project discoveredProject) bool {
		return project.Kind == projectKindFolder
	})
}
