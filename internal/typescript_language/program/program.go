// Package program builds the type graph and hands the other phases a checker they call as a
// function.
//
// This is the claim the whole tool rests on. Standing in the checker's own language means
// `GetTypeAtLocation` is a function call rather than a subprocess: the tool this replaces spent
// 2.09s per run rebuilding a 9,530-file program in a separate process to answer four type
// questions, and 2.08s of a 2.25s run went to program construction rather than to rules.
//
// The program is built once, and every phase reads the same one.
package program

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/bundled"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/locale"
	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/cachedvfs"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Options controls how a graph is built.
type Options struct {
	// ConfigurationFileName is the tsconfig to build from. Relative paths resolve against CurrentDirectory.
	ConfigurationFileName string

	// CurrentDirectory is the working directory paths resolve against. Empty means the process's own.
	CurrentDirectory string

	// LibraryPath overrides where the lib.*.d.ts files come from.
	//
	// Empty means the ones embedded in our pinned typescript-go, which is the correct default: the
	// checker and its libs are one version, and mixing a newer lib into an older checker produces
	// spurious TS2550/TS2554, over a hundred of them on a large project. Point this at a specific
	// lib directory only when deliberately reproducing another toolchain's result.
	LibraryPath string

	// Checkers is how many checkers to create. Zero means the compiler's own default.
	//
	// It is the count that parallelizes the checking phase, not the graph build: construction is
	// parse and resolve, which this does not touch. Raising it trades memory for wall clock, since
	// each checker holds its own type tables.
	Checkers int

	// SingleThreaded forces one checker instead of one per core. Off by default; useful when a
	// measurement needs to be reproducible, or when a caller wants types from different files to be
	// comparable (types from two checkers cannot be mixed).
	SingleThreaded bool

	// Overlay is file contents that stand in for the disk's, by absolute path: an editor's unsaved
	// buffer, so the graph describes the text about to be saved rather than the text being replaced.
	// Nil reads everything from disk.
	Overlay map[string]string

	// ExtraRoots are declarations an embedder hands the program by content, in order, beside the files the
	// tsconfig names: Adamic's prelude, which declares what every Adamic file may call and which adamic holds,
	// never cohere (#d0m9ewb, Adamic's ruling on #m9d6b0p). Each is a declaration and nothing else. Its name is
	// an absolute path that is never read from disk, and it is served from memory as Overlay serves a file. It
	// is no project file, so it is never counted against the files the tsconfig named and never handed to lint,
	// format or a report, while every file the program checks sees what it declares. Nil hands none.
	ExtraRoots []RootDeclaration

	// FallbackModules are modules the build answers itself, each by one exact specifier, when the project's own
	// resolution answers it nowhere: cohere's settings type, `@system-inc/cohere/CohereConfiguration`, which a
	// project's Cohere.ts imports, answered from the declaration the running binary carries when no package is
	// installed (#znqn563). The program is built as it would be without them first. Only when some file imports
	// the specifier, every such import resolved to nothing, and no ambient module already declares it, is the
	// program built once more with the declaration added as an ambient module, an extra root. So an installed
	// package always wins, and a specifier that is any other name resolves, or fails, exactly as before. Nil
	// answers none.
	FallbackModules []FallbackModule

	// Roots, when set, is the program's file list, absolute paths, in place of the tsconfig's include and files:
	// a runtime's program is the closure of the files that start it, never a glob (#zbed9xx). Everything else still
	// comes from the tsconfig, its options, extends, paths and types. The guard holds the program to these as it
	// holds one to the tsconfig's own files, so a root the program fails to load is refused, and ProjectFiles is
	// these, or every project file the program holds when ProjectFileNames says which those are. The tsconfig must
	// set verbatimModuleSyntax, since a runtime's reach is read from its imports' syntax (Graph.RunTimeReach), which
	// only that option makes the truth. Nil builds from the tsconfig's own files; an empty list is refused, since a
	// program with no roots checks nothing.
	Roots []string

	// ProjectFileNames, with Roots, is which files are the project's, absolute paths: a runtime's program is handed
	// the project files of the program built from the project's own tsconfig (#zbed9xx). ProjectFiles is then every
	// file this program holds that is among them, the roots first, so a file the roots reach, by a type alone
	// included, is checked, fingerprinted and cached as the project's, and a library's declaration never is. The
	// types section, the shapes and the fingerprints all read ProjectFiles, so with the roots alone a file reached
	// only by type would have its diagnostics on a cold check and none on a warm one. A root not among them is refused,
	// since this program reports on its roots and that one is no file of the project's. Nil leaves ProjectFiles the
	// roots; given without Roots it is refused, since a program from the tsconfig's own files has its project files
	// already.
	ProjectFileNames []string

	// Inputs, when set, is told every path the build reads or looks for on disk, so the run cache can
	// record what this build depended on by observation rather than by a list. Nil records nothing and
	// costs nothing.
	Inputs *InputRecorder

	// ContentPack, when set, serves files whose stat is unchanged from the bytes recorded by earlier runs,
	// so they are not opened, and collects what this build read from disk. Nil reads everything from disk.
	ContentPack *ContentPack

	// LibraryParses, when set, serves the bundled lib files from one parse shared by every program built
	// with it, rather than parsing them for each program. Nil parses them per program, as before. See
	// LibraryParses.
	LibraryParses *LibraryParses

	// Batch, when set, is the disk a whole batch of builds reads, one memoized read-only snapshot taken at each
	// path's first touch, in place of the real disk (NewBatchFiles takes the base, so a test hands it a MemoryFS
	// and leaves FileSystem nil). The record's own Overlay still sits above it. It is refused beside FileSystem,
	// ContentPack or CheckedStats, which each stand for a different disk. Without a stat per read the program
	// keeps no read identities, so ReadUnchanged answers false. See BatchFiles.
	Batch *BatchFiles

	// BatchParses, when set, serves the project files read from Batch from one parse shared by every program built
	// with it. Refused without Batch, whose text and hash it keys by. Nil parses every file per program. See
	// BatchParses.
	BatchParses *BatchParses

	// Timing, when set, is filled with what the build cost by part. Nil reads no clocks and wraps
	// nothing, so a build nobody is timing costs what it did before this existed. See GraphTiming.
	Timing *GraphTiming

	// FileSystem, when set, is the disk the build reads instead of the real one: a MemoryFS, for a test
	// that builds its fixture from a map. The bundled lib files are laid over it as over the real disk.
	// Nil reads the real disk, as before.
	FileSystem vfs.FS

	// Yielded is files this tsconfig includes that a nearer one owns, by absolute path: they stay in the
	// program, so every type question about them is answered, and leave ProjectFiles, so no phase lints
	// them or reports their diagnostics here. Nil yields nothing. See ReadProjectConfiguration, and discovery's
	// ownership in the command.
	Yielded map[string]struct{}

	// OtherProjects is the tsconfigs, absolute paths, of the other projects whose runs report beside this one's. A file
	// this program imports that one of them names is that project's to report, so it leaves ImportedFiles. They are
	// read only when the program imports a file its own tsconfig doesn't name. Nil when no other project runs.
	OtherProjects []string

	// CheckedStats, when set, answers the build's existence checks and stats from what the run cache's check found
	// at each path it statted this run, rather than asking the disk again. Beneath the input recorder, so a run
	// cache still records every path the build asked about. Nil asks the disk. See StatSnapshot.
	CheckedStats *StatSnapshot

	// Listings, when set, serve the build's directory listings from ones already read, discovery's, rather
	// than reading those directories again. Beneath the input recorder, so a run cache still records every
	// listing the build asked for. Nil reads every listing from disk. See DirectoryListings.
	Listings *DirectoryListings
}

// FallbackModule is one module the build answers when the project does not (Options.FallbackModules): the exact
// specifier a file imports it by, and the text of a declaration file, which the build serves as the module's
// body.
type FallbackModule struct {
	Specifier   string
	Declaration string
}

// RootDeclaration is one declaration an embedder hands the program (Options.ExtraRoots): an absolute path that
// names it in a diagnostic, and its text.
type RootDeclaration struct {
	Name     string
	Contents []byte
}

// rootState is what the disk says about a file the config named, read now rather than from the build's
// cache, which still remembers the tree as it was when the config was globbed.
type rootState int

const (
	rootAbsent rootState = iota
	rootUnreadable
	rootReadable

	// rootUnsupported: it exists and reads, and its extension is none the compiler takes as source, so the
	// program leaves it out on purpose: Adamic's `.a` in a tsconfig without `"sourceExtensions": [".a"]`.
	rootUnsupported
)

// rootsVerdict is what a build's unloaded roots mean.
type rootsVerdict int

const (
	// rootsComplete: every file the config named is in the program.
	rootsComplete rootsVerdict = iota

	// rootsMoved: every missing root is gone from disk, so the tree changed between the two reads.
	rootsMoved

	// rootsUnreadable: a missing root exists but cannot be read.
	rootsUnreadable

	// rootsUnsupported: a missing root exists and reads, and the compiler takes no file of its extension
	// as source, so the config named a file the program was never going to hold. Genesis's five `.a` files
	// read as the casing defect below until this was told apart (#d0m9ewb).
	rootsUnsupported

	// rootsUnmatched: a missing root exists and is readable, so the program loaded it under a path the
	// config's name does not canonicalize to. This is the casing defect the original guard was for.
	rootsUnmatched
)

// Build resolves a tsconfig and constructs the program and its checkers.
//
// Every failure here is loud. A tsconfig that does not exist, one that does not parse, one whose
// options are contradictory, and one that matches no files are four different errors rather than
// four flavors of an empty result, because the whole point of this package is that a run which
// checked nothing must not be able to look like a run that found nothing.
func Build(options Options) (*Graph, error) {
	graph, buildOnceError := buildOnce(options)
	if buildOnceError != nil {
		return nil, buildOnceError
	}

	// The config's file list and the program's loaded files are two reads of the tree, a moment
	// apart. A file deleted or replaced between them is listed but cannot be loaded, which is routine
	// when many writers share the tree: an atomic save, a throwaway probe. That is a moved tree, not a
	// broken config, so it gets one fresh build, from a fresh filesystem cache, before anything is
	// reported. Measured on 2026-10-03: with a root listed and unloadable, the guard this replaced
	// panicked and blamed path casing.
	verdict, missing := graph.timedVerify(options)
	if verdict == rootsMoved {
		firstMissing := missing
		graph, buildOnceError = buildOnce(options)
		if buildOnceError != nil {
			return nil, buildOnceError
		}
		verdict, missing = graph.timedVerify(options)
		if verdict == rootsMoved {
			// A file absent at the first read as well was never there for the build to lose: the config
			// names a file that does not exist, which tsc reports as TS6053, and no rerun will change it.
			neverThere := filesIn(missing, firstMissing)
			if len(neverThere) > 0 {
				return nil, fmt.Errorf("program: the config %s names %s, which is not there (TS6053): File "+
					"not found", graph.ConfigurationFileName, describeRoots(neverThere))
			}
			return nil, fmt.Errorf("program: files %s named disappeared before they could be read, in two "+
				"builds in a row: %s. Something is rewriting the tree faster than a build; run again once "+
				"it settles", graph.ConfigurationFileName, describeRoots(missing))
		}
	}

	switch verdict {
	case rootsUnreadable:
		return nil, fmt.Errorf("program: %d of the files %s named exist but could not be read, so the "+
			"program left them out: %s. Linting the rest would silently skip them",
			len(missing), graph.ConfigurationFileName, describeRoots(missing))
	case rootsUnsupported:
		return nil, errors.New(unsupportedRootsMessage(graph.ConfigurationFileName, missing))
	case rootsUnmatched:
		return nil, errors.New(
			projectFilesMismatchMessage(len(graph.namedRoots), len(graph.projectFiles)),
		)
	}
	if fallbacks := graph.unansweredFallbacks(options.FallbackModules); len(fallbacks) > 0 {
		answered := options
		answered.FallbackModules = nil
		answered.ExtraRoots = slices.Clone(options.ExtraRoots)
		for _, fallback := range fallbacks {
			answered.ExtraRoots = append(answered.ExtraRoots, fallbackDeclaration(graph, fallback))
		}
		return Build(answered)
	}
	// After verifying, which holds the program to every root, so the widened list starts from roots all loaded.
	if options.Roots != nil && options.ProjectFileNames != nil {
		if widenError := graph.widenProjectFiles(options.ProjectFileNames); widenError != nil {
			return nil, widenError
		}
	}
	// After verifying, which holds the program to every file the config named, yielded ones included.
	graph.yield(options.Yielded)
	graph.importedFiles = graph.findImportedFiles(options)
	return graph, nil
}

// classifyMissingRoots decides what a set of named-but-unloaded roots means.
//
// A pure function of what the disk says, so every verdict is tested directly. The order is the order
// of seriousness: one readable root that did not match is a real defect however many others vanished,
// so it wins over everything. A root of an extension the compiler doesn't take is the config's to fix,
// and wins over an unreadable root and a moved tree, and an unreadable root wins over one that vanished.
func classifyMissingRoots(missing []string, inspect func(string) rootState) rootsVerdict {
	if len(missing) == 0 {
		return rootsComplete
	}
	verdict := rootsMoved
	for _, fileName := range missing {
		switch inspect(fileName) {
		case rootReadable:
			return rootsUnmatched
		case rootUnsupported:
			verdict = rootsUnsupported
		case rootUnreadable:
			verdict = max(verdict, rootsUnreadable)
		}
	}
	return verdict
}

// inspectRootOnDisk asks the real disk, past every cache, what is at a path now.
func inspectRootOnDisk(fileName string) rootState {
	if _, statError := os.Stat(fileName); statError != nil {
		return rootAbsent
	}
	file, openError := os.Open(fileName)
	if openError != nil {
		return rootUnreadable
	}
	// Ignored: the file was opened read-only, only to learn whether it can be, so closing it loses nothing.
	file.Close()
	return rootReadable
}

// checkExtraRoots is the program root name of each extra declaration, refusing one whose name is not an absolute
// path or names another's: a relative name would resolve against whichever directory a build ran in, and two of
// one name would be one file the overlay keeps the last of.
func checkExtraRoots(roots []RootDeclaration) ([]tspath.RootedFilePath, error) {
	names := make([]tspath.RootedFilePath, 0, len(roots))
	seen := make(map[string]bool, len(roots))
	for _, root := range roots {
		if !tspath.IsRootedDiskPath(root.Name) {
			return nil, fmt.Errorf("an extra root declaration is named %q, which is not an absolute path", root.Name)
		}
		normalized := tspath.NormalizePath(root.Name)
		if seen[normalized] {
			return nil, fmt.Errorf("two extra root declarations are named %s", normalized)
		}
		seen[normalized] = true
		names = append(names, tspath.RootedFilePath(normalized))
	}
	return names, nil
}

// checkRoots is roots as the program's file names, refusing a list that is empty or names a path that is not
// absolute, and a tsconfig without verbatimModuleSyntax, which a program built from roots needs to say which of
// its imports load a module at run time (see Options.Roots).
func checkRoots(
	configurationFileName string,
	parsedCommandLine *tsoptions.ParsedCommandLine,
	roots []string,
) ([]tspath.RootedFilePath, error) {
	if parsedCommandLine.CompilerOptions().VerbatimModuleSyntax != core.TSTrue {
		return nil, fmt.Errorf("%s does not set verbatimModuleSyntax, so a program built from roots can't tell "+
			"an import that loads its module at run time from one that names types only: set "+
			"\"verbatimModuleSyntax\": true in it or in the file it extends", configurationFileName)
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("a program from %s was given no roots, so it would check nothing",
			configurationFileName)
	}
	names := make([]tspath.RootedFilePath, 0, len(roots))
	for _, root := range roots {
		if !tspath.IsRootedDiskPath(root) {
			return nil, fmt.Errorf("a root of a program from %s is %q, which is not an absolute path",
				configurationFileName, root)
		}
		names = append(names, tspath.RootedFilePath(tspath.NormalizePath(root)))
	}
	return names, nil
}

// filesIn is the names in candidates that are also in present, in candidates' order.
func filesIn(candidates []string, present []string) []string {
	return slices.DeleteFunc(slices.Clone(candidates), func(fileName string) bool {
		return !slices.Contains(present, fileName)
	})
}

// describeRoots names the first few missing roots, so an error points at files rather than a count.
func describeRoots(fileNames []string) string {
	const shown = 3
	if len(fileNames) <= shown {
		return strings.Join(fileNames, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(fileNames[:shown], ", "), len(fileNames)-shown)
}

// buildOnce resolves the config and builds the program from it, once, without checking that every
// named file was loaded. Build does that, because only it can decide to build again.
func buildOnce(options Options) (*Graph, error) {
	if options.BatchParses != nil && options.Batch == nil {
		return nil, errors.New("a batch parse cache was given with no batch files, and it takes its text from them")
	}
	// The cache reads a file's text from the batch beneath the recorder, so a run recording its inputs would miss every
	// file the cache serves and replay over a change to one.
	if options.BatchParses != nil && options.Inputs != nil {
		return nil, errors.New("a batch parse cache was given beside an input recorder, " +
			"which would not see the files the cache serves")
	}
	if options.Batch != nil &&
		(options.FileSystem != nil || options.ContentPack != nil || options.CheckedStats != nil) {
		return nil, errors.New("batch files were given beside a file system, content pack or checked stats, " +
			"each of which is a different disk: give the batch its base instead")
	}
	currentDirectory := options.CurrentDirectory
	if currentDirectory == "" {
		workingDirectory, workingDirectoryError := os.Getwd()
		if workingDirectoryError != nil {
			return nil, fmt.Errorf("resolving the current directory: %w", workingDirectoryError)
		}
		currentDirectory = workingDirectory
	}
	currentDirectory = tspath.NormalizePath(currentDirectory)

	if options.ConfigurationFileName == "" {
		return nil, errors.New("no tsconfig given: a type graph needs a config to know what belongs in it")
	}
	configurationFileName := options.ConfigurationFileName
	if !tspath.IsRootedDiskPath(configurationFileName) {
		configurationFileName = tspath.CombinePaths(currentDirectory, configurationFileName)
	}
	configurationFileName = tspath.NormalizePath(configurationFileName)

	// bundled.WrapFS overlays the embedded lib.*.d.ts files onto the real disk, so `lib.dom.d.ts`
	// resolves without anything being installed. cachedvfs memoizes stat and readdir: config
	// resolution and module resolution ask the same directories about the same files repeatedly, and
	// on a 9,530-file program that repetition is most of the syscall traffic.
	//
	// The input recorder wraps the real disk innermost: beneath the memoizing layer, so it sees each path
	// about once, and beneath the lib overlay, so the embedded libs never reach it.
	//
	// The content pack is beneath even that, so a file it serves is still a file the recorder saw read, and so
	// are the run cache's check's answers, so a path they answer is still a path the recorder saw asked about.
	var disk vfs.FS = osvfs.FS()
	if options.FileSystem != nil {
		disk = options.FileSystem
	}
	marks := &byteOrderMarks{}
	if options.Batch != nil {
		// It reads through a byteOrderMarkFileSystem of its own, one for every program of the batch.
		disk, marks = options.Batch, options.Batch.marks
	} else {
		disk = &byteOrderMarkFileSystem{FS: disk, marks: marks}
	}
	if options.Listings != nil {
		disk = &listingFileSystem{FS: disk, listings: options.Listings}
	}
	// Without a pack, the program still records the stat each file was read under, so ReadUnchanged can answer.
	var identities *readIdentities
	if options.ContentPack != nil {
		disk = options.ContentPack.wrap(disk, marks)
	} else if options.Batch == nil {
		identities = &readIdentities{byPath: map[string]fileIdentity{}}
		disk = &identityFileSystem{FS: disk, identities: identities}
	}
	var checkedAnswers atomic.Int64
	if options.CheckedStats != nil {
		disk = &checkedStatsFileSystem{FS: disk, snapshot: options.CheckedStats, answered: &checkedAnswers}
	}
	if options.Inputs != nil {
		disk = &recordingFileSystem{FS: disk, recorder: options.Inputs}
	}
	// Timed just beneath the cache, so it counts the calls that reach the disk (or the pack), and what the
	// recorder costs them, but not the ones the cache answered.
	var timedDisk *timingFileSystem
	var configurationDisk diskCounters
	var programDisk diskCounters
	if options.Timing != nil {
		options.Timing.Builds++
		timedDisk = &timingFileSystem{FS: disk}
		timedDisk.current.Store(&configurationDisk)
		disk = timedDisk
	}
	var fileSystem vfs.FS = cachedvfs.From(bundled.WrapFS(disk))
	extraRootNames, extraRootsError := checkExtraRoots(options.ExtraRoots)
	if extraRootsError != nil {
		return nil, extraRootsError
	}
	var overlaidMarks map[string]rule.ByteOrderMark
	if len(options.Overlay) > 0 || len(options.ExtraRoots) > 0 {
		overlay := maps.Clone(options.Overlay)
		if overlay == nil {
			overlay = make(map[string]string, len(options.ExtraRoots))
		}
		for _, root := range options.ExtraRoots {
			overlay[root.Name] = string(root.Contents)
		}
		overlaid := newOverlayFileSystem(fileSystem, overlay)
		fileSystem, overlaidMarks = overlaid, overlaid.marks
	}
	configurationReads := newConfigurationReads()
	fileSystem = &configurationReadsFileSystem{FS: fileSystem, reads: configurationReads}

	configurationStarted := time.Now()
	if !fileSystem.FileExists(tspath.RootedFilePath(configurationFileName)) {
		return nil, fmt.Errorf("no tsconfig at %s", configurationFileName)
	}

	// A nil extended-config cache is supported upstream and correct for a one-shot build: the cache
	// only pays off across repeated parses of the same `extends` chain within one process.
	parsedCommandLine, configurationErrors := tsoptions.GetParsedCommandLineOfConfigFile(
		tspath.RootedFilePath(configurationFileName),
		&core.CompilerOptions{},
		nil,
		tsoptions.NewDefaultParseConfigHost(fileSystem),
		nil,
	)
	configurationErrors, noInputsInErrors := withoutNoInputs(configurationErrors)
	if len(configurationErrors) > 0 {
		return nil, fmt.Errorf("reading %s: %w", configurationFileName, joinDiagnostics(configurationErrors))
	}
	if parsedCommandLine == nil {
		return nil, fmt.Errorf("reading %s: the config parsed to nothing", configurationFileName)
	}

	// A malformed option arrives on the config rather than in the returned error slice, and the two
	// channels do not overlap: an invalid `target` produces zero returned errors and one
	// GetConfigFileParsingDiagnostics entry. Checking only the slice, which is what reading the
	// signature suggests, means a config with a typo builds a program against silently wrong options
	// and reports whatever that produces as truth.
	//
	// Except a diagnostic about one option's name or value, an option TypeScript 7 no longer knows above
	// all: the graph builds over it, and it is reported with the program's own diagnostics (they include
	// the config's), so the options are never silently wrong. See configurationParsingOptionCodes.
	configurationFileDiagnostics, noInputsInDiagnostics := withoutNoInputs(
		parsedCommandLine.GetConfigFileParsingDiagnostics(),
	)
	if len(configurationFileDiagnostics) > 0 && !onlyOptionValueDiagnostics(configurationFileDiagnostics) {
		return nil, fmt.Errorf("reading %s: %w", configurationFileName, joinDiagnostics(configurationFileDiagnostics))
	}

	if options.Roots != nil {
		roots, rootsError := checkRoots(configurationFileName, parsedCommandLine, options.Roots)
		if rootsError != nil {
			return nil, rootsError
		}
		parsedCommandLine.ParsedConfig.FileNames = roots
	} else if options.ProjectFileNames != nil {
		return nil, fmt.Errorf("a program from %s was given the project's files and no roots, and only a program "+
			"built from roots takes them", configurationFileName)
	}

	// The config resolving to zero files is a configuration error, not a clean tree, unless the compiler's own
	// word for it is the only thing it said: TS18003 is how the compiler says a config's include matched no
	// file, which is a project with no file of its language and reads as one (see withoutNoInputs). Any file
	// the config did match, or any other diagnostic beside it, keeps this a failure.
	emptyProject := (noInputsInErrors || noInputsInDiagnostics) && len(parsedCommandLine.FileNames()) == 0
	if len(parsedCommandLine.FileNames()) == 0 && !emptyProject {
		return nil, fmt.Errorf("%s matched no files: check its include, files, and exclude", configurationFileName)
	}
	// The config's own files, kept apart before the embedder's declarations join the program's roots, so the
	// guard holds the program to what the tsconfig named and ProjectFiles is the project's alone.
	namedRoots := parsedCommandLine.FileNames()
	if len(extraRootNames) > 0 {
		parsedCommandLine.ParsedConfig.FileNames = append(slices.Clone(namedRoots), extraRootNames...)
	}
	if options.Timing != nil {
		options.Timing.Configuration += time.Since(configurationStarted)
		options.Timing.ConfigurationDisk = options.Timing.ConfigurationDisk.plus(configurationDisk.snapshot())
		timedDisk.current.Store(&programDisk)
	}

	libraryPath := options.LibraryPath
	if libraryPath == "" {
		libraryPath = bundled.LibPath().AsString()
	}
	// The last three arguments arrived with the move to `microsoft/TypeScript`. Nil is correct for all
	// three here: the extended-config cache only pays off across repeated parses of the same `extends`
	// chain within one process, `trace` is nil-guarded upstream and we have nowhere to route compiler
	// tracing, and the content mapper serves the language server rather than a one-shot check. The host
	// takes no current directory: since typed file paths (#64159) every name it is given is rooted, and
	// the program answers GetCurrentDirectory with its config's directory.
	compilerHost := compiler.NewCachedFSCompilerHost(fileSystem, tspath.RootedDirectoryPath(libraryPath), nil, nil, nil)

	singleThreaded := core.TSUnknown
	if options.SingleThreaded {
		singleThreaded = core.TSTrue
	}

	// The count goes onto the compiler options rather than being tracked beside them, so the compiler
	// and Workers() read the same number from the same place. A count kept alongside is a count that
	// can drift from the one the checkers were actually built with.
	checkerCount := options.Checkers
	if checkerCount <= 0 {
		checkerCount = defaultCheckerCount()
	}
	parsedCommandLine.CompilerOptions().Checkers = &checkerCount

	// The lib files TypeScript ships are never type-checked here, whatever the tsconfig says. A diagnostic
	// in one is never reported, since a run reports the files the tsconfig names and those are never
	// among them, so checking them was work whose output was thrown away: on a one-file program, 84ms of
	// a 88ms types phase and 0.10s of 0.12s user CPU, every cold run of every small project and about 260
	// launches of the test suite (#fay5rd1). A diagnostic about a file the tsconfig names comes from
	// checking that file, and the globals every checker merges at startup are merged either way.
	parsedCommandLine.CompilerOptions().SkipDefaultLibCheck = core.TSTrue

	// JSDocParsingMode used to be set here to parse JSDoc only where it can carry types. The option
	// was removed from ProgramOptions in the move to `microsoft/TypeScript` (the compiler now decides
	// per file rather than taking a program-wide mode), so there is nothing to pass and nothing to
	// preserve.
	// With shared lib parses, every load goes through the sharing host, the graph's included, so anything
	// that loads a file later shares as the build did.
	if options.LibraryParses != nil {
		compilerHost = &libraryParsesHost{CompilerHost: compilerHost, parses: options.LibraryParses}
	}

	// Beyond the lib files' host, so a bundled file still reaches it and the batch serves the rest.
	if options.BatchParses != nil {
		compilerHost = newBatchParsesHost(
			compilerHost,
			options.Batch,
			options.BatchParses,
			options.Overlay,
			extraRootNames,
		)
	}

	// The program is built through a timing host when the build is timed, and the graph keeps the plain
	// one either way, so nothing after the build reads through the instrument.
	var programHost compiler.CompilerHost = compilerHost
	var timedHost *timingHost
	if options.Timing != nil {
		timedHost = &timingHost{CompilerHost: compilerHost}
		programHost = timedHost
	}
	programStarted := time.Now()
	// The compiler fails a build only when its context is cancelled, and a build here has no caller to cancel
	// it, so the background context never does. The error is still a build that produced no program, and loud.
	builtProgram, newProgramError := compiler.NewProgram(context.Background(), compiler.ProgramOptions{
		Config:         parsedCommandLine,
		Host:           programHost,
		SingleThreaded: singleThreaded,
	})
	if newProgramError != nil {
		return nil, fmt.Errorf("building a program from %s: %w", configurationFileName, newProgramError)
	}
	if options.Timing != nil {
		options.Timing.Program += time.Since(programStarted)
		options.Timing.SourceFileLoads += timedHost.loads.Load()
		options.Timing.SourceFileSummed += time.Duration(timedHost.summed.Load())
		options.Timing.ProgramDisk = options.Timing.ProgramDisk.plus(programDisk.snapshot())
		if options.ContentPack != nil {
			// The pack's counts are cumulative over its life, which is this build and any rebuild before it,
			// so they are read rather than added.
			options.Timing.PackServed, options.Timing.PackRead, _ = options.ContentPack.Counts()
		}
		options.Timing.CheckedAnswers += checkedAnswers.Load()
	}
	if builtProgram == nil {
		return nil, fmt.Errorf("building a program from %s produced nothing", configurationFileName)
	}

	// The same guard one layer down, and it is not redundant with the one above: the config can match
	// files that the program then fails to load. Both are loud, and neither is an empty success. A config that
	// named no file at all has no root to load, and its program holds none, as emptyProject says.
	if len(builtProgram.GetSourceFiles()) == 0 && !emptyProject {
		return nil, fmt.Errorf("the program built from %s contains no source files", configurationFileName)
	}

	configurationReads.finish(configurationFiles(
		configurationFileName,
		parsedCommandLine,
		builtProgram.RangeResolvedProjectReference,
	))
	return &Graph{
		Program:               builtProgram,
		Configuration:         parsedCommandLine,
		ConfigurationFileName: configurationFileName,
		Anchor:                NewPathAnchorOn(currentDirectory, parsedCommandLine.CaseSensitivity()),
		namedRoots:            namedRoots,
		emptyProject:          emptyProject,
		contentPack:           options.ContentPack,
		readIdentities:        identities,
		byteOrderMarks:        marks,
		overlaidMarks:         overlaidMarks,
		configurationReads:    configurationReads,
	}, nil
}

// unsupportedRootsMessage says which named files the compiler takes as no source, and how a tsconfig makes it
// take them. It never says casing: on 2026-11-30 Genesis's five `.a` files read "named 5, 0 matched, a
// path-canonicalization mismatch", which sent two readers to look at casing that was fine.
func unsupportedRootsMessage(configurationFileName string, missing []string) string {
	return fmt.Sprintf("program: %d of the files %s named have an extension the compiler doesn't take as "+
		"source, so the program left them out: %s. TypeScript's and JavaScript's own extensions are source "+
		"under the right options; any other, such as Adamic's .a, is source only when the tsconfig names it, "+
		"as in \"sourceExtensions\": [\".a\"]. Linting the rest would silently skip them",
		len(missing), configurationFileName, describeRoots(missing))
}

// projectFilesMismatchMessage says what went wrong and where to look.
//
// Split out so a test can assert the wording. A panic reading only "mismatch" sends the next reader
// to the tsconfig, which is the one place the fault is not.
func projectFilesMismatchMessage(named int, matched int) string {
	return fmt.Sprintf(
		"program: the tsconfig named %d files but only %d matched the program's own paths. "+
			"This is a path-canonicalization mismatch, not an empty project: the compiler lowercases "+
			"Path() on a case-insensitive filesystem while the config keeps its original casing. "+
			"Linting the %d that matched would silently skip the other %d.",
		named, matched, matched, named-matched,
	)
}

// defaultCheckerCount is how many checkers we ask for when nobody says otherwise.
//
// The compiler's own default is a fixed 4, which was chosen for a machine we are not on: on a
// 16-core box it leaves the checking phase at a 2.6x speedup where the hardware allows more, so the
// ceiling was the setting rather than the workload. Measured on a large project, 9,982 files:
//
//	checkers   types    allocated
//	       4   942ms      2,150MB
//	       8   758ms      2,483MB
//	      16   686ms      2,944MB
//	      32   762ms      3,467MB
//
// The curve turns over after core count, so this tracks `GOMAXPROCS` rather than hardcoding 16: a
// fixed 16 would oversubscribe a 4-core machine for the same reason a fixed 4 undersubscribes this
// one. The diagnostic count was 2 at every setting, which is the part that makes the speed
// trustworthy: a checking phase that got faster by checking less reports fewer findings, and this
// one does not.
//
// Memory is the trade and it is real: 37% more allocated between 4 and 16. That is affordable on a
// developer machine and worth watching if this ever runs somewhere small.
//
// And it stops at checkerCeiling, where the whole run's wall stops improving. Measured 2026-10-05 on this
// 16-core machine (#xwv641q): a cold run of a large project, pinned at one commit, on cache's interleaved pairs,
// medians of 4 rounds at load about 4 to 8:
//
//	checkers   wall    user     sys     allocated   objects
//	       8   2.23s   16.58s   3.77s   10.15 GB    112.8M
//	      10   2.02s   18.03s   4.12s   10.29 GB    113.3M
//	      12   1.93s   18.75s   4.22s   10.37 GB    113.6M
//	      14   1.94s   18.94s   4.24s   10.49 GB    113.9M
//	      16   1.92s   19.28s   4.24s   10.64 GB    114.4M
//
// Past 12 a checker buys no wall and costs CPU and memory, and a profile pair put that cost in the runtime
// acquiring memory (madvise, page zeroing), not in checkers repeating each other's types. A machine with
// 12 cores or fewer, most laptops, runs one per core as before; whether their knee sits lower is
// unmeasured.
func defaultCheckerCount() int {
	return checkerCountFor(runtime.GOMAXPROCS(0))
}

// checkerCeiling is the most checkers a build asks for unasked. See defaultCheckerCount.
const checkerCeiling = 12

// checkerCountFor is the default checker count for a machine with this many cores: one per core, from one
// to checkerCeiling.
func checkerCountFor(cores int) int {
	return min(max(cores, 1), checkerCeiling)
}

// toPath normalizes a file name the way the compiler keys its file table, so a lookup by path finds
// the file the compiler stored rather than a near-miss that differs only in case or separators.
func toPath(fileName string, currentDirectory string, caseSensitivity tspath.CaseSensitivity) tspath.PathKey {
	return caseSensitivity.PathKey(
		tspath.RootedPath(tspath.GetNormalizedAbsolutePath(fileName, tspath.RootedDirectoryPath(currentDirectory))),
	)
}

// joinDiagnostics turns compiler diagnostics into one error, capped so a config with a hundred
// problems reports the first few rather than a wall.
func joinDiagnostics(diagnostics []*ast.Diagnostic) error {
	const shown = 5

	messages := make([]error, 0, min(len(diagnostics), shown)+1)
	for index, diagnostic := range diagnostics {
		if index == shown {
			messages = append(messages, fmt.Errorf("and %d more", len(diagnostics)-shown))
			break
		}
		messages = append(messages, fmt.Errorf("TS%d: %s", diagnostic.Code(), diagnostic.Localize(locale.Locale{})))
	}
	return errors.Join(messages...)
}
