package driver

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// projectKindVariable names the child a child run checks its --directory with. A directory holding both
// a tsconfig.json and a Package.swift is two projects, and --directory alone reads it as TypeScript's, so
// the run that checks its Swift says which language it is.
const projectKindVariable = "COHERE_PROJECT_KIND"

// runDepthVariable marks a run another cohere run started to check one of its projects (#excff9x).
//
// A project's run is this same binary, given `--directory` and the child (projectKindVariable), and a child whose
// guard against discovering failed would find the same projects and start a run for each, without end: on Nov 10 a
// review mutant that removed one such guard forked about 7,700 copies and filled the machine's process table. So the
// parent marks every child, and a run that finds the mark refuses to start runs of its own, which ends any recursion
// one level down, as a named refusal rather than a hang, however discovery is broken. The guard stays: this is the
// wall behind it.
const runDepthVariable = "COHERE_RUN_DEPTH"

// projectLabelVariable names the project a child run checks, by its path under the root, so the run's own
// footer can say which project it is about (#ytqqv8v).
const projectLabelVariable = "COHERE_PROJECT_LABEL"

// startedInVariable names the directory the run that started a project's run began in, absolute: where the person
// ran cohere, or the directory `--directory` named. The project's run stands in its project's directory, so this is
// how it knows which repository it may write when the run began inside a library below it (runWriteRepositoryRoot).
const startedInVariable = "COHERE_STARTED_IN"

// narrowingFlags are the flags beside `--directory` that name one project or answer about one, so a run given
// any of them never discovers (discoveryApplies).
var narrowingFlags = []string{
	"tsconfig", "rules", "rules-enabled", "print-configuration", "version", "cache-dump", "explain", "stdin-filepath",
	"stdin-files", "profile",
}

// discoveryApplies reports whether a run discovers its projects. Anything that names one project, a
// directory, a tsconfig or a path, narrows the run to it as it always did, and so do the listings, the
// explanations and the editor's save, which answer about one project.
//
// A lint config does not: it says which rules apply, not which project, so every project discovered runs
// under it. It used to narrow, and the quiet hundred's harness, which names one, checked 2 of TanStack
// Query's thousand files and refused prisma outright (#wvgxtey).
func discoveryApplies(given map[string]bool, arguments []string) bool {
	if len(arguments) > 0 || given["directory"] {
		return false
	}
	return !slices.ContainsFunc(narrowingFlags, func(name string) bool { return given[name] })
}

// namedDirectoryHoldsSeveral reports whether a run names a directory with `--directory`, and nothing else that
// narrows it, and that directory is more than one language's project, as adamic's root holds a tsconfig.json and a
// go.work (#pswhv5q). `--directory` is a `cd`, so such a run discovers from that directory and checks every project
// discovery finds there, nested ones included, as `cd` there and `cohere` would, where it once read the directory as
// TypeScript's alone and checked nothing else, in silence. A child run, which names the child, is one project as
// ever: it never discovers, so a project's run never starts runs of its own.
//
// So does a Go or Swift project's root given a language choice naming a kind of file a format walk checks, `--formats
// json` say: that root's JSON and Markdown are its format project's alone, which only discovery adds, so the run once
// refused, naming the root's language as not chosen, and told the person to run from the root they had named
// (#39znbsr). Discovering, it checks what was named wherever it lives there, as `cd` there and `cohere --formats json`
// would. With no choice the narrowed run adds that format project itself (formatsWholeLocatedRoot).
func namedDirectoryHoldsSeveral(
	invocation *cohereInvocation,
	given map[string]bool,
	arguments []string,
	location projectLocation,
	locateError error,
	choice languageChoice,
) bool {
	if !given["directory"] ||
		len(arguments) > 0 ||
		locateError != nil ||
		invocation.environmentValue(projectKindVariable) != "" {
		return false
	}
	if slices.ContainsFunc(narrowingFlags, func(name string) bool { return given[name] }) {
		return false
	}
	return len(kindsAt(location.Root)) > 1 ||
		choice != nil && choice.formats() && location.Kind != projectKindTypeScriptProgram
}

// checkDiscoveredProjects discovers the projects under the root and, when there is more than the one the
// walk up located, checks them all and reports checked with the merged exit code. With only that one it
// prints what discovery passed over and leaves the run to check it in this process.
//
// lintConfigurationFileName is the lint config the command line named, absolute, or empty: every project's run
// gets it, since a path typed here would resolve against each project's directory there. formats is whether
// the run formats, which decides whether a root no TypeScript project holds gets its format project. given is
// the flags the command line set, by name, and flagValue reads one's value. choice is the languages the two
// flags named, nil for every one, whose projects alone run; the rest are named as left out (#s7gt4bj).
//
// Mutates: invocation what discovery found, its ignores and listings, is the run's
func checkDiscoveredProjects(
	invocation *cohereInvocation,
	location projectLocation,
	locateError error,
	workingDirectory string,
	lintConfigurationFileName string,
	formats bool,
	given map[string]bool,
	flagValue func(name string) string,
	atNamedDirectory bool,
	choice languageChoice,
) (int, bool, error) {
	root := discoveryRoot(location, locateError, workingDirectory)
	if atNamedDirectory {
		root = location.Root
	}
	ignoreEntries, rootIgnoreEntriesError := rootIgnoreEntries(root)
	if rootIgnoreEntriesError != nil {
		return 0, false, rootIgnoreEntriesError
	}
	found, discoverProjectsError := discoverProjects(root, settings_file.IgnorePatternsFrom(ignoreEntries))
	if discoverProjectsError != nil {
		return 0, false, discoverProjectsError
	}
	// Asked here because a Swift-only run loads no lint configuration, so this is the one read of the settings
	// governing the root that every run makes, and asked of the Swift projects discovery found, each governed by the
	// settings at its repository's root. A file the command line named is cohere-swift's to read wherever it sits,
	// and the projects' runs are handed it (see configuration.CheckSwiftBlockHasAReader). rootIgnoreEntries has
	// refused already whatever governingSettingsFile would.
	settingsPath, governingSettingsFileError := governingSettingsFile(root)
	if governingSettingsFileError != nil {
		return 0, false, governingSettingsFileError
	}
	if settingsPath != lintConfigurationFileName && isRegularFile(settingsPath) {
		if checkSwiftBlockHasAReaderError := settings_file.CheckSwiftBlockHasAReader(
			settingsPath,
			func() (bool, error) { return found.governsSwiftProject(root, settingsPath) },
		); checkSwiftBlockHasAReaderError != nil {
			return 0, false, checkSwiftBlockHasAReaderError
		}
	}
	// The folder check's settings are read only when the walk found something to report, so a tree with nothing pays
	// no load of its chain, and a run that does not lint reports nothing (see folder_names.go).
	if len(found.Folders) > 0 && runLints(given) {
		severities, folderCheckSeveritiesError := folderCheckSeverities(root, lintConfigurationFileName)
		if folderCheckSeveritiesError != nil {
			return 0, false, folderCheckSeveritiesError
		}
		found.Folders = withSeverities(found.Folders, severities)
	} else {
		found.Folders = nil
	}
	var resolveOwnershipError error
	if found.Ownership, resolveOwnershipError = resolveOwnership(&found); resolveOwnershipError != nil {
		return 0, false, resolveOwnershipError
	}
	// Before the one-project check, so a package and the dependency its run checks are the one project they
	// are, and run here as `cohere --directory` on the package would.
	found.SwiftCoverage = resolveSwiftCoverage(invocation, &found)
	// Only beside a project found, so a root with nothing to check still fails saying so, rather than
	// formatting a README and reading green.
	if formats && len(found.Projects) > 0 {
		found.addRootFormatProject()
	}
	if len(found.Projects) == 0 {
		// Nothing to check is a failure, never a green over nothing.
		solutions := ""
		if len(found.Ownership.Solutions) > 0 {
			solutions = fmt.Sprintf(" (%d solution tsconfigs found, %s, whose references reach no project here)",
				len(found.Ownership.Solutions), strings.Join(found.Ownership.Solutions, ", "))
		}
		return 0, false, fmt.Errorf("no %s, %s, %s or %s in %s, any directory above it, or any directory "+
			"below it that the repository keeps, so there is no project here to check%s (not searched: %d "+
			"directories .gitignore ignores, %d dependency, build, cache or fixture directories, %d nested "+
			"repositories): run from inside one, or name it with -tsconfig or -directory",
			projectMarker, swiftProjectMarker, goWorkspaceMarker, goModuleMarker, root, solutions, found.Ignored,
			found.NeverDescended, len(found.NestedRepositories)+found.Submodules)
	}
	// After the format project is added, so the choice takes it as it chooses any, and after a tree with no
	// project is refused, which it is whatever languages were named.
	found.chooseLanguages(choice, formats)
	if len(found.Projects) == 0 && len(found.NotFound) == len(choice) {
		return 0, false, fmt.Errorf("this run names %s, and nothing here is any of them: here is %s, so nothing was "+
			"checked", sayList(choice), sayList(found.LeftOutLanguages))
	}
	if len(found.Projects) == 0 {
		// A named language is here, and only a format walk would check it, which this run does not make.
		return 0, false, fmt.Errorf("this run names %s, which a run checks here only by formatting them, and this run "+
			"does not format, so nothing was checked: run it without --types, --lint or --no-format", sayList(choice))
	}
	// On standard error, where a run says what it was refused, so every view says it.
	if len(found.NotFound) > 0 {
		fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", sentence.Of(fmt.Sprintf(
			"this run names %s, and nothing here is any of them, so it checked nothing of them",
			sayList(found.NotFound))))
	}
	if refuseError := refuseGoOnlySwitchesWithoutGo(found, given, flagValue); refuseError != nil {
		return 0, false, refuseError
	}
	// Said by the one project's run at its end, or here before several projects' sections: see ignore_account.go.
	invocation.discoveredIgnores = slices.Concat(
		ignoreAccountsOf(ignoreEntries, found.IgnoreMatched, found.Root),
		defaultIgnoreAccounts(found.DefaultMatched),
		found.goIgnoreLineAccounts(),
	)
	invocation.discoveredGoModulesIgnored = found.IgnoredGoModules
	// Every human view names each, here, before any project's run: `--json` carries them on the summary instead.
	if invocation.output.Mode != outputJson {
		for _, module := range found.IgnoredGoModules {
			fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", module.line())
		}
	}
	// A folder finding is this run's to print and count, after its project's run, which then runs in its own
	// process as one of several would, so the project's recorded run never holds a folder verdict.
	//
	// A run that named languages runs its projects as one of several would, even when one is left: the project's run
	// is then the plain run of that project, which replays as one, and this run, which names what it left out, never
	// does, since discovery decides afresh each time what there is to leave out (#s7gt4bj).
	if found.isTheLocatedProject(location, locateError) && len(found.Folders) == 0 && choice == nil {
		// The project runs here, and its build lists the directories discovery just did.
		invocation.discoveredListings = found.Listings
		for _, note := range found.notes() {
			fmt.Fprintf(accountOutput(invocation, invocation.streams.errors), "cohere: %s\n", note)
		}
		showWarning(invocation)
		return 0, false, nil
	}
	// The one project's summary carries the list under `--json`. With several, each project's summary is its own,
	// so the list is a record of this run's, once.
	writeDiscoveredIgnores(invocation, invocation.streams.output)
	if invocation.output.Mode == outputJson && len(invocation.discoveredIgnores) > 0 {
		writeJsonLine(invocation, invocation.streams.output,
			ignorePatternsJson{Kind: "ignorePatterns", IgnorePatterns: invocation.discoveredIgnores,
				GoModulesIgnored: invocation.discoveredGoModulesIgnored})
	}
	if invocation.output.Mode == outputJson && choice != nil {
		for _, record := range choiceJsonsOf(choice, found) {
			writeJsonLine(invocation, invocation.streams.output, record)
		}
	}
	showWarning(invocation)
	return runProjects(
			invocation,
			found,
			childArguments(invocation.commandArguments(), lintConfigurationFileName, atNamedDirectory),
			location.ArgumentBase,
			invocation.streams.output,
		),
		true, nil
}

// childArguments are the arguments every project's run gets: this run's, with a named lint config made
// absolute, and without the named directory when the run is at one (namedDirectoryHoldsSeveral), since each
// project's run names its own. Never `--languages` or `--formats`: this run chose the projects, and each one's run
// is that project's plain run, so it replays as one (#s7gt4bj). Every argument is a flag, since discovery runs only
// when no path was named and a run that routes its named paths passes its flags alone, each project's own paths
// added after them (NamedPaths), and a flag's value is either joined to it with `=` or the next argument, since no
// boolean flag takes a separate one.
func childArguments(arguments []string, lintConfigurationFileName string, atNamedDirectory bool) []string {
	// `--cache-directory` too, since each project's run is handed its folder below it (projectCacheDirectory), and
	// the folder itself would make every project's run keep the run root's.
	dropped := []string{languagesFlagName, formatsFlagName, "cache-directory"}
	if lintConfigurationFileName != "" {
		dropped = append(dropped, "lint-configuration")
	}
	if atNamedDirectory {
		dropped = append(dropped, "directory")
	}
	// Without the terminator `--`, since what follows these flags, the lint config below, `--no-cache` and a project's
	// paths (runProjects), would read as paths behind it: a run given `--` once handed each project's run
	// `-- --lint-configuration <path>`, and that run refused, finding no file named `--lint-configuration`. Every path
	// a project's run is handed is absolute, so none reads as a flag.
	kept := slices.DeleteFunc(withoutValuedFlags(arguments, dropped), func(argument string) bool {
		return argument == "--"
	})
	if lintConfigurationFileName == "" {
		return kept
	}
	return append(kept, "--lint-configuration", lintConfigurationFileName)
}

// withoutValuedFlags is arguments less each flag named in dropped and its value, joined to it with `=` or the next
// argument. Every argument is a flag here (see childArguments).
func withoutValuedFlags(arguments []string, dropped []string) []string {
	kept := make([]string, 0, len(arguments)+2)
	for index := 0; index < len(arguments); index++ {
		name, _, joined := strings.Cut(strings.TrimLeft(arguments[index], "-"), "=")
		if slices.Contains(dropped, name) && strings.HasPrefix(arguments[index], "-") {
			if !joined {
				index++
			}
			continue
		}
		kept = append(kept, arguments[index])
	}
	return kept
}

// lintsLocatedProject reports whether a run discovery does not apply to lints its located project, whole or by named
// paths: not one of discovery's children, which its parent already judged, nor a run that only answers, explains
// one file or formats one from standard input (#zyq63kk).
func lintsLocatedProject(invocation *cohereInvocation, given map[string]bool, locateError error) bool {
	return locateError == nil &&
		invocation.environmentValue(projectKindVariable) == "" &&
		runLints(given) &&
		!answersOnly(given) &&
		!given["explain"] &&
		!given["stdin-filepath"]
}

// lintsWholeLocatedProject reports whether such a run lints its project whole: one given `--directory` into one
// child's project, `--tsconfig`, or `--profile`, with no path argument or only the project's root as its path, which
// is the bare run (#xd2q11d). A path below the root narrows the run to those files, partial by its nature, so its
// folders are not judged, and the run says so (noteFolderCheckSkipped).
func lintsWholeLocatedProject(
	invocation *cohereInvocation,
	given map[string]bool,
	arguments []string,
	locateError error,
	location projectLocation,
) bool {
	return lintsLocatedProject(invocation, given, locateError) &&
		(len(arguments) == 0 || namesOnlyTheRoot(arguments, location.ArgumentBase, location.Root))
}

// formatsWholeLocatedRoot reports whether a run discovery does not apply to formats the whole of a located project
// no TypeScript program is, a Go or Swift project's: one given `--directory` into one child's project or `--profile`,
// with no path argument or only the project's root as its path, and no language choice, under which a named run
// checks its one project's language alone (chooseNamedRunLanguages). Such a root's JSON and Markdown are formatted
// by its format project and nothing else, which only discovery added, so `cohere --directory .` at cohere's own root
// ran the Go project alone and read green over a misformatted policy/Shouting.json (#gzngx0d).
func formatsWholeLocatedRoot(
	invocation *cohereInvocation,
	given map[string]bool,
	arguments []string,
	locateError error,
	location projectLocation,
	formats bool,
	choice languageChoice,
) bool {
	return locateError == nil &&
		formats &&
		choice == nil &&
		location.Kind != projectKindTypeScriptProgram &&
		invocation.environmentValue(projectKindVariable) == "" &&
		!answersOnly(given) &&
		!given["explain"] &&
		!given["stdin-filepath"] &&
		(len(arguments) == 0 || namesOnlyTheRoot(arguments, location.ArgumentBase, location.Root))
}

// checkNarrowedProjectRoot judges the root of a located project a narrowed run checks whole, as discovery judges a
// root's, from the same walk of the project's root: its folders when the run lints the project whole (#zyq63kk), and
// its format project when the run formats the whole of a project no TypeScript program is (#gzngx0d).
//
// The folders are discovery's gaps and judgeFolder's. A person running cohere in their project with `--directory` or
// `--tsconfig` expects its folders judged, and before this such a run printed green over a docs/. The format project
// is addRootFormatProject's: a Go or Swift project's run formats its own language alone, so without it a narrowed run
// at such a root judged its JSON and Markdown by nothing, where a run naming no directory formats them.
//
// With a folder finding standing or a format project added, the project runs in its own process, as one of several
// projects would, beside the format project, and this run prints the folders, counts them in the footer and fails on
// either, exactly as the discovery path does; reported is then true. With neither, the run goes on in this process as
// it always did.
//
// flags are the run's arguments less its paths, which are the root's alone when it has any, and which the project's
// run, named by its directory, needs no more. given is the flags the run was typed, and flagValue reads one's value,
// both read for a switch only a Go run takes, which a project that is no Go one's refuses here rather than run
// without (refuseGoOnlySwitchesWithoutGo): the project's run is handed none of them, and would read as one that did
// what was asked. lintsWhole is lintsWholeLocatedProject's answer and formatsRoot formatsWholeLocatedRoot's.
func checkNarrowedProjectRoot(
	invocation *cohereInvocation,
	location projectLocation,
	lintConfigurationFileName string,
	flags []string,
	given map[string]bool,
	flagValue func(name string) string,
	lintsWhole bool,
	formatsRoot bool,
) (int, bool, error) {
	ignoreEntries, rootIgnoreEntriesError := rootIgnoreEntries(location.Root)
	if rootIgnoreEntriesError != nil {
		return 0, false, rootIgnoreEntriesError
	}
	walked, discoverProjectsError := discoverProjects(location.Root, settings_file.IgnorePatternsFrom(ignoreEntries))
	if discoverProjectsError != nil {
		return 0, false, discoverProjectsError
	}
	located := discoveredProject{Directory: ".", Kind: location.Kind}
	if base := filepath.Base(
		location.ConfigurationFileName,
	); location.Kind == projectKindTypeScriptProgram && base != projectMarker {
		located.ConfigurationFile = base
	}
	// Only the located project, the folders and the format project: what else the walk found is not this run's to
	// check or name.
	found := discovery{Root: location.Root, Projects: []discoveredProject{located}}
	if lintsWhole && len(walked.Folders) > 0 {
		severities, folderCheckSeveritiesError := folderCheckSeverities(
			location.Root,
			location.LintConfigurationFileName,
		)
		if folderCheckSeveritiesError != nil {
			return 0, false, folderCheckSeveritiesError
		}
		found.Folders = withSeverities(walked.Folders, severities)
	}
	if formatsRoot && len(walked.Projects) > 0 {
		// The programs that run, as discovery decides them before it adds the format project, so this one leaves out
		// the directories that one does.
		if _, resolveOwnershipError := resolveOwnership(&walked); resolveOwnershipError != nil {
			return 0, false, resolveOwnershipError
		}
		walked.addRootFormatProject()
		if slices.ContainsFunc(walked.Projects, func(project discoveredProject) bool {
			return project.Kind == projectKindFolder
		}) {
			found.Projects = append(found.Projects, discoveredProject{Directory: ".", Kind: projectKindFolder})
			// Not run, and still where their directories' files belong: the format project leaves each TypeScript
			// program's directory to that program's run, as it does in a run naming no directory (formatYield).
			for _, project := range walked.Projects {
				if project.Kind == projectKindTypeScriptProgram {
					found.LeftOut = append(found.LeftOut, project)
				}
			}
		}
	}
	if len(found.Folders) == 0 && len(found.Projects) == 1 {
		return 0, false, nil
	}
	if refuseError := refuseGoOnlySwitchesWithoutGo(found, given, flagValue); refuseError != nil {
		return 0, false, refuseError
	}
	// The project's run is named by the directory and tsconfig runProject gives it, so this run's own go. A profiled
	// run's project profiles itself to a file of its own, named `project` (contractProfilePath), since this process
	// profiles itself to the file the caller named, and two processes writing one file leave neither profile whole
	// (#r33n96f).
	arguments := childArguments(withoutValuedFlags(flags, []string{"directory", "tsconfig", "profile"}),
		lintConfigurationFileName, false)
	if given["profile"] && flagValue("profile") != "" {
		arguments = append(arguments, "--profile",
			contractProfilePath(location.WorkingDirectory, flagValue("profile"), "project"))
	}
	return runProjects(invocation, found, arguments, location.ArgumentBase, invocation.streams.output), true, nil
}

// goOnlySwitches are the switches only a Go run takes (goFlags), each with what it asks of a Go run, which its refusal
// says: every other language's child is run without them, so one command line at a root holding several projects
// narrows the Go one's check to the host's build, or maps the Go one's run, where Swift's run would refuse the switch
// and TypeScript's has no other build to leave out and no child's phases to map (#3v2zp7g).
var goOnlySwitches = map[string]string{
	"host-build-only": "narrows which builds of a Go project's files are checked",
	"timeline":        "maps when each phase and each build of a Go run began and ended",
}

// refuseGoOnlySwitches refuses a run that is no Go project's and was typed one of goOnlySwitches, rather than
// ignoring it, since a flag accepted and ignored reads as a run that did what was asked. Discovery hands them to a Go
// project's run alone (withoutGoOnlySwitches) and refuses them at a root with no Go project
// (refuseGoOnlySwitchesWithoutGo), so here only a TypeScript run discovery leaves alone, such as one naming
// --directory, meets this; Swift's refuses them as the child's arguments are built (contractArguments). Sorted, so a
// command line naming two of them is refused for the same one every time.
func refuseGoOnlySwitches(given map[string]bool, value func(string) string) error {
	for _, name := range slices.Sorted(maps.Keys(goOnlySwitches)) {
		if given[name] && value(name) == "true" {
			return fmt.Errorf("--%s %s, and this is no Go project, so nothing was checked", name,
				goOnlySwitches[name])
		}
	}
	return nil
}

// refuseGoOnlySwitchesWithoutGo refuses a run at a discovered root that was typed one of goOnlySwitches when no
// project found is a Go one. runProjects hands those switches to a Go project's run alone, so at a root of only
// TypeScript and Swift projects they would reach no run, and the run would read as one that did what was asked.
// A root holding a Go project takes them, and its other projects run without them.
func refuseGoOnlySwitchesWithoutGo(found discovery, given map[string]bool, value func(string) string) error {
	for _, project := range found.Projects {
		if project.Kind == projectKindGoModule {
			return nil
		}
	}
	return refuseGoOnlySwitches(given, value)
}

// withoutGoOnlySwitches is arguments less each of goOnlySwitches.
func withoutGoOnlySwitches(arguments []string) []string {
	return withoutSwitches(arguments, slices.Collect(maps.Keys(goOnlySwitches)))
}

// swiftUntimedSwitches are the switches a Swift project's run at a discovered root is run without: `--timing`, which
// cohere-swift does not implement and refuses, so one command line at a root holding Swift beside TypeScript or
// Go times those and says the Swift project ran untimed (timingSkipsSwiftNote), rather than refusing every project's
// run over one language's gap (#3apgjer).
var swiftUntimedSwitches = []string{"timing"}

// timingSkipsSwiftNote is what a run at a discovered root says when it was typed `--timing` and holds a Swift project,
// which runs without it: the labels of those projects, or empty when there is nothing to say.
func timingSkipsSwiftNote(found discovery, labels []string, arguments []string) string {
	if !switchOn(arguments, "timing") {
		return ""
	}
	var untimed []string
	for index, project := range found.Projects {
		if project.Kind == projectKindSwiftPackage {
			untimed = append(untimed, labels[index])
		}
	}
	if len(untimed) == 0 {
		return ""
	}
	return fmt.Sprintf("--timing measures the TypeScript and Go projects only, since cohere-swift does not "+
		"implement it yet, so %s ran without it", strings.Join(untimed, ", "))
}

// switchOn reports whether arguments turn the switch name on, as `--name` or `--name=true`, one dash or two.
func switchOn(arguments []string, name string) bool {
	on := false
	for _, argument := range arguments {
		spelled, value, valued := strings.Cut(strings.TrimLeft(argument, "-"), "=")
		if strings.HasPrefix(argument, "-") && spelled == name {
			on = !valued || value == "true"
		}
	}
	return on
}

// withoutSwitches is arguments less each of names, as `--name` or `--name=value`, one dash or two. Every argument is a
// flag here (see childArguments), and a boolean flag takes no separate value.
func withoutSwitches(arguments []string, names []string) []string {
	kept := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		name, _, _ := strings.Cut(strings.TrimLeft(argument, "-"), "=")
		if strings.HasPrefix(argument, "-") && slices.Contains(names, name) {
			continue
		}
		kept = append(kept, argument)
	}
	return kept
}

// projectRun is one project's run, as its child reported it.
type projectRun struct {
	open    *openReport
	project discoveredProject
	// label is the project's name in this run, unique among its projects (see runLabels).
	label  string
	output []byte
	// standardError is the child's stderr when it is kept apart from output, under `--json`, and empty
	// otherwise, when the two share output in the order they were written.
	standardError []byte
	exitCode      int
	runError      error
	elapsed       time.Duration
	// summary is what the project's run handed back for the root's one line, nil when it handed none or was not
	// asked to (combined_footer.go).
	summary *projectSummary
}

// runProjects checks every discovered project, each in its own run of this binary, all at once, and
// reports them as one: a section per project in the order discovery found them, then one summary line.
// It exits with the worst exit code among them, so the run is green only when every project is, and a
// project whose run crashed or could not start fails it. startedIn is the directory this run began in, absolute,
// which each project's run is handed (startedInVariable).
//
// Each project is a child process rather than a goroutine, because a run is a whole program: its own
// type graph, its own settings and cache table, and its own memory ceiling. A child is exactly the run
// `cohere --directory <project>` makes alone, so a project's section reads the same as its own run's, and
// its exit code is the one that run alone would give, less what it yields to nearer projects.
//
// At most projectRunsAtOnce run together. Each builds a whole type graph and checks it on every core, so
// TanStack Query's 95 projects started at once were 95 graphs in memory, and more children than that buys no
// time the cores do not already give one.
//
// Mutates: invocation the run's open report is settled from what each project's run checked
func runProjects(
	invocation *cohereInvocation,
	found discovery,
	arguments []string,
	startedIn string,
	out *bufio.Writer,
) int {
	if depth := invocation.environmentValue(runDepthVariable); depth != "" {
		// Exit 2, "did not run", so the run above reports this project as not checked.
		failRunProjects(
			invocation,
			out,
			fmt.Errorf("this run was started by another cohere run to check one project (%s=%s) "+
				"and was about to start runs for %d projects of its own, so it refused, and nothing was checked: its "+
				"discovery found several projects where it was given one, which is a cohere bug to report",
				runDepthVariable, depth, len(found.Projects)),
		)
		return 2
	}
	// Only to fail early when there is no cohere to start; each project's own command is made in runProject.
	if _, _, executableError := invocation.childCommand(); executableError != nil {
		failRunProjects(invocation, out, fmt.Errorf("finding this binary to run each project: %w", executableError))
		return 1
	}
	// In the run's temporary directory, as os.TempDir would name it from the run's environment.
	yieldDirectory, temporaryDirectoryError := os.MkdirTemp(invocation.temporaryDirectory(), "cohere-yield-")
	if temporaryDirectoryError != nil {
		failRunProjects(
			invocation,
			out,
			fmt.Errorf("making a place for what each project yields: %w", temporaryDirectoryError),
		)
		return 1
	}
	// Ignored: a temporary directory that outlives the run costs only its space, and nothing reads it again.
	defer os.RemoveAll(yieldDirectory)

	children := forwardSignalsToChildren()
	defer children.stop()
	defer invocation.listener.tellChild(children.signals)()

	runs := make([]projectRun, len(found.Projects))
	labels := runLabels(found.Projects)
	// The default view ends on one line for every project, so each hands its summary back instead of printing a
	// footer. --phases keeps each project's own, since phase times don't sum across projects side by side.
	oneLine := invocation.output.Mode == outputHuman && !invocation.output.Phases
	// On standard error, where a run says what it was refused, so every view, `--json` included, says it.
	if note := timingSkipsSwiftNote(found, labels, arguments); note != "" {
		fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", note)
	}
	var launches []projectLaunch
	reportsSettings := settingsReporter(found.Projects)
	for index, project := range found.Projects {
		label := projectLabel(project)
		// A Swift project and a TypeScript project in one directory share a label, and what one yields is
		// nothing to the other, so a Swift project's yield is its own.
		yield := found.Ownership.Yields[label]
		switch project.Kind {
		case projectKindSwiftPackage:
			yield = found.swiftYield(project)
		case projectKindFolder:
			yield = found.formatYield(project)
		}
		// Every format walk leaves out the files of the languages the two flags did not name, which the yield's
		// fingerprint then carries into the project run's replay key (#s7gt4bj).
		if project.Kind == projectKindTypeScriptProgram || project.Kind == projectKindFolder {
			yield.LeftOutExtensions = found.Choice.leftOutExtensions()
		}
		if project.Kind == projectKindTypeScriptProgram {
			yield.OtherProjects = found.otherTypeScriptProjects(index)
		}
		yield.RootSettings = project.Kind == projectKindTypeScriptProgram && index != reportsSettings
		yieldFile, writeProjectYieldError := writeProjectYield(yield, yieldDirectory)
		if writeProjectYieldError != nil {
			runs[index] = projectRun{
				project:  project,
				label:    labels[index],
				exitCode: 1,
				runError: fmt.Errorf("writing what it yields: %w", writeProjectYieldError),
			}
			continue
		}
		projectArguments := arguments
		if project.Kind != projectKindGoModule {
			projectArguments = withoutGoOnlySwitches(arguments)
		}
		if project.Kind == projectKindSwiftPackage {
			projectArguments = withoutSwitches(projectArguments, swiftUntimedSwitches)
		}
		// TypeScript runs alone: the cache it turns off is cohere's table in the directory, which a Swift run
		// never reads or writes, so a Swift run in the same directory keeps its own cache.
		if found.Ownership.SharedDirectory[label] && project.Kind == projectKindTypeScriptProgram {
			projectArguments = append(slices.Clone(projectArguments), "--no-cache")
		}
		// Last, since parsing stops at the first path, so every flag must come before them.
		if paths := found.NamedPaths[labels[index]]; len(paths) > 0 {
			projectArguments = append(slices.Clone(projectArguments), paths...)
		}
		openPath := ""
		if invocation.open != nil {
			openPath = filepath.Join(yieldDirectory, fmt.Sprintf("open-%d.json", index))
		}
		summaryPath := ""
		if oneLine {
			summaryPath = filepath.Join(yieldDirectory, fmt.Sprintf("summary-%d.json", index))
		}
		launches = append(launches, projectLaunch{index, project, projectArguments, yieldFile, openPath, summaryPath})
	}
	makeProjectCacheDirectories(invocation, found.Root, launches)
	runsAtOnce := projectRunsAtOnce()
	kinds := make([]projectKind, 0, len(launches))
	for _, launch := range launches {
		kinds = append(kinds, launch.project.Kind)
	}
	shares := projectMemoryShares(kinds, runsAtOnce)
	// One project's run scans the repository's submodules for a plain folder's settings file, on its own cache miss,
	// for every project here (checkNestedPlainFolderSettings).
	scanner := submoduleScanner(launches)
	var group sync.WaitGroup
	running := make(chan struct{}, runsAtOnce)
	for position, launch := range launches {
		environment := withoutVariable(invocation.childEnvironment(), submoduleScanVariable)
		if position == scanner {
			environment = append(environment, submoduleScanVariable+"=1")
		}
		group.Add(1)
		go func() {
			defer group.Done()
			running <- struct{}{}
			defer func() { <-running }()
			runs[launch.index] = runProject(invocation, environment, found.Root, startedIn,
				launch.project, labels[launch.index],
				launch.arguments, launch.yieldFile, launch.openPath, launch.summaryPath, shares[position], children,
				invocation.output.Mode == outputJson)
		}()
	}
	group.Wait()

	// In the default view a project's own run ends on its footer, which leads with its path, so the projects
	// follow one another with no heading between them; `--verbose` keeps the sections and their account.
	account := accountOutput(invocation, out)
	worst := 0
	if invocation.open != nil {
		invocation.open.Checked = true
	}
	for _, checked := range runs {
		if invocation.open != nil {
			if checked.open == nil || !checked.open.Checked || checked.runError != nil {
				invocation.open.Checked = false
			}
			if checked.open != nil {
				invocation.open.HasFindings = invocation.open.HasFindings || checked.open.HasFindings
				for _, path := range checked.open.Paths {
					invocation.open.add(invocation.workingDirectory, path)
				}
			}
		}
		fmt.Fprintf(account, "%s\n", sectionHeading(checked.project))
		out.Write(checked.output)
		if len(checked.output) > 0 && checked.output[len(checked.output)-1] != '\n' {
			fmt.Fprintln(out)
		}
		// Under `--json` stdout is records only, so what a child wrote to stderr, a child's note or a
		// file it could not format, goes to stderr, where a single project's run puts it too.
		invocation.streams.errors.Write(checked.standardError)
		if checked.runError != nil {
			unfinished := fmt.Errorf("the %s run did not finish: %w", checked.project.Kind.label(), checked.runError)
			failureLine(invocation, out, unfinished)
			// Under `--json` the project's record says it too, since a run that never finished printed none.
			if invocation.output.Mode == outputJson {
				writeJsonLine(invocation, out, unfinishedSummaryJson(checked, unfinished))
			}
		}
		// Each project's stderr where its section is, as when it was written straight to the terminal.
		showWarning(invocation)
		fmt.Fprintln(account)
		if checked.exitCode > worst {
			worst = checked.exitCode
		}
	}
	// The folders are the root's own findings, after every project's, and fail the run as a project's finding does.
	printFolderFindings(invocation, out, found)
	folderSummary := folderSummaryOf(found)
	if folderSummary.failed() {
		worst = max(worst, 1)
	}

	fmt.Fprintf(account, "projects under %s:\n", found.Root)
	for _, checked := range runs {
		verdict := "green"
		if checked.exitCode != 0 {
			verdict = fmt.Sprintf("failed, exit %d", checked.exitCode)
		}
		fmt.Fprintf(
			account,
			"  %s (%s): %s in %s\n",
			checked.label,
			checked.project.Kind.label(),
			verdict,
			round(checked.elapsed),
		)
	}
	for _, note := range found.notes() {
		fmt.Fprintf(account, "  %s\n", note)
	}
	fmt.Fprintln(account, summaryLine(found, runs))
	// The overall verdict, last, in the human views. Under `--json` each project's own summary line, with its
	// label, is the record, and a program reads the worst from them.
	facts := overallFactsOf(runs, time.Since(invocation.started))
	facts.UnusedIgnores = unusedIgnoreCount(invocation.discoveredIgnores)
	facts.CoverageUnknown = len(found.SwiftCoverage.FailedQueries)
	facts.FolderFindings, facts.FolderWarnings = folderSummary.Findings, folderSummary.WarningFindings
	for _, finding := range found.Folders {
		if finding.IsFile {
			facts.TestsFileNameFindings++
		}
	}
	facts.ProgramBuilds = builtPrograms(invocation)
	facts.LeftOut = found.LeftOutLanguages
	facts.WholeProjects = wholeProjectsBeyondTheStart(found.Root, runs, startedIn)
	facts.UncheckedNamedPaths, facts.NoNamedPathChecked = found.UncheckedNamedPaths, found.NoNamedPathChecked
	switch {
	case oneLine:
		fmt.Fprintln(out, combinedFooter(runs, facts, facts.Total, invocation.output.Style))
	case invocation.output.Mode != outputJson:
		fmt.Fprintln(out, overallFooter(facts, invocation.output.Style))
	default:
		// A build this run made before its projects ran, as a coverage query does, is a record of its own.
		fmt.Fprint(out, programBuildLines(invocation, facts.ProgramBuilds))
	}
	// A run stopped by a signal ends the way the signal would have ended it, after every child has, so the
	// caller that sent it reads it as stopped and not as a verdict.
	if received := children.received(); received != 0 {
		return 128 + received
	}
	return worst
}

// projectLaunch is one project's run as runProjects prepared it, before any project's run starts: the project, by its
// index among the runs, the arguments its run gets, and the files it is handed.
type projectLaunch struct {
	index       int
	project     discoveredProject
	arguments   []string
	yieldFile   string
	openPath    string
	summaryPath string
}

// makeProjectCacheDirectories makes the cache directory of every project whose run keeps a run cache, before any
// project's run starts (#d46ks7h). Each run makes its own as it starts, and a project's directory can be one another
// project's run reads: the Swift run's `.cache` appearing mid-run in a package below a Go module, a directory the Go
// census lists, made the Go run refuse to record, as it should, and a fresh tree's first two runs were both cold. Each
// is in the run root's folder now (cohere_invocation_handed_cache_directory.go), where no census looks, and made here
// all the same, so every one is settled before any run reads it. Only where the project's own run would make it: a run
// the cache is off for, or whose arguments no run cache admits, makes none, and neither does this. A directory that
// can't be made is the project's run's to say, which tries again.
func makeProjectCacheDirectories(invocation *cohereInvocation, root string, launches []projectLaunch) {
	if invocation.cacheOff {
		return
	}
	projects := make([]discoveredProject, 0, len(launches))
	for _, launch := range launches {
		projects = append(projects, launch.project)
	}
	makeRunRootCacheDirectory(invocation, root, projects)
	for _, launch := range launches {
		if !runCacheAdmits(runCacheArguments(launch.arguments, true)) {
			continue
		}
		// Ignored: the project's run makes it again as it starts, and says so when it can't.
		_ = cache_directory.Make(invocation.projectCacheDirectory(root, launch.project.Directory))
	}
}

// makeRunRootCacheDirectory makes the run root's cache directory through cache_directory.Make, when any of projects is
// below the root, before that project's run or query is handed its folder in it. A project's folder is made with every
// parent it needs, and a parent made that way holds no ignore file, so the root's own table, written there next, would
// show as untracked in a repository whose rules say nothing of `.cache/`. Whatever a run's arguments, since a run no
// run cache admits still keeps a content pack or a scratch there. The caller skips it under `--no-cache`, where no run
// writes one.
func makeRunRootCacheDirectory(invocation *cohereInvocation, root string, projects []discoveredProject) {
	if !slices.ContainsFunc(projects, func(project discoveredProject) bool { return project.Directory != "." }) {
		return
	}
	// Ignored: a root's folder that can't be made is said by the first run that writes there.
	_ = cache_directory.Make(invocation.projectCacheDirectory(root, "."))
}

// unfinishedSummaryJson is the summary `--json` says for checked, a project's run that never finished, unfinished
// saying why: failed, every phase not run, and its label and its kind's language as its own run's summary would say
// them, so a reader that sorts summaries by language reads it as the run it stands in for.
func unfinishedSummaryJson(checked projectRun, unfinished error) summaryJson {
	unfinishedSummary := runSummary{Label: checked.label, Total: checked.elapsed}
	unfinishedSummary.Gaps.PhasesNotRun = unfinishedSummary.phasesNotRun()
	line := summaryAsJson(unfinishedSummary)
	line.Language = checked.project.Kind.summaryLanguage()
	line.Verdict = "fail"
	line.Error = sentence.FromError(unfinished)
	return line
}

// failRunProjects says why the projects could not be run at all: as a failure line, and under `--json` as a
// failed summary line too, so the stream still ends on one.
func failRunProjects(invocation *cohereInvocation, out *bufio.Writer, runError error) {
	failureLine(invocation, out, runError)
	writeFailedRunSummary(invocation, out, runError)
}

// failureLine is one of this run's own failure lines, as the sentence a person reads: with the report in the
// human views, and on stderr under `--json`, whose stdout is records only.
func failureLine(invocation *cohereInvocation, out *bufio.Writer, runError error) {
	failures := out
	if invocation.output.Mode == outputJson {
		failures = invocation.streams.errors
	}
	fmt.Fprintf(failures, "cohere: %s\n", sentence.FromError(runError))
}

// overallFactsOf is what the overall verdict says of the projects' runs: how many of each language, the ones
// that failed with their exits, and the ones whose run did not finish, which checked nothing.
func overallFactsOf(runs []projectRun, total time.Duration) overallFacts {
	facts := overallFacts{Total: total, ProjectsByKind: map[string]int{}}
	for _, checked := range runs {
		facts.ProjectsByKind[checked.project.Kind.label()]++
		switch {
		case checked.runError != nil:
			facts.Unfinished++
		case checked.exitCode != 0:
			facts.Failed = append(
				facts.Failed,
				fmt.Sprintf("%s (exit %d)", checked.label, checked.exitCode),
			)
		}
	}
	return facts
}

// projectRunsAtOnce is how many projects' runs share the machine: a quarter of its cores, and at least one.
// Each run checks its own program on every core already, so the bound costs little time, and it is what
// keeps a laptop alive on a repository with a hundred tsconfigs.
func projectRunsAtOnce() int {
	return max(1, runtime.NumCPU()/4)
}

// projectMemoryShares is the share of the run's half of available memory each project child of kinds takes, by
// position (memoryShareVariable). Only a child whose heap the memory policy governs and that can grow large holds a
// share (projectHoldsMemoryShare), and those divide the half by as many of them as run at once, runsAtOnce, or fewer
// when there are fewer. Every other child takes its own half undivided, 1. The run itself checks nothing in process
// while they run, so it takes no share.
//
// Counting every child starved the Go one beside a Swift and a format project: at cohere's root on a 10-core, 16 GB
// machine its limit halved to 2.6 GiB with one build at once, the Go project took 12.68 s against 6.27 s and the
// whole run 28.87 s against 26.58 s, with no swap either way (#jrr6a5x, codebase's row on Monkee).
func projectMemoryShares(kinds []projectKind, runsAtOnce int) []int {
	holding := 0
	for _, kind := range kinds {
		if projectHoldsMemoryShare(kind) {
			holding++
		}
	}
	share := max(1, min(holding, runsAtOnce))
	shares := make([]int, len(kinds))
	for position, kind := range kinds {
		shares[position] = 1
		if projectHoldsMemoryShare(kind) {
			shares[position] = share
		}
	}
	return shares
}

// projectHoldsMemoryShare says whether a child of kind holds a share of the run's half: a Go module, whose cohere-go
// reads the share, and a TypeScript program, checked in the child's own process, both under the memory policy and
// both able to grow large. A Swift package is checked by cohere-swift, a Swift process the policy never governs, and
// a format project holds almost nothing and ends fast.
func projectHoldsMemoryShare(kind projectKind) bool {
	return kind == projectKindGoModule || kind == projectKindTypeScriptProgram
}

// projectChildEnvironment is the environment runProject starts a project's child with: environment, this process's,
// with what this run tells the child set and what it must not inherit taken out, each argument as runProject's.
// cacheDirectory is the project's folder below the run root's (cohere_invocation_handed_cache_directory.go).
func projectChildEnvironment(
	environment []string,
	project discoveredProject,
	label string,
	startedIn string,
	yieldFile string,
	openPath string,
	summaryPath string,
	memoryShare int,
	cacheDirectory string,
) []string {
	// The verdict descriptor is this run's: a child's verdict reaches this process as its exit code, and
	// only the merged one may answer the caller.
	child := append(withoutVariable(withoutVariable(environment, VerdictVariable), projectYieldVariable),
		projectKindVariable+"="+string(project.Kind), projectLabelVariable+"="+label, runDepthVariable+"=1")
	child = append(withoutVariable(child, cache_directory.Variable), cache_directory.Variable+"="+cacheDirectory)
	child = append(withoutVariable(child, startedInVariable), startedInVariable+"="+startedIn)
	if yieldFile != "" {
		child = append(child, projectYieldVariable+"="+yieldFile)
	}
	if openPath != "" {
		child = append(withoutVariable(child, openReportVariable), openReportVariable+"="+openPath)
	}
	child = withMemoryShare(withoutVariable(child, projectSummaryVariable), memoryShare)
	if summaryPath != "" {
		child = append(child, projectSummaryVariable+"="+summaryPath)
	}
	return child
}

// withMemoryShare is environment with memoryShareVariable set to share, or removed when share is 1, so a child alone
// takes the whole half and a child of a child is never divided twice by a value it inherited.
func withMemoryShare(environment []string, share int) []string {
	without := withoutVariable(environment, memoryShareVariable)
	if share <= 1 {
		return without
	}
	return append(without, memoryShareVariable+"="+strconv.Itoa(share))
}

// runProject runs one project's check as a child and keeps everything it printed. startedIn is where this run
// began, which the child is told (startedInVariable). yieldFile, when set, names what it yields to nearer projects
// (see ownership.go). memoryShare is how many project children share the run's half of available memory
// (projectMemoryShares). The child is held in children while it runs, so a signal to this run reaches it.
//
// separateStandardError keeps the child's stderr apart from its stdout, for `--json`, whose stdout a program
// reads one record per line. The human views keep the two together, in the order the child wrote them.
//
// environment is the run's, which the child is given less the verdict descriptor and this run's yield.
func runProject(
	invocation *cohereInvocation,
	environment []string,
	root string,
	startedIn string,
	project discoveredProject,
	label string,
	arguments []string,
	yieldFile string,
	openPath string,
	summaryPath string,
	memoryShare int,
	children *projectChildren,
	separateStandardError bool,
) projectRun {
	directory := filepath.Join(root, filepath.FromSlash(project.Directory))
	prefix := []string{"--directory", directory}
	if project.ConfigurationFile != "" {
		prefix = append(prefix, "--tsconfig", project.ConfigurationFile)
	}
	// Each child is the run's Self, or its executable, with the project's flags after it (childCommand).
	program, childArguments, childCommandError := invocation.childCommand(append(prefix, arguments...)...)
	if childCommandError != nil {
		return projectRun{project: project, label: label, exitCode: 1, runError: childCommandError}
	}
	child := exec.Command(program, childArguments...)
	// Started in the project, so its report does not add that it checked somewhere other than where it
	// started: the section's heading already says which project it is.
	placeChild(
		child,
		projectChildEnvironment(environment, project, label, startedIn, yieldFile, openPath, summaryPath, memoryShare,
			invocation.projectCacheDirectory(root, project.Directory)),
		directory,
	)
	var output bytes.Buffer
	var standardError bytes.Buffer
	child.Stdout = &output
	child.Stderr = &output
	if separateStandardError {
		child.Stderr = &standardError
	}

	started := time.Now()
	runError := children.run(child)
	run := projectRun{
		project:       project,
		label:         label,
		output:        output.Bytes(),
		standardError: standardError.Bytes(),
		elapsed:       time.Since(started),
	}
	if openPath != "" {
		run.open = readOpenReport(openPath)
	}
	if summaryPath != "" {
		run.summary = readProjectSummary(summaryPath)
	}
	var exited *exec.ExitError
	switch {
	case runError == nil:
	case errors.As(runError, &exited) && exited.ExitCode() > 0:
		run.exitCode = exited.ExitCode()
	default:
		// Killed by a signal, or never started: a project that was not checked is a failure.
		run.exitCode = 1
		run.runError = runError
	}
	return run
}

// withoutVariable is an environment with one variable removed, its name matched as this system matches one
// (variableNamesMatch).
func withoutVariable(environment []string, name string) []string {
	kept := make([]string, 0, len(environment))
	for _, entry := range environment {
		if entryName, _, hasValue := strings.Cut(entry, "="); !hasValue ||
			!variableNamesMatch(runtime.GOOS, entryName, name) {
			kept = append(kept, entry)
		}
	}
	return kept
}

// projectLabel names a project by its directory, the root by ".", or by its tsconfig's path when that is
// not the directory's tsconfig.json.
func projectLabel(project discoveredProject) string {
	if project.ConfigurationFile != "" {
		return path.Join(project.Directory, project.ConfigurationFile)
	}
	return project.Directory
}

// runLabels names each project of the run uniquely, in the run's order: its label, and for a project whose
// directory an earlier one of the run shares, the child beside it, as `. (Formats)` beside the Go workspace at `.`
// (#vyjvz9k). The first keeps the label alone, so a directory holding one project names it as it always did, and a
// summary, a failure line and a run-cache record each name one project.
func runLabels(projects []discoveredProject) []string {
	labels := make([]string, len(projects))
	taken := map[string]bool{}
	for index, project := range projects {
		label := projectLabel(project)
		if taken[label] {
			label = fmt.Sprintf("%s (%s)", label, project.Kind.label())
		}
		taken[label] = true
		labels[index] = label
	}
	return labels
}

// sectionHeading opens a project's section.
func sectionHeading(project discoveredProject) string {
	return fmt.Sprintf("== %s (%s) ==", projectLabel(project), project.Kind.label())
}

// summaryLine closes the report: how many projects were checked, of which kinds, how many failed, what
// was found and not run or not checked, and what the walk did not enter.
func summaryLine(found discovery, runs []projectRun) string {
	counts := map[projectKind]int{}
	failed := 0
	checkedCount := 0
	for _, checked := range runs {
		checkedCount++
		counts[checked.project.Kind]++
		if checked.exitCode != 0 {
			failed++
		}
	}
	kinds := []string{}
	for _, kind := range []projectKind{
		projectKindTypeScriptProgram,
		projectKindSwiftPackage,
		projectKindGoModule,
		projectKindFolder,
	} {
		if counts[kind] > 0 {
			kinds = append(kinds, fmt.Sprintf("%d %s", counts[kind], kind.label()))
		}
	}
	verdict := "every one green"
	if failed > 0 {
		verdict = fmt.Sprintf("%d failed", failed)
	}
	var notRunParts []string
	if len(found.Ownership.Solutions) > 0 || len(found.Ownership.Yielding) > 0 {
		notRunParts = append(
			notRunParts,
			fmt.Sprintf("%d solution tsconfigs, %d whose every file a nearer tsconfig owns",
				len(found.Ownership.Solutions), len(found.Ownership.Yielding)),
		)
	}
	if len(found.SwiftCoverage.Covered) > 0 {
		notRunParts = append(
			notRunParts,
			fmt.Sprintf("%d Swift packages another package's run covers", len(found.SwiftCoverage.Covered)),
		)
	}
	if len(found.LeftOutLanguages) > 0 {
		notRunParts = append(notRunParts, "left out: "+strings.Join(found.LeftOutLanguages, ", "))
	}
	notRun := ""
	if len(notRunParts) > 0 {
		notRun = "; not run: " + strings.Join(notRunParts, ", ")
	}
	return fmt.Sprintf(
		"projects: %d checked (%s), %s%s; not searched for projects: %d directories .gitignore ignores, "+
			"%d dependency, build, cache or fixture directories, %d nested repositories",
		checkedCount,
		strings.Join(kinds, ", "),
		verdict,
		notRun,
		found.Ignored,
		found.NeverDescended,
		len(found.NestedRepositories)+found.Submodules,
	)
}
