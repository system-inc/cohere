package driver

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

/*
 * Nested repositories: a library checked out inside a project, such as libraries/structure in ahra
 * and libraries/structure/libraries/nexus inside it.
 *
 * A run at the project's root checks, lints, fixes and formats its submodules as it does its own files
 * (Kirk, 2026-12-12, #s1jv8bs), since a project owns all the code in its submodules and brings it into the
 * future. Each submodule's files are judged by its own Cohere.ts, or cohere's defaults when it keeps none
 * (Kirk, 2026-12-16, #r1wsj43, attachNestedConfigurations), never by the root's. Somebody else's code a
 * repository pins is the one honest ignore: an ordinary ThirdParty entry in the root's ignorePatterns, and
 * then it is neither read nor written, since a parent's ignore wins.
 *
 * A library has no tsconfig of its own, so a run started inside it finds the project above it and
 * checks that project's program, which holds the library's code. It writes that library and what is
 * below it, rooted at its own `.git`, and nothing outside it, so the commit it leaves belongs to the
 * library (#wzmrf71). `--no-fix` writes nothing anywhere, and reports each nested file a writing run
 * would rewrite.
 *
 * Before this, from Oct 3, a run at the root never wrote into a library and only reported its drift, so
 * every library needed a run of its own; phi_api met that over libraries/base on Dec 12.
 */

// writeRepositoryRoot is the repository a run started at start may write: the nearest directory at or
// above start that is a repository of its own, when that is below the project root, and the project
// root otherwise. Every repository below it is the run's to write too.
//
// Only a boundary strictly inside the project counts. The project's own `.git` is its root, and a
// project that is not a repository at all (a test fixture, a tarball) writes where it always did.
func writeRepositoryRoot(start string, projectRoot string) string {
	cleanProjectRoot := filepath.Clean(projectRoot)
	for directory := filepath.Clean(start); ; directory = filepath.Dir(directory) {
		relative, relativePathError := filepath.Rel(cleanProjectRoot, directory)
		if relativePathError != nil ||
			relative == "." ||
			relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return cleanProjectRoot
		}
		if format_files.HasOwnRepository(directory) {
			return directory
		}
	}
}

// runWriteRepositoryRoot is the repository this run may write (writeRepositoryRoot), started from where the run
// began. A project's run that discovery started (runDepthVariable) stands in its project's directory, and the
// directory the person ran cohere in arrives by startedInVariable instead. Read from the child's own directory, a run
// started in ahra's nexus, whose root also holds Swift and so runs each project as a child, would write ahra and
// never nexus, and its fix run would read green over nexus's unformatted files (#wzmrf71).
func runWriteRepositoryRoot(invocation *cohereInvocation, location projectLocation) string {
	start := location.ArgumentBase
	if startedIn := invocation.environmentValue(startedInVariable); startedIn != "" &&
		filepath.IsAbs(startedIn) &&
		invocation.environmentValue(runDepthVariable) != "" {
		// Placed under the real root when the parent that started this run named it through the link this run's root
		// was given as, so the two are compared in one spelling.
		start = location.placedUnderRoot(startedIn)
	}
	return writeRepositoryRoot(start, location.Root)
}

// narrowToStartingRepository is the files a run started inside a nested repository judges: that repository's, and
// the repositories below it, which are the files it may write (#r1wsj43). A repository whose root holds no project of
// its own, as Base and Structure hold no tsconfig, is located as the project above it, whose program is built whole so
// types and module resolution read every file. Its run covers its own files, as a named directory narrows a run,
// each judged by its own repository's settings, so the findings and counts are the root run's for those same files.
//
// Not widened to the files that import them, as a named path's dependent closure is: a parent's file that imports the
// library belongs to the parent, whose own run judges it. The whole tree, unchanged, when the run started in the
// project's own repository, repositoryRoot then being the project's root (writeRepositoryRoot).
//
// A file is matched to the repository by its path as the program spells it, which is the spelling the run was started
// under: the compiler names each file from the tsconfig the walk up found, and the repository is found by the same walk
// from the same start, so a root reached through a link (/tmp for /private/tmp) or a submodule linked in from elsewhere
// is spelled one way on both sides (TestARunStartedInsideANestedRepositoryThroughALinkJudgesTheSameFiles).
//
// The program's files left out are counted as outside the repository (outsideScopeReason), so a repository the
// program holds no file of ends as a run that checked nothing, and says why, never green over no file: the type check
// and lint check none (settleNothingChecked), while the run still formats the repository's own files.
//
// The repository's files the project only imports are in the scope for the type check alone
// (formatScope.importedAmong).
//
// Mutates: invocation the reason a file outside the repository was left out is the run's to say
func narrowToStartingRepository(
	invocation *cohereInvocation,
	graph *program.Graph,
	projectRoot string,
	repositoryRoot string,
	projectFiles []*ast.SourceFile,
) (formatScope, []*ast.SourceFile) {
	if filepath.Clean(repositoryRoot) == filepath.Clean(projectRoot) {
		return formatScope{Everything: true}, projectFiles
	}
	kept := make([]*ast.SourceFile, 0, len(projectFiles))
	index := map[string]struct{}{}
	fileNames := []string{}
	for _, sourceFile := range projectFiles {
		path := filepath.Clean(sourceFile.FileName().AsString())
		if !pathWithin(path, repositoryRoot) {
			continue
		}
		kept = append(kept, sourceFile)
		index[path] = struct{}{}
		fileNames = append(fileNames, path)
	}
	sort.Strings(fileNames)
	imported := map[tspath.PathKey]struct{}{}
	for _, sourceFile := range graph.ImportedFiles() {
		if pathWithin(filepath.Clean(sourceFile.FileName().AsString()), repositoryRoot) {
			imported[sourceFile.PathKey()] = struct{}{}
		}
	}
	relative, relativeError := filepath.Rel(projectRoot, repositoryRoot)
	if relativeError != nil {
		relative = repositoryRoot
	}
	request := "the files of nested repository " + filepath.ToSlash(relative)
	invocation.outsideScopeReason = "outside nested repository " + filepath.ToSlash(relative)
	return formatScope{
		FileNames:          fileNames,
		index:              index,
		Description:        request,
		RequestDescription: request,
		imported:           imported,
	}, kept
}

// wholeProjectsBeyondTheStart is the words for each Go or Swift project's run that judged its whole project, beyond the
// nested repository the run started inside (writeRepositoryRoot of startedIn), as `api (Go) judged its whole project,
// not only libraries/base`. A TypeScript run there narrows to that repository's files (narrowToStartingRepository); Go
// and Swift do not yet, so the footer names each one that judged more, rather than read as covering that repository
// alone. A project inside the starting repository judged only its files and is not named. None for a run started in
// the root's own repository.
func wholeProjectsBeyondTheStart(root string, runs []projectRun, startedIn string) []string {
	repository := writeRepositoryRoot(startedIn, root)
	if startedIn == "" || filepath.Clean(repository) == filepath.Clean(root) {
		return nil
	}
	relative, relativeError := filepath.Rel(root, repository)
	if relativeError != nil {
		relative = repository
	}
	var segments []string
	for _, checked := range runs {
		kind := checked.project.Kind
		if kind != projectKindGoModule && kind != projectKindSwiftPackage {
			continue
		}
		if pathWithin(filepath.Join(root, filepath.FromSlash(checked.project.Directory)), repository) {
			continue
		}
		segments = append(segments, checked.label+" ("+kind.label()+") judged its whole project, not only "+
			filepath.ToSlash(relative))
	}
	return segments
}

// unwritableRepository says why a run writing repositoryRoot may not write fileName, as the phrase a
// note prints: "the project outside X" when the file lies outside the root, as the project's files do for
// a run inside a library. Empty means the file is this run's to write, a nested repository's included.
func unwritableRepository(repositoryRoot string, fileName string) string {
	relative, relativePathError := filepath.Rel(filepath.Clean(repositoryRoot), filepath.Clean(fileName))
	if relativePathError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "the project outside " + repositoryRoot
	}
	return ""
}

// nestedDrift is one file in a nested repository that formatting rewrites, or, in Unchecked, one the
// formatter could not read, with Reason saying why.
type nestedDrift struct {
	// Repository is the nested repository's root, relative to the project.
	Repository string
	FileName   string
	Reason     string

	// NotWritten is the file's real path when a run that writes left it as it was because that path, every
	// link resolved, is outside the run's root (#td3zta2). Empty for every other file.
	NotWritten string
}

// nestedDriftCheck is what reading the nested repositories found, and on a run that writes, what it wrote.
type nestedDriftCheck struct {
	// Drift is each file formatting rewrites: written, on a run that writes (Wrote), and otherwise reported.
	Drift []nestedDrift

	// Wrote is whether the run wrote Drift's files, each but those with NotWritten set.
	Wrote bool

	// Repositories and Files are what was read, so a check that found nothing still says it looked.
	Repositories int
	Files        int

	// Unchecked is each nested file the formatter was asked about and could not read, such as one that does
	// not parse, so it was neither found to drift nor found clean.
	Unchecked []nestedDrift

	// Ignores is each format-ignore directive the pass found without a reason or over a node the formatter prints
	// the same, in the files it formatted, reported as the project's own are (format_ignores.go). Such a file is never
	// put on its repository's record as formatted, so the library's own run finds it again.
	Ignores []runFinding

	// LeftAsSaved is each file a run that writes left as somebody saved it while it was being formatted.
	LeftAsSaved []string

	// Checked is how many of those files went through the formatter: under `--format-all` every one, and
	// otherwise the ones not on their repository's record as formatted at their current bytes. The rest
	// were taken on the record's word, and the summary says so rather than counting them as read.
	Checked int

	// Walks is each repository's walk, for the caller to declare to the run cache, and Notes is what the
	// caller prints to stderr. Both are handed back rather than acted on here, because the check runs
	// beside the fix phase (see startNestedCheck) and neither the run cache nor stderr is the check's to
	// touch from another goroutine.
	Walks []format_files.Enumeration
	Notes []string
	// Unsaved is a note for each format record this check could not write, true of this run alone and so printed apart
	// from Notes, which a replay repeats (sayOfThisRun).
	Unsaved []string
}

// nestedFormatRecord is a nested repository's own format record, kept in its own cache table and never in
// the parent's, so it is the same record a run started inside that repository reads and writes.
//
// Only where that repository's cohere cache exists: made by a run inside it, or at the start of a run above it
// (prepareNestedCacheDirectories). The check itself creates nothing there, since creating the directory mid-run
// would move the repository's root after the run cache started its clock, which it rightly refuses to record
// (see program.RecordRunCache's readSince), so the first check after it would never replay. A library whose cache
// could not be made is formatted whole each check, as before the record.
func nestedFormatRecord(invocation *cohereInvocation, repositoryRoot string) *formatRecord {
	if invocation.cacheOff {
		return formatRecordOff(invocation, "the cache is off (--no-cache)")
	}
	if information, statError := os.Stat(
		invocation.cacheDirectory(repositoryRoot),
	); statError != nil || !information.IsDir() {
		return formatRecordOff(invocation, "no cohere cache is kept in "+repositoryRoot)
	}
	return loadFormatRecord(invocation, repositoryRoot)
}

// prepareNestedCacheDirectories creates the cohere cache of every repository root declares, and every one those
// declare, that keeps none yet, at the start of a run, where prepareCacheDirectory creates the project's own.
//
// The nested check reads each library's own format record, and only where its cache exists, so a library
// nobody had run cohere in kept no record, and every check formatted every one of its files: 2,074 files and
// 0.44 CPU-s of each edit run on an ahra clone, for every fresh clone, CI machine and new laptop, every run
// (#v0etgwx). Made here, before the run cache starts its clock and before discovery lists the tree, a
// directory created moves no root a recorded run has read.
//
// In every library, whatever its own ignore rules say of `.cache`: the directory is made by cache_directory.Make,
// so it ignores itself, and a run still leaves no untracked directory in a library (#f6y78ws). Until the cache
// ignored itself (#6vhp0vd) only a library whose rules ignored `.cache` got one. A directory that is there already is
// left as it is. The record in it is the library's own, the one a run inside the library reads and writes, and an
// entry still skips only bytes it proved are a fixed point, so drift in a library is reported as before.
func prepareNestedCacheDirectories(invocation *cohereInvocation, root string) {
	pending, declaredBelowError := declaredBelow(root, "")
	if declaredBelowError != nil {
		return
	}
	for len(pending) > 0 {
		relative := pending[0]
		pending = pending[1:]
		repositoryRoot := filepath.Join(root, relative)
		if !format_files.HasOwnRepository(repositoryRoot) {
			continue
		}
		if inner, declaredBelowError := declaredBelow(root, relative); declaredBelowError == nil {
			pending = append(pending, inner...)
		}
		// Ignored: a directory that could not be made costs this library what it cost before, a whole check.
		_ = cache_directory.Make(invocation.cacheDirectory(repositoryRoot))
	}
}

// checkNestedRepositories formats every submodule root declares, and every submodule those declare: on a run
// that writes (writeRoot not nil) it writes each file formatting rewrites, inside writeRoot alone, and otherwise
// it reports each one. It also keeps each submodule's format record, in that submodule's own cache table (never
// the parent's), only where its cache exists (see nestedFormatRecord), and only when the record learned
// something, so an edit in the project does not reformat every library file each run.
//
// Only declared submodules, and none an enclosing repository's ignorePatterns name (declaredNestedRepositories). Each
// submodule is walked by git's rules for its own repository, as git reads them inside it, by the root's ignore layers,
// the format ignore list and its ignorePatterns, judged at each file's path, and by the ignorePatterns of every
// repository between and of its own Cohere.ts beside them (EnumerateGovernedBy), so it leaves out what any names: each
// file is judged by its own repository's settings, which set its format options too, and a parent's ignore still wins
// (#r1wsj43). Its format record is the submodule's own, the one a run started there keeps: a cache placed by the
// repository that commits the file, which only ever skips a file proved formatted at its current bytes. Only the
// formatter is asked: a fix in a library's code is a finding the project's lint reports, at its position, and the
// fix phase writes it, so asking again here would count one problem twice.
func checkNestedRepositories(
	invocation *cohereInvocation,
	formatter fileFormatter,
	root string,
	formatAll bool,
	writeRoot *write_root.WriteRoot,
) (nestedDriftCheck, error) {
	check := nestedDriftCheck{Wrote: writeRoot != nil}
	repositories, notes, declaredNestedRepositoriesError := declaredNestedRepositories(root)
	check.Notes = append(check.Notes, notes...)
	if declaredNestedRepositoriesError != nil {
		return check, declaredNestedRepositoriesError
	}
	for _, relative := range repositories {
		repositoryRoot := filepath.Join(root, relative)
		check.Repositories++

		enumeration, enumerateError := formatter.EnumerateGovernedBy(repositoryRoot, root)
		if enumerateError != nil {
			return check, fmt.Errorf("reading nested repository %s: %w", relative, enumerateError)
		}
		check.Walks = append(check.Walks, enumeration)
		check.Files += len(enumeration.Files)

		// The repository's own record, the one a run inside it reads and writes, so a file either run saw
		// formatted at its current bytes is not formatted again here. An entry proves its bytes are a fixed
		// point of this formatter under these options, so skipping it cannot hide drift.
		record := nestedFormatRecord(invocation, repositoryRoot)
		// Judged as the project's own files are, so a file with a format-ignore finding is never on the library's
		// record as formatted, which a run inside the library would trust. The pass takes no directive out, even on a
		// run that writes: it only formats, and the library's own run is the one that fixes.
		ignores := newFormatIgnores(false)
		transform := record.observe(
			ignores.judging(savedDuringFormat(invocation, formatTransform(formatter)), formatter),
			formatter.OptionsFingerprint,
			ignores,
		)
		// `--format-all` is every file, nested ones included: the record says nothing about which files it
		// reads, and only learns from what the formatter sees, as at the top level.
		unformatted := enumeration.Files
		if !formatAll {
			unformatted = record.unformatted(enumeration.Files, formatter.OptionsFingerprint)
		}
		check.Checked += len(unformatted)
		for index, outcome := range formatNestedFiles(transform, unformatted, writeRoot) {
			if outcome.fileError != nil {
				return check, fmt.Errorf(
					"formatting %s in nested repository %s: %w",
					unformatted[index],
					relative,
					outcome.fileError,
				)
			}
			if outcome.drifted {
				check.Drift = append(check.Drift, nestedDrift{
					Repository: relative,
					FileName:   unformatted[index],
					NotWritten: outcome.notWritten,
				})
			}
			if outcome.leftAsSaved {
				check.LeftAsSaved = append(check.LeftAsSaved, unformatted[index])
			}
			if outcome.unchecked != "" {
				check.Unchecked = append(
					check.Unchecked,
					nestedDrift{Repository: relative, FileName: unformatted[index], Reason: outcome.unchecked},
				)
			}
			check.Ignores = append(check.Ignores, ignores.findingsOf(unformatted[index], outcome.text)...)
		}

		// Not writing it costs the next check a format of files already formatted, never a skip.
		if saveChangedError := record.saveChanged(enumeration.Files); saveChangedError != nil {
			check.Unsaved = append(check.Unsaved, fmt.Sprintf(
				"the format record of nested repository %s could not be written: %v",
				relative,
				firstLine(saveChangedError.Error()),
			))
		}
	}

	sort.Slice(check.Drift, func(first, second int) bool {
		return check.Drift[first].FileName < check.Drift[second].FileName
	})
	sort.Slice(check.Unchecked, func(first, second int) bool {
		return check.Unchecked[first].FileName < check.Unchecked[second].FileName
	})
	sort.SliceStable(check.Ignores, func(first, second int) bool {
		return check.Ignores[first].Path < check.Ignores[second].Path
	})
	return check, nil
}

// declaredNestedRepositories is every submodule root declares, and every one those declare, that is checked out,
// each relative to root, in the order a walk of the declarations meets them, and the note that names each one left
// out. Each is read from its own repository's `.gitmodules`: a walk also finds repositories cloned into ignored
// directories (ahra holds six under `projects/`), and those belong to nobody running here.
//
// A submodule the root's ignorePatterns name, at any depth, is somebody else's code the repository pins, such as
// cohere's TypeScript, typescript-go at a commit, and not its to format: it is neither read nor written, nor is
// anything it declares, and the run says so. That entry is the one way to keep a run's hands off a nested repository
// (#s1jv8bs). A submodule the ignorePatterns of a repository enclosing it name is left out the same way, since a
// parent's ignore wins at every level (#r1wsj43).
func declaredNestedRepositories(root string) ([]string, []string, error) {
	patterns, rootIgnorePatternsError := rootIgnorePatterns(root)
	if rootIgnorePatternsError != nil {
		return nil, nil, rootIgnorePatternsError
	}
	var notes []string
	// enclosing is each nested repository read so far, by its path relative to root, and the ignorePatterns of its
	// own settings, read as its walk reads them (format_options.Resolve).
	enclosing := map[string]format_options.Resolution{}
	notIgnored := func(declared []string) []string {
		kept := declared[:0:0]
		for _, relative := range declared {
			if settings_file.MatchAny(patterns, filepath.ToSlash(relative)) {
				notes = append(notes, fmt.Sprintf(
					"note: nested repository %s not read or written: the root's ignorePatterns match it",
					filepath.ToSlash(relative),
				))
				continue
			}
			if source := enclosingIgnoring(enclosing, relative); source != "" {
				notes = append(notes, fmt.Sprintf(
					"note: nested repository %s not read or written: the ignorePatterns of %s match it",
					filepath.ToSlash(relative),
					relativeWhereBelow(root, source),
				))
				continue
			}
			kept = append(kept, relative)
		}
		return kept
	}

	pending, declaredBelowError := declaredBelow(root, "")
	if declaredBelowError != nil {
		return nil, notes, declaredBelowError
	}
	pending = notIgnored(pending)
	var repositories []string
	for len(pending) > 0 {
		relative := pending[0]
		pending = pending[1:]
		repositoryRoot := filepath.Join(root, relative)
		if !format_files.HasOwnRepository(repositoryRoot) {
			// Declared and not checked out: there is nothing on disk to read.
			continue
		}
		own, resolveError := format_options.Resolve(repositoryRoot)
		if resolveError != nil {
			return nil, notes, fmt.Errorf("reading nested repository %s: %w", relative, resolveError)
		}
		enclosing[relative] = own
		inner, declaredBelowError := declaredBelow(root, relative)
		if declaredBelowError != nil {
			return nil, notes, declaredBelowError
		}
		pending = append(pending, notIgnored(inner)...)
		repositories = append(repositories, relative)
	}
	return repositories, notes, nil
}

// enclosingIgnoring is the settings file whose ignorePatterns, among those of the nested repositories enclosing
// relative, a path relative to the run's root, match it, read from that repository's root, the outermost's first, or
// "" when none does.
func enclosingIgnoring(enclosing map[string]format_options.Resolution, relative string) string {
	repositories := make([]string, 0, len(enclosing))
	for repository := range enclosing {
		repositories = append(repositories, repository)
	}
	sort.Slice(repositories, func(first, second int) bool {
		if len(repositories[first]) != len(repositories[second]) {
			return len(repositories[first]) < len(repositories[second])
		}
		return repositories[first] < repositories[second]
	})
	for _, repository := range repositories {
		within, withinError := filepath.Rel(repository, relative)
		if withinError != nil || within == "." || within == ".." ||
			strings.HasPrefix(within, ".."+string(filepath.Separator)) {
			continue
		}
		if settings_file.MatchAny(enclosing[repository].IgnorePatterns, filepath.ToSlash(within)) {
			return enclosing[repository].Source
		}
	}
	return ""
}

// takeNestedCheck reports the nested pass's answer and returns the findings it adds and the files it wrote, root
// being the project's, which a changed file's path is relative to. On a run that writes nothing each file
// formatting would rewrite is a finding, but for those in reported: the fix phase's would-change files, since a
// nested file a lint fix reaches is the fix phase's too, fixed and formatted there, and one finding is enough. On a
// run that writes, each file it wrote is listed with the fix phase's.
func takeNestedCheck(
	invocation *cohereInvocation,
	answer nestedCheckResult,
	root string,
	reported map[string]bool,
) (int, int) {
	// A failure reading a nested repository is a gap the footer names, never a stop: at adamic's root one stopped
	// the run before lint (#71njcj8).
	if answer.checkError != nil {
		invocation.summary.Gaps.NestedUnread = sentence.FromError(answer.checkError)
		return 0, 0
	}
	nested := answer.check
	for _, walk := range nested.Walks {
		declareFormatWalk(invocation, walk)
		noteFormatWalkGaps(invocation, walk)
	}
	for _, note := range nested.Notes {
		fmt.Fprintln(accountOutput(invocation, invocation.streams.errors), note)
	}
	showWarning(invocation)
	for _, note := range nested.Unsaved {
		sayOfThisRun(invocation, note)
	}

	findings := reportLeftAsSaved(invocation, invocation.streams.output, nested.LeftAsSaved)
	if nested.Wrote {
		var changed []changedFile
		for _, drift := range nested.Drift {
			if drift.NotWritten != "" {
				invocation.summary.Gaps.NotWritten = append(invocation.summary.Gaps.NotWritten,
					notWrittenFile{File: drift.FileName, RealPath: drift.NotWritten})
				continue
			}
			path := drift.FileName
			if relative, relativePathError := filepath.Rel(root, drift.FileName); relativePathError == nil &&
				!strings.HasPrefix(relative, "..") {
				path = relative
			}
			changed = append(changed, changedFile{Path: path, Formatted: true})
		}
		invocation.summary.Changed = append(invocation.summary.Changed, changed...)
		printChangedFiles(invocation, invocation.streams.output, changed)
	} else {
		// A file the fix phase already reports is its finding alone; the summary line below still counts it.
		unreported := nested
		unreported.Drift = nil
		for _, drift := range nested.Drift {
			if !reported[filepath.Clean(drift.FileName)] {
				unreported.Drift = append(unreported.Drift, drift)
			}
		}
		printNestedDrift(invocation, invocation.streams.output, unreported)
		findings += len(unreported.Drift)
		// In WouldChange, since each is a finding line, and apart in NestedWouldChange, so the footer sets it
		// against the nested files read rather than this project's (#hb90yfp).
		invocation.summary.WouldChange += len(unreported.Drift)
		invocation.summary.NestedWouldChange += len(unreported.Drift)
		invocation.summary.NestedWouldChangeConsidered += nested.Checked
	}
	// A format-ignore finding in a nested file is a finding in every mode, as the project's own are, but for one the
	// fix phase already reported, having formatted the same file.
	var ignores []runFinding
	for _, finding := range nested.Ignores {
		if !invocation.formatIgnores.reported(finding) {
			ignores = append(ignores, finding)
		}
	}
	findings += reportFormatIgnoreFindings(invocation, invocation.streams.output, ignores)
	// A nested file the formatter could not check is named in every mode and counted as a gap, as a file of the
	// project's own is outside --format-only (#zmt3tv5).
	for _, file := range nestedUnchecked(nested) {
		fmt.Fprintf(accountOutput(invocation, invocation.streams.errors), "note: %s not checked: %s\n",
			file.FileName, file.Reason)
	}
	invocation.summary.Gaps.NestedUnchecked = len(nested.Unchecked)
	printProvenance(invocation, accountOutput(invocation, invocation.streams.output), "%s\n", nestedSummary(nested))
	return findings, nestedWritten(nested)
}

// nestedCheckResult is checkNestedRepositories' answer, carried from the goroutine it ran on.
type nestedCheckResult struct {
	check      nestedDriftCheck
	checkError error
}

// startNestedCheck runs checkNestedRepositories on a goroutine of its own and hands back where its answer will
// arrive. A run that writes nothing starts it beside the project's fix phase, since the check then writes only
// the nested repositories' records and the two share no state. A run that writes starts it once the fix phase
// has written, since the fix phase writes nested files too, and a file it fixed and formatted is then a fixed
// point here rather than a second writer racing the first.
func startNestedCheck(
	invocation *cohereInvocation,
	formatter fileFormatter,
	root string,
	formatAll bool,
	writeRoot *write_root.WriteRoot,
) <-chan nestedCheckResult {
	answer := make(chan nestedCheckResult, 1)
	go func() {
		check, checkNestedRepositoriesError := checkNestedRepositories(
			invocation,
			formatter,
			root,
			formatAll,
			writeRoot,
		)
		answer <- nestedCheckResult{check: check, checkError: checkNestedRepositoriesError}
	}()
	return answer
}

// nestedOutcome is one nested file's answer from the formatter: whether formatting rewrites it, or why it
// could not be read or formatted.
type nestedOutcome struct {
	drifted   bool
	fileError error

	// text is the file's text as the pass left it, formatted, for its format-ignore findings to be looked up by.
	text string

	// unchecked is why the formatter declined the file, which for a file the walk offered it means the file
	// could not be read as its language (see unparseableSkipReason), or why its formatted text was refused.
	unchecked string

	// notWritten is the file's real path when a run that writes left it because a link leads it outside the
	// run's root.
	notWritten string

	// leftAsSaved is whether a run that writes left the file as somebody saved it while it was being formatted.
	leftAsSaved bool
}

// noNestedProposals is the fix phase's question with nothing to ask: the nested pass formats, and the fix
// phase has already written every fix the project's lint found in a nested file.
func noNestedProposals(string, string) ([]edit.Proposal, error) {
	return nil, nil
}

// formatNestedFiles formats each file at once, through as many workers as the fix phase's parallel pass uses,
// and answers in the files' order, so the report and the first error are the same as one file at a time. Each
// file goes through edit's own path, CheckFile, or FixAndTransformFile inside writeRoot on a run that writes, so
// the parse guard and the write are the fix phase's, and what `--no-fix` reports is what a writing run writes.
// Formatting is a parse and a print, pure per file, and no rule runs here.
func formatNestedFiles(transform edit.Transform, fileNames []string, writeRoot *write_root.WriteRoot) []nestedOutcome {
	outcomes := make([]nestedOutcome, len(fileNames))
	next := make(chan int, len(fileNames))
	for index := range fileNames {
		next <- index
	}
	close(next)

	var workers sync.WaitGroup
	for range max(1, parallelFormatWorkers()) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range next {
				var result edit.FileResult
				var fileError error
				if writeRoot != nil {
					result, fileError = edit.FixAndTransformFile(
						*writeRoot,
						fileNames[index],
						noNestedProposals,
						transform,
						1,
					)
				} else {
					result, fileError = edit.CheckFile(fileNames[index], noNestedProposals, transform, 1)
				}
				outcomes[index] = nestedOutcomeOf(result, fileError)
			}
		}()
	}
	workers.Wait()
	return outcomes
}

// nestedOutcomeOf is a nested file's outcome from edit's answer. A file the formatter declined, or whose
// formatted text was refused, is a gap in what the run read, named as the top level names it, never an error
// that ends the check (#zmt3tv5).
func nestedOutcomeOf(result edit.FileResult, fileError error) nestedOutcome {
	switch {
	case fileError != nil:
		return nestedOutcome{fileError: fileError}
	case result.TransformSkipped:
		return nestedOutcome{unchecked: result.TransformSkipReason}
	case len(result.Rejected) > 0:
		return nestedOutcome{unchecked: result.Rejected[0].Reason}
	case result.LeftAsSaved:
		return nestedOutcome{leftAsSaved: true}
	case result.NotWritten != "":
		return nestedOutcome{drifted: true, notWritten: result.NotWritten, text: result.Text}
	default:
		return nestedOutcome{drifted: result.Changed, text: result.Text}
	}
}

// declaredBelow is the submodules the repository at root/relative declares, each relative to root,
// sorted so the read and its report are in a stable order.
func declaredBelow(root string, relative string) ([]string, error) {
	declared, declaredSubmodulesError := declaredSubmodules(filepath.Join(root, relative))
	if declaredSubmodulesError != nil {
		return nil, declaredSubmodulesError
	}
	paths := make([]string, 0, len(declared))
	for path := range declared {
		paths = append(paths, filepath.Join(relative, filepath.FromSlash(path)))
	}
	sort.Strings(paths)
	return paths, nil
}

// nestedSummary is the check's line: what it read, split into the files the formatter checked and the
// files taken on their record's word, with what would change stated only of the checked ones. A check
// that took every file on the record's word says so, never a bare "0 would change" about files it did not
// read.
func nestedSummary(check nestedDriftCheck) string {
	line := fmt.Sprintf("nested repositories: %d read, %d files: ", check.Repositories, check.Files)
	onRecord := check.Files - check.Checked
	if check.Wrote {
		line += fmt.Sprintf("%d checked by the formatter, %d formatted", check.Checked, nestedWritten(check))
		if onRecord > 0 {
			line += fmt.Sprintf("; %d taken on their record's word as formatted at their current bytes", onRecord)
		}
		if len(check.Unchecked) > 0 {
			line += fmt.Sprintf("; %d the formatter could not read", len(check.Unchecked))
		}
		return line
	}
	switch {
	case check.Checked == 0 && onRecord > 0:
		line += fmt.Sprintf(
			"none checked by the formatter, all %d taken on their record's word as formatted at their current bytes",
			onRecord,
		)
	case onRecord == 0:
		line += fmt.Sprintf(
			"%d checked by the formatter, %d would change under their own run",
			check.Checked,
			len(check.Drift),
		)
	default:
		line += fmt.Sprintf(
			"%d checked by the formatter, %d would change under their own run; %d taken on their record's word as formatted at their current bytes",
			check.Checked,
			len(check.Drift),
			onRecord,
		)
	}
	if len(check.Unchecked) > 0 {
		line += fmt.Sprintf("; %d the formatter could not read", len(check.Unchecked))
	}
	return line
}

// nestedWritten is how many of the check's Drift files a run that writes wrote.
func nestedWritten(check nestedDriftCheck) int {
	if !check.Wrote {
		return 0
	}
	count := 0
	for _, drift := range check.Drift {
		if drift.NotWritten == "" {
			count++
		}
	}
	return count
}

// printNestedDrift reports each file formatting would rewrite on a run that writes nothing, as a finding, in
// the shape every other finding prints, naming its repository.
func printNestedDrift(invocation *cohereInvocation, out *bufio.Writer, check nestedDriftCheck) {
	for _, drift := range check.Drift {
		message := fmt.Sprintf(
			"the formatter would rewrite this file in nested repository %s, which a run without --no-fix formats",
			drift.Repository,
		)
		printFinding(invocation, out,
			runFinding{
				Path:      drift.FileName,
				Line:      1,
				Column:    1,
				Severity:  "error",
				Rule:      "format",
				MessageId: "nested-drift",
				Message:   message,
			},
			fmt.Sprintf("%s:1:1 - %s [format/nested-drift]\n", drift.FileName, message))
	}
}
