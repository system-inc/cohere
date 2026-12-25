package go_language

import (
	"maps"
	"slices"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// describedProject is what the run looks at, read once before the first record, since each part of it can
// refuse the run and a refusal must come before any record.
type describedProject struct {
	workspace project.Workspace

	// census is the workspace's census, which the builds a run of every build checks are read from (project.BuildsFor).
	census project.Census

	// readableOurs are the census's files that are ours and could be read, before the build constraints narrow
	// them: what the load accounts for. An unreadable file is left out, since the load
	// reads each file it accounts for and one it cannot open fails it whole; the file is already a record.
	readableOurs []string

	// goEnvironment is go env's answer the census read the build constraints by, which every load of the run takes
	// in place of asking again, nil when the census judged no file (#f53yra8).
	goEnvironment *load.GoEnvironment

	// children is the run's account of the go commands its loads start, and of those started once its first load has
	// begun, for the lint record (#sktb2y8). It is made here, since the census asks the run's first go env, and every
	// go list under that answer is recorded in it. Nil, as a test's hand-made project has it, records nothing.
	children *load.Children

	// started is the go commands describeProject started beside its census and its reads that may still run (see
	// earlyStart), which the pipeline waits for before its first load (awaitForked) and joins before it returns
	// (awaitStarted). Nil, as a test's hand-made project
	// has it, started none.
	started *earlyStart

	// fingerprints are the run's first, which started has the folders of the host's listing read into beside the
	// description (earlyStart.startReadingFolders) and the pipeline's loads read (openedFingerprints).
	fingerprints *load.Fingerprints

	// systemCache is the run's system cache, opened before the go commands describeProject starts, which keep each
	// build's build context in it, and handed to the pipeline (newPipeline), with shardStamps, the run's stamps of its
	// stores' shard directories, which its store holds. Nil, as a test's hand-made project has it, for the pipeline to
	// open its own.
	systemCache *systemCache
	shardStamps *cache.ShardStamps

	// builds are what a run of every build checks, the host's first, read from the census before the first record
	// (readBuilds), so the project record names a file only another build compiles as checked by it, and the lint
	// phase checks these and reads them no second time (otherBuilds). Nil under `--host-build-only`, and when the
	// census judged no file. buildsError is why they could not be read, which the lint phase notes, leaving the run
	// incomplete, and leaves every file the host's build constraints exclude a gap.
	builds      []project.Build
	buildsError error

	// unbuiltReasons are why each file no build compiles is left so, by path, from the build selection (readBuilds),
	// which the project record names in place of the host's constraint reason (#ntamp9e).
	unbuiltReasons map[string]string

	// manifest is the root's go.work, or its go.mod for a module root: where a diagnostic that names no file
	// is placed, since the driver refuses a finding with no position.
	manifest string

	// record is the project record.
	record contract.ProjectRecord

	// diskReads is what reading the workspace, taking its census and looking for a generated file's generator asked the
	// disk through, which the inputs record names. Nil, as a test's hand-made project has it, names nothing.
	diskReads *disk_reads.Reads

	// ignoreReads are the settings files read to decide which files the ignorePatterns leave out, and each one looked
	// for and not found, which the inputs record names (project.IgnoresFor).
	ignoreReads project.IgnoreReads

	// ignores are the settings file's ignore entries the census left files out by, which the index's witness asks too
	// (nothingToList).
	ignores settings_file.IgnoreScope

	// inScope are the files that are ours, not excluded, and inside the paths, sorted; unreadable ones too.
	inScope    []string
	inScopeSet map[string]bool

	// constrainedInScope are the readable files that are ours and inside the paths but that the build constraints
	// leave out on this platform: no phase here reads them, and a rename proven under the platform that builds one
	// may write it.
	constrainedInScope map[string]bool

	// assemblyInScope are the readable `.s` files that are ours and inside the paths and that the host's build
	// compiles, and assemblyConstrained those its build constraints leave out, which another build may compile. They
	// are apart from inScope and constrainedInScope, whose files gofmt and the type checker read. readableAssembly are
	// every readable one of ours, inside the paths or not, as readableOurs are the Go files.
	assemblyInScope     map[string]bool
	assemblyConstrained map[string]bool
	readableAssembly    []string

	// foreignInScope are the readable C files, headers and other languages' sources that are ours and inside the paths
	// (project.Census.Foreign), whose build lines vet's buildtag and directive judge from every build that checks the
	// package, whether it compiles the file or not. A finding in one is the run's to write, and none is counted as
	// checked, since no other rule reads it.
	foreignInScope map[string]bool

	// assemblyReads are the files that say which builds compile the project's assembly: each `.s` file of ours and the
	// Go files beside it, the project's own or not. A build may load none of them, so the inputs record names them.
	assemblyReads []string

	// placed are the settings' placed packages, resolved (#hkd0np1), and placedFiles each placed file's package by its
	// path on the disk. A placed file is ours and checked by its placed package's build alone: no build of the
	// workspace's is read from it (project.BuildsFor), and the project record says so (project.CheckedByPlaced).
	placed      []project.Placed
	placedFiles map[string]project.Placed

	// flagsOverlay is the overlay the run's go flags name, read into the census (project.ReadFlagsOverlay, #b5shc3f):
	// each of its members is counted, read, judged and named at its replacement's path, and every load of the workspace
	// names it there (flagsOverlayNames). A FlagsOverlay of no File when the go flags name none.
	flagsOverlay project.FlagsOverlay

	// placedInScope are the placed files of ours inside the paths that a placed package's build checks
	// (project.CheckedByPlaced). No build of the workspace reads them, and no writer of the run writes one: they are
	// apart from constrainedInScope, which the workspace's builds, their merge and the rename read.
	placedInScope map[string]bool

	// placedUnchecked are the placed files no build checks, each named so by the project record with why
	// (project.NotCheckedPlaced): its module is missing, or its own constraints leave it out under its package's tags.
	placedUnchecked map[string]bool

	// exclusions is why each file of the census that is not ours is left out, by its path, in the census's words.
	exclusions map[string]string

	// insidePaths is whether a file lies inside the paths the run names, as every file does in one that names none. Nil
	// only in a description a test makes by hand, which names none.
	insidePaths func(file string) bool

	// placedInPaths are the placed files of ours inside the paths, whether a placed build checks them or not, in the
	// census's order. gofmt reads them as it reads every file of ours (formatCandidates, #wb98e07).
	placedInPaths []string

	// contents are the in-scope files that could be read, as they were read, the build constraints' too
	// (constrainedInScope), for the other builds that compile them. A writer replaces a file's bytes here and never
	// writes into the ones held: the run's suppression indexes (suppressionIndexes) take the same slice to mean the
	// same bytes, so a write into one in place would leave a stale index and a directive covering the wrong line.
	contents map[string][]byte

	// unreadable are the in-scope files that could not be read, each written before the first phase.
	unreadable []contract.UnreadableRecord
}

// flagsOverlayNames is the go flags overlay's path map (project.RealNames) that every load of the workspace is handed,
// nil when the overlay has no member.
func (described *describedProject) flagsOverlayNames() map[string]string {
	if described == nil || len(described.flagsOverlay.Files) == 0 {
		return nil
	}
	return project.RealNames(described.flagsOverlay.Files)
}

// awaitStarted joins every go command describeProject started beside its census and its reads (#q9ezwvw), each to its
// end, so none outlives the run (pipeline.joinChildren).
func (described *describedProject) awaitStarted() {
	if described.started != nil {
		described.started.wait()
	}
}

// openedSystemCache is the run's system cache and the shard stamps its store holds: the ones describeProject opened,
// or new ones for a test's project, nil or made by hand, which opened none.
func (described *describedProject) openedSystemCache(request invocation) (*systemCache, *cache.ShardStamps) {
	if described != nil && described.systemCache != nil {
		return described.systemCache, described.shardStamps
	}
	shardStamps := cache.NewShardStamps(nil)
	return openSystemCache(request, shardStamps), shardStamps
}

// openedFingerprints are the run's first fingerprints: the ones describeProject has the folders read into
// (startReadingFolders), or new ones for a test's project, nil or made by hand.
func (described *describedProject) openedFingerprints() *load.Fingerprints {
	if described != nil && described.fingerprints != nil {
		return described.fingerprints
	}
	return load.NewFingerprints()
}

// awaitForked returns once every go command describeProject started that the run's first load waits for has ended,
// and every extra build predicted to fork nothing after its go env has started that, whose go env may run on beside
// the host's listing (earlyStart.awaitForked, #sfjj2rh). awaitStarted joins them all.
func (described *describedProject) awaitForked() {
	if described.started != nil {
		described.started.awaitForked()
	}
}

// readable are the in-scope files that could be read, in order: the files a phase that reads source is given.
func (described *describedProject) readable() []string {
	files := make([]string, 0, len(described.contents))
	for _, file := range described.inScope {
		if _, read := described.contents[file]; read {
			files = append(files, file)
		}
	}
	return files
}

// inHostScope reports whether a finding of the host's build in file is the run's to write: a Go or assembly file in
// scope that the build compiles.
func (described *describedProject) inHostScope(file string) bool {
	return described.inScopeSet[file] || described.assemblyInScope[file]
}

// constrainedFrom reports whether file is one in scope the host's build constraints leave out, Go or assembly.
func (described *describedProject) constrainedFrom(file string) bool {
	return described.constrainedInScope[file] || described.assemblyConstrained[file]
}

// inAnyBuildsScope reports whether a finding of any build in file is the run's to write: inHostScope, or a file in the
// paths the host's build constraints leave out, which another build compiles.
func (described *describedProject) inAnyBuildsScope(file string) bool {
	return described.inHostScope(file) || described.constrainedFrom(file)
}

// writesFindingsIn reports whether a finding of any build in file is the run's to write: inAnyBuildsScope, or a file of
// another language in the paths, whose build lines are judged.
func (described *describedProject) writesFindingsIn(file string) bool {
	return described.inAnyBuildsScope(file) || described.foreignInScope[file]
}

// foreignJudgedIn are the files of foreignInScope beside the Go of packages the rules analyze (hasFileInScope), each
// once, in order: those whose build lines were judged, so whose //cohere:ignore comments the run holds to use.
func (described *describedProject) foreignJudgedIn(analyzed []*packages.Package) []string {
	judged := map[string]bool{}
	for _, each := range analyzed {
		if !described.hasFileInScope(each) {
			continue
		}
		for _, file := range slices.Concat(each.OtherFiles, each.IgnoredFiles) {
			if described.foreignInScope[file] {
				judged[file] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(judged))
}

// leftOutJudgedIn are the Go and assembly files in scope that a build leaves out of the packages the rules analyze
// (hasFileInScope), each once, in order: those only the rules that read such files judged there
// (rules.JudgesLeftOutFiles).
func (described *describedProject) leftOutJudgedIn(analyzed []*packages.Package) []string {
	judged := map[string]bool{}
	for _, each := range analyzed {
		if !described.hasFileInScope(each) {
			continue
		}
		for _, file := range each.IgnoredFiles {
			if described.inAnyBuildsScope(file) {
				judged[file] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(judged))
}

// readableWithAssembly are the files of the host's build whose //cohere:ignore comments the run reads: readable, and
// the assembly in scope, in order.
func (described *describedProject) readableWithAssembly() []string {
	files := described.readable()
	for file := range described.assemblyInScope {
		files = append(files, file)
	}
	slices.Sort(files)
	return files
}

// hasFileInScope reports whether a package to analyze holds a file in scope, under this build or another
// (inAnyBuildsScope), which is what makes it one the rules analyze. A package with none, every file of it ignored
// by git or outside the paths, is loaded for what imports it and its facts, and never linted, so a file the project
// record names as excluded is never walked or counted as checked; its findings were dropped already.
func (described *describedProject) hasFileInScope(analyzed *packages.Package) bool {
	return slices.ContainsFunc(analyzed.GoFiles, described.inAnyBuildsScope) ||
		slices.ContainsFunc(analyzed.OtherFiles, described.inAnyBuildsScope)
}

// countedAsWalked reports whether the lint record counts a file the rules were given as walked: one in scope. A package
// with a file in scope can hold others: one git ignores or one outside the paths, which the rules still read as the
// package's and which the run did not check, and the file the cgo tool generates for the package in the build cache,
// which is nobody's to check.
func (described *describedProject) countedAsWalked(file string) bool {
	return described.inHostScope(file)
}

// inCensus reports whether the project's census lists file, Go, assembly or another language's, ours or left out.
func (described *describedProject) inCensus(file string) bool {
	// The census's files are sorted (project.TakeCensus).
	_, isGo := slices.BinarySearch(described.census.Files, file)
	return isGo || described.census.Assembly.Holds(file) || described.census.Foreign.Holds(file)
}

// reasonOutOfScope is what the project says of file that makes a finding in it not the run's to write, and
// findings_account.Unexplained where it says nothing, when a run that drops the finding has lost it. It says nothing of
// a file its census doesn't list, as one in the build cache.
func (described *describedProject) reasonOutOfScope(file string) findings_account.Reason {
	if !described.inCensus(file) {
		return findings_account.Unexplained
	}
	if exclusion, isExcluded := described.exclusions[file]; isExcluded {
		switch exclusion {
		case project.IgnoredByGit:
			return findings_account.IgnoredByGit
		case project.InRepositoryOfItsOwn:
			return findings_account.InRepositoryOfItsOwn
		}
		if _, isIgnored := project.IgnoredKindOf(exclusion); isIgnored {
			return findings_account.IgnoredBySettings
		}
		return findings_account.Unexplained
	}
	switch {
	case described.insidePaths != nil && !described.insidePaths(file):
		return findings_account.OutsideNamedPaths
	case described.placedInScope[file]:
		return findings_account.CheckedWherePlaced
	case described.placedUnchecked[file]:
		return findings_account.PlacedUnchecked
	}
	return findings_account.Unexplained
}

// container is what the root is called in the run's words: a workspace when it holds a go.work, and otherwise a
// module.
func (described *describedProject) container() string {
	if described.workspace.FromWorkspace {
		return "workspace"
	}
	return "module"
}

// scopeWords says what the fix phase formatted, for its record's formatScope.
func (described *describedProject) scopeWords() string {
	if described.record.ScopeDescription != "" {
		return described.record.ScopeDescription
	}
	if described.workspace.FromWorkspace {
		return "every Go file in the workspace"
	}
	return "every Go file in the module"
}

// formatCandidates are the files gofmt reads, in order: every readable file of ours inside the paths, the host
// build's (readable), those its build constraints leave out (constrainedInScope), and the placed ones
// (placedInPaths). gofmt reads no types and needs no build to read a file, so a file another build or a placed
// package's build checks is formatted at its own path all the same, never left unchecked (#wb98e07).
func (described *describedProject) formatCandidates() []string {
	files := described.readable()
	for file := range described.constrainedInScope {
		files = append(files, file)
	}
	files = append(files, described.placedInPaths...)
	slices.Sort(files)
	return files
}
