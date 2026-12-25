package go_language

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/modfile"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// moduleDescription is one owned module as the project record names it.
type moduleDescription struct {
	// directory is absolute.
	directory string
	path      string
	goVersion string
}

// describeProject reads the workspace, takes its census, decides which files are ours and in scope, and reads
// each of those once. It refuses a root that is not a Go root, and a path outside the root. The editor's save is
// scoped to its one path, and that file is read as the buffer (invocation.read). The go commands that wait on neither
// the census nor the reads start beside them (earlyStart); a refusal joins them before it returns, and a description
// keeps what still runs for the pipeline to join before its first load (describedProject.awaitStarted).
func describeProject(request invocation) (described *describedProject, describeError error) {
	started := time.Now()
	root := filepath.Clean(request.root)
	information, statError := os.Stat(root)
	if statError != nil {
		return nil, fmt.Errorf("reading the root %s: %w", root, statError)
	}
	if !information.IsDir() {
		return nil, fmt.Errorf("the root %s is not a directory", root)
	}
	diskReads := disk_reads.New()
	manifest := ""
	for _, name := range []string{"go.work", "go.mod"} {
		if _, manifestError := diskReads.Stat(filepath.Join(root, name)); manifestError == nil {
			manifest = filepath.Join(root, name)
			break
		}
	}
	if manifest == "" {
		return nil, fmt.Errorf("%s holds neither a go.work nor a go.mod, so it is not a Go root", root)
	}
	// A go flags overlay spelled through a link names files go, started at the root resolved, never looks up, so every
	// go command of the run is handed a copy in the resolved form, before the first starts (#rtdekb1). The census, the
	// inputs record and every message read the overlay as given, givenGoFlags.
	givenGoFlags := os.Getenv("GOFLAGS")
	handedGoFlags, handedError := project.ResolvedFlagsOverlay(root, givenGoFlags, os.TempDir())
	if handedError != nil {
		return nil, fmt.Errorf("describing %s: %w", root, handedError)
	}
	if handedGoFlags != givenGoFlags {
		if setError := os.Setenv("GOFLAGS", handedGoFlags); setError != nil {
			return nil, fmt.Errorf("describing %s: handing go the overlay in resolved form: %w", root, setError)
		}
	}

	workspace, workspaceError := project.ReadWorkspaceThrough(diskReads, root)
	if workspaceError != nil {
		return nil, fmt.Errorf("reading the workspace at %s: %w", root, workspaceError)
	}
	children := &load.Children{Answers: request.standardLibrary.goAnswers}
	// contents are every readable file's bytes as readOurs read them, which the build constraints are judged from, so
	// none is opened again. go env starts before they are read, and its build context opens a file through held, which
	// reads them: load.constraintContext only stores held as the context's OpenFile and never calls it as it makes
	// the context, and the context is first opened through by the judging below, once readOurs has filled the map, so
	// nothing reads it before it is written.
	var contents map[string][]byte
	held := func(file string) ([]byte, bool) {
		fileContents, isRead := contents[file]
		return fileContents, isRead
	}
	// Only a run whose lint phase is asked for reads them, since that phase is where every extra build is loaded and
	// checked (runLint): a file said checked by a build is one that build's run checks.
	readsBuilds := request.checksEveryBuild() && request.requests(contract.PhaseLint)
	// Under `--timing` the lister states and the builds' go commands run where they always have, one at a time
	// (startChildrenFirst), so each measurement of their children's CPU is of its own commands alone. A run that asks
	// for neither types nor lint, as the editor's save, may never load, so it fetches no lister state it might not
	// read.
	timed := request.switches["timing"]
	loads := request.requests(contract.PhaseTypes) || request.requests(contract.PhaseLint)
	// Opened before the go commands start, since the early start reads and writes each build's build context there,
	// and handed to the pipeline, so the run has one system cache, one store and one set of shard stamps (newPipeline).
	shardStamps := cache.NewShardStamps(nil)
	system := openSystemCache(request, shardStamps)
	// Before the early start runs any go command, so every lister command of the run reads the same kept cache.
	children.ListerGoCache = system.listerGoCache()
	// A run that writes nothing before its first load has each answer whose lister state failed, as a vendored
	// workspace's does, listed by go list beside the reads too (#6tj6hxk), since what go list reads on disk is what
	// each of its loads would find. No session, and so no project store, is open yet here: each build's opens its own
	// once its go env has answered (lintCache), so this opens the store's listings of its own, read-only, under the
	// run's shard stamps: every executable identity shares them, so they need none of cohere-go's identity, unread
	// here (cache.OpenListings). Its read of a listing is the one the load's session would make first: a damaged entry
	// it removes, marking its shard moved, as that read would, and a whole one it leaves in place for the load to read
	// again.
	listsEarly := !timed && loads && request.writesNothingBeforeLoad()
	var listings load.ListingReader
	// A run that checks types or lints reads its kept listing's folders early (startReadingFolders), but not one under
	// `--timing`, whose steps' CPU is each its own, nor the editor's save, whose load lists its file's package alone.
	// Nor one narrowed to paths: the folders are read from the description's bytes, which hold every file of ours, and
	// the load holds the files inside the paths alone and parses the others from the disk. A file outside them, saved
	// between the two, would be judged by its old bytes and parsed from its new ones.
	readsFoldersEarly := !timed && loads && request.stdinPath == "" && len(request.paths) == 0 &&
		!request.switches["no-cache"]
	// Opened for either: a run narrowed to paths reads no folder early, and still lists nothing early whose answer is
	// kept.
	if (listsEarly || readsFoldersEarly) && !request.switches["no-cache"] {
		listings = keptListings{store: cache.OpenListings(request.projectCacheDirectory(), shardStamps)}
	}
	early := startEarly(workspace, held, children, system.contexts(), !timed && loads, readsBuilds,
		request.hostFetchHeld, listsEarly, listings)
	defer func() {
		// A refusal leaves no go command running.
		if describeError != nil {
			early.wait()
		}
	}()
	// The settings file's ignorePatterns, the entries the format walk reads too, leave their files out of what is
	// ours, so no fix, format or finding reaches a file the project declares not its own (#en9z6vh).
	ignores, ignoreReads, ignoresError := project.IgnoresFor(root, request.lintConfiguration)
	if ignoresError != nil {
		return nil, ignoresError
	}
	census, censusError := project.TakeCensus(workspace, ignores)
	if censusError != nil {
		return nil, fmt.Errorf("taking the census of %s: %w", root, censusError)
	}
	// A go flags overlay's virtual files are members of the census, each at its replacement's path (#b5shc3f). The
	// flags are the process's as given, the overlay the user named and not the copy go is handed (#rtdekb1).
	census, flagsOverlay, overlayError := project.ReadFlagsOverlay(root, strings.Fields(givenGoFlags), census,
		ignores)
	if overlayError != nil {
		return nil, fmt.Errorf("describing %s: %w", root, overlayError)
	}
	if len(flagsOverlay.Files) > 0 && request.requests(contract.PhaseFix) && !request.switches["no-fix"] &&
		request.stdinPath == "" {
		return nil, fmt.Errorf("the overlay %s the go flags name places %d files in the workspace, %s first, read "+
			"from %s, and a fix or a format there would write to a name no disk holds, so a run under it fixes "+
			"nothing: run it with --no-fix", flagsOverlay.File, len(flagsOverlay.Files),
			flagsOverlay.Files[0].Virtual, flagsOverlay.Files[0].Real)
	}
	// The editor's save writes nothing, but a save of an overlay member's file, at its replacement's path or its
	// virtual name, would be loaded where it stands, apart from the package go reads it in, so its format and wrap
	// would be judged against another package than the one it compiles in (#81c012z).
	for _, file := range flagsOverlay.Files {
		if request.stdinPath != "" && (request.stdinPath == file.Real || request.stdinPath == file.Virtual) {
			return nil, fmt.Errorf("the overlay %s the go flags name places %s at %s, and go reads it only as a file "+
				"of the package there, so a save of it would be judged against another package: check it with "+
				"--no-fix, which judges it where go reads it", flagsOverlay.File, file.Real, file.Virtual)
		}
	}
	placed, placedError := project.ResolvePlaced(request.placedFrom, request.placedPackages)
	if placedError != nil {
		return nil, fmt.Errorf("describing %s: %w", root, placedError)
	}
	placedFiles := map[string]project.Placed{}
	for _, each := range placed {
		for _, file := range each.Files {
			placedFiles[file.Real] = each
		}
	}
	modules, modulesError := describeModules(workspace)
	if modulesError != nil {
		return nil, modulesError
	}
	scope, scopeDescription, scopeError := readScope(root, request.paths)
	if scopeError != nil {
		return nil, scopeError
	}
	if request.stdinPath != "" {
		// Unchecked, unlike a path to narrow to: a save of a file outside the root, or of one not on disk yet, is not
		// refused but declined, as a file the run holds nothing for (runStdin).
		scope, scopeDescription = []string{request.stdinPath}, request.stdinPath
	}

	described = &describedProject{
		workspace:           workspace,
		census:              census,
		diskReads:           diskReads,
		ignoreReads:         ignoreReads,
		ignores:             ignores,
		manifest:            manifest,
		inScopeSet:          map[string]bool{},
		constrainedInScope:  map[string]bool{},
		assemblyInScope:     map[string]bool{},
		assemblyConstrained: map[string]bool{},
		foreignInScope:      map[string]bool{},
		placedInScope:       map[string]bool{},
		placedUnchecked:     map[string]bool{},
		exclusions:          map[string]string{},
		contents:            map[string][]byte{},
		children:            children,
		started:             early,
		fingerprints:        load.NewFingerprints(),
		systemCache:         system,
		shardStamps:         shardStamps,
		placed:              placed,
		placedFiles:         placedFiles,
		flagsOverlay:        flagsOverlay,
	}
	described.record = contract.ProjectRecord{
		Root:             root,
		Package:          packageName(workspace, modules),
		FilesInPackage:   len(census.Files),
		ScopeDescription: scopeDescription,
		Targets:          targets(modules, census.Files),
		Excluded:         []contract.ExcludedFile{},
	}
	for _, exclusion := range slices.Concat(census.Excluded, census.Assembly.Excluded, census.Foreign.Excluded) {
		described.exclusions[exclusion.File] = exclusion.Reason
	}
	for _, exclusion := range slices.Concat(census.Excluded, census.Assembly.Excluded) {
		described.record.Excluded = append(described.record.Excluded,
			contract.ExcludedFile{File: exclusion.File, Reason: exclusion.Reason, Source: exclusion.Source})
	}

	// Read, held and chosen for alike: an assembly file is read once, and asks for a build that compiles it, as a Go
	// file does.
	ours := census.OursWithAssembly()
	goFilesBeside := census.GoFilesBeside()
	described.assemblyReads = slices.Clone(census.Assembly.Ours)
	for _, beside := range goFilesBeside {
		described.assemblyReads = append(described.assemblyReads, beside...)
	}
	// In a run that reads builds, each file's read is held for the builds' selection, which takes it as soon as it is
	// read (heldReads); a run that reads none makes no slot. Abandoned on the way out: nothing returns between here and
	// readOurs filling every slot, so it guards a panic alone, which leaves no slot a reader waits on, and a refusal's
	// join above, deferred first, runs after it.
	var reads *heldReads
	if readsBuilds {
		reads = newHeldReads(ours)
		defer reads.abandon()
		// Started here, beside the reads, rather than beside the census: nothing between them refuses the run, and it
		// waits on go env and the ports first all the same.
		// A placed file is its placed package's build's alone, so no build of the workspace is chosen for it.
		choosing := census
		choosing.Ours = ours
		early.startReadingBuilds(workspace, withoutPlaced(choosing, placedFiles), request.targets, !timed, children,
			func(file string) ([]byte, error) {
				if _, isOurs := slices.BinarySearch(ours, file); isOurs {
					return reads.read(file)
				}
				// A Go file beside our assembly that is not ours, which go compiles all the same.
				return request.read(file)
			})
	}
	// A go flags overlay's member is in scope where its virtual name is, the place go reads it at, as well as where it
	// stands.
	overlaidInScope := map[string]bool{}
	for _, file := range flagsOverlay.Files {
		overlaidInScope[file.Real] = insideScope(file.Virtual, scope)
	}
	inScope := func(file string) bool {
		return insideScope(file, scope) || overlaidInScope[file]
	}
	described.insidePaths = inScope
	var readable []string
	var unread []unreadFile
	readable, contents, unread = readOurs(ours, reads, request.read, request.switches["single-threaded"])
	if readsFoldersEarly && len(readable) > 0 {
		early.startReadingFolders(workspace, listings, held, described.fingerprints)
	}
	for _, failed := range unread {
		isAssembly := census.Assembly.Holds(failed.file)
		// A file nothing could read is ours until something says otherwise; inside the scope it is a gap the run
		// names, and outside it the load says what it makes of the file.
		if inScope(failed.file) {
			described.unreadable = append(described.unreadable,
				contract.UnreadableRecord{File: failed.file, Error: unreadableSentence(failed.readError)})
			if !isAssembly {
				described.inScope = append(described.inScope, failed.file)
			}
		}
		if !isAssembly {
			described.record.FilesOurs++
		}
	}
	for _, file := range readable {
		if census.Assembly.Holds(file) {
			described.readableAssembly = append(described.readableAssembly, file)
			continue
		}
		described.readableOurs = append(described.readableOurs, file)
	}
	// Only the files read are judged, from the bytes just read, every readable file and not only those in scope; a file
	// the judging had to open and could not would refuse all.
	goEnvironment, goEnvironmentError := early.hostGoEnvironment()
	constrained, constraintsError := load.ExcludedByConstraints(described.readableOurs, goEnvironment,
		goEnvironmentError)
	if constraintsError != nil {
		return nil, fmt.Errorf("describing %s: %w", root, constraintsError)
	}
	if len(readable) > 0 && goEnvironmentError != nil {
		// Assembly alone was read, which the constraints of Go files above say nothing of.
		return nil, fmt.Errorf("describing %s: %w", root, goEnvironmentError)
	}
	// A census that judged no file keeps no answer and reads no builds, so each load asks go env for its own, and the
	// early answer goes unread.
	if len(readable) > 0 {
		described.goEnvironment = goEnvironment
		described.builds, described.unbuiltReasons, described.buildsError = early.awaitBuilds()
		if refused, isRefused := errors.AsType[refusedTarget](described.buildsError); isRefused {
			return nil, refused
		}
	}
	constraintReasons := map[string]string{}
	for _, excluded := range constrained {
		constraintReasons[excluded.File] = excluded.Reason
	}
	hostBuild := project.Build{}
	if len(described.readableAssembly) > 0 {
		hostBuild = project.HostBuild(goEnvironment.Target())
	}
	// The Go files beside an assembly file, by path: as they were read where they are ours, from the disk where not.
	besideContents := func(assembly string) map[string][]byte {
		beside := map[string][]byte{}
		for _, file := range goFilesBeside[filepath.Dir(assembly)] {
			held, isOurs := contents[file]
			if !isOurs {
				var besideError error
				if held, besideError = request.read(file); besideError != nil {
					continue
				}
			}
			beside[file] = held
		}
		return beside
	}
	for _, file := range readable {
		// A generated file stays ours: format.Run skips it, and the driver keeps vet's findings there and withholds
		// our own rules', so excluding it here would hide the bugs a generator ships.
		reason, excluded := constraintReasons[file]
		compilesIn := func(extra project.Build) (bool, error) { return extra.Compiles(file, contents[file]) }
		if census.Assembly.Holds(file) {
			beside := besideContents(file)
			reason = hostBuild.AssemblyLeftOut(file, contents[file], beside)
			excluded = reason != ""
			compilesIn = func(extra project.Build) (bool, error) {
				return extra.AssemblyLeftOut(file, contents[file], beside) == "", nil
			}
		}
		if placedBy, isPlaced := placedFiles[file]; isPlaced {
			// A file the host's build compiles would be judged twice, once in each module, so it is never placed.
			if !excluded {
				return nil, fmt.Errorf("describing %s: %s is placed in %s, and the host's build compiles it where it "+
					"stands, so it would be judged twice: give it a build constraint no build of the workspace sets",
					root, file, placedBy.Label())
			}
			// Checked by its placed package's build, whatever the workspace's constraints make of it, and kept for its
			// //cohere:ignore comments, which the placed build's findings are suppressed by (lintPlaced).
			why, whyError := placedNotChecked(placedBy, request, goEnvironment, file, contents[file])
			if whyError != nil {
				return nil, fmt.Errorf("describing %s: %w", root, whyError)
			}
			reason := project.CheckedByPlaced(placedBy)
			if why != "" {
				reason = project.NotCheckedPlaced(placedBy, why)
				described.placedUnchecked[file] = true
			}
			described.record.Excluded = append(described.record.Excluded,
				contract.ExcludedFile{File: file, Reason: reason})
			// gofmt reads every one, whether its placed build checks it or not (formatCandidates).
			if inScope(file) {
				described.placedInPaths = append(described.placedInPaths, file)
			}
			if why == "" && inScope(file) {
				described.placedInScope[file] = true
				described.contents[file] = contents[file]
			}
			continue
		}
		if excluded {
			// In a run of every build a file an extra build compiles is checked by it, and said so; one no build
			// compiles keeps the constraint's reason, a gap, as every such file does under `--host-build-only`.
			checkedBy, checked, checkedError := checkingBuild(described.builds, compilesIn)
			if checkedError != nil {
				return nil, fmt.Errorf("describing %s: %w", root, checkedError)
			}
			if checked {
				reason = project.CheckedByBuild(checkedBy)
			} else if unbuiltReason, found := described.unbuiltReasons[file]; found {
				// Why no build compiles it, which says more than the host's constraint alone: no target platform
				// compiles it, or only another architecture does.
				reason = unbuiltReason
			}
			described.record.Excluded = append(described.record.Excluded,
				contract.ExcludedFile{File: file, Reason: reason})
			if inScope(file) {
				if census.Assembly.Holds(file) {
					described.assemblyConstrained[file] = true
				} else {
					described.constrainedInScope[file] = true
				}
				// Kept for another build that compiles it, whose //cohere:ignore comments here the merge across
				// builds reads (#72n9mq0); no phase of the host's build reads it.
				described.contents[file] = contents[file]
			}
			continue
		}
		// The project record counts Go files, and the lint record the assembly a rule was given beside them.
		if census.Assembly.Holds(file) {
			if inScope(file) {
				described.assemblyInScope[file] = true
				described.contents[file] = contents[file]
			}
			continue
		}
		described.record.FilesOurs++
		if inScope(file) {
			described.inScope = append(described.inScope, file)
			described.contents[file] = contents[file]
		}
	}
	// Read for their //cohere:ignore comments. One that cannot be read is said by the rule that fails to read it.
	foreign, foreignContents, _ := readOurs(slices.DeleteFunc(slices.Clone(census.Foreign.Ours),
		func(file string) bool { return !inScope(file) }), nil, request.read, request.switches["single-threaded"])
	for _, file := range foreign {
		described.foreignInScope[file] = true
		described.contents[file] = foreignContents[file]
	}
	slices.Sort(described.inScope)
	for _, file := range described.inScope {
		described.inScopeSet[file] = true
	}
	slices.SortFunc(described.record.Excluded, func(left contract.ExcludedFile, right contract.ExcludedFile) int {
		return cmp.Compare(left.File, right.File)
	})
	described.record.FilesInScope = len(described.inScope)
	described.record.AssemblyInScope = len(described.assemblyInScope)
	described.record.ElapsedMilliseconds = int(time.Since(started).Milliseconds())
	return described, nil
}

// unreadFile is a file of ours nothing could read, and why.
type unreadFile struct {
	file      string
	readError error
}

// readOurs reads each of files through read, as many at once as there are cores unless singleThreaded, holding each
// in its slot of reads as it is read when reads is not nil, and returns those it read, in files' order, with their
// bytes, and those it could not, in files' order too. Each read lands in its own file's place, so what the run names
// and in what order is the same whichever read finishes first. reads, when not nil, is of files.
//
// Mutates: reads holds every file's read
func readOurs(
	files []string, reads *heldReads, read func(file string) ([]byte, error), singleThreaded bool,
) ([]string, map[string][]byte, []unreadFile) {
	readContents := make([][]byte, len(files))
	readErrors := make([]error, len(files))
	bounded.ForEach(len(files), singleThreaded, func(index int) {
		readContents[index], readErrors[index] = read(files[index])
		if reads != nil {
			reads.hold(index, readContents[index], readErrors[index])
		}
	})
	var readable []string
	contents := make(map[string][]byte, len(files))
	var unread []unreadFile
	// Every read is written by the time ForEach has returned, so nothing waits here.
	for index, file := range files {
		if readErrors[index] != nil {
			unread = append(unread, unreadFile{file: file, readError: readErrors[index]})
			continue
		}
		readable = append(readable, file)
		contents[file] = readContents[index]
	}
	return readable, contents, unread
}

// describeModules reads each owned module's go.mod for the name and the go version the project record gives it.
func describeModules(workspace project.Workspace) ([]moduleDescription, error) {
	modules := make([]moduleDescription, 0, len(workspace.Modules))
	for _, module := range workspace.Modules {
		directory := filepath.Join(workspace.Root, filepath.FromSlash(module.Directory))
		goModPath := filepath.Join(directory, "go.mod")
		contents, readError := os.ReadFile(goModPath)
		if readError != nil {
			return nil, fmt.Errorf("reading %s: %w", goModPath, readError)
		}
		parsed, parseError := modfile.ParseLax(goModPath, contents, nil)
		if parseError != nil {
			return nil, fmt.Errorf("parsing %s: %w", goModPath, parseError)
		}
		described := moduleDescription{directory: directory, path: module.Path}
		if parsed.Module != nil {
			described.path = parsed.Module.Mod.Path
		}
		if parsed.Go != nil {
			described.goVersion = parsed.Go.Version
		}
		modules = append(modules, described)
	}
	return modules, nil
}

// packageName is the project record's `package`: the workspace's directory name, or a module root's module path.
func packageName(workspace project.Workspace, modules []moduleDescription) string {
	if !workspace.FromWorkspace && len(modules) == 1 && modules[0].path != "" {
		return modules[0].path
	}
	return filepath.Base(workspace.Root)
}

// targets is one project target per module: its path (its directory when go.mod names none), and the files go
// sees in it. A file belongs to the module whose directory is the deepest one holding it, since an owned module
// nested in another is a module of its own.
func targets(modules []moduleDescription, files []string) []contract.ProjectTarget {
	counts := make([]int, len(modules))
	for _, file := range files {
		owner, ownerDepth := -1, -1
		for index, module := range modules {
			if insideScope(file, []string{module.directory}) && len(module.directory) > ownerDepth {
				owner, ownerDepth = index, len(module.directory)
			}
		}
		if owner >= 0 {
			counts[owner]++
		}
	}
	described := make([]contract.ProjectTarget, 0, len(modules))
	for index, module := range modules {
		name := cmp.Or(module.path, module.directory)
		described = append(described, contract.ProjectTarget{
			Name: name, Kind: "module", Files: counts[index], LanguageMode: module.goVersion,
		})
	}
	return described
}

// readScope checks each path the command line named and says what they narrow to, in words relative to the
// root. No paths is the whole project, described as nothing.
func readScope(root string, paths []string) ([]string, string, error) {
	if len(paths) == 0 {
		return []string{root}, "", nil
	}
	scope := make([]string, 0, len(paths))
	described := make([]string, 0, len(paths))
	for _, path := range paths {
		cleaned := filepath.Clean(path)
		relative, relativeError := filepath.Rel(root, cleaned)
		if relativeError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, "", fmt.Errorf("%s is outside the root %s, so the run cannot narrow to it", path, root)
		}
		if _, statError := os.Stat(cleaned); statError != nil {
			return nil, "", fmt.Errorf("reading %s, a path the run was narrowed to: %w", path, statError)
		}
		scope = append(scope, cleaned)
		described = append(described, filepath.ToSlash(relative))
	}
	return scope, strings.Join(described, ", "), nil
}

// insideScope reports whether file is one of the paths, or inside one of them.
func insideScope(file string, scope []string) bool {
	for _, path := range scope {
		if file == path || strings.HasPrefix(file, path+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// unreadableSentence says why a file could not be read, without the path the record already names.
func unreadableSentence(readError error) string {
	var pathError *fs.PathError
	if errors.As(readError, &pathError) {
		return pathError.Err.Error()
	}
	return readError.Error()
}

// withoutPlaced is census with every placed file left out of its files and its own, for build selection, which never
// chooses a build of the workspace for a file its placed package's build checks (#hkd0np1).
func withoutPlaced(census project.Census, placedFiles map[string]project.Placed) project.Census {
	if len(placedFiles) == 0 {
		return census
	}
	kept := census
	kept.Files = slices.DeleteFunc(slices.Clone(census.Files), func(file string) bool {
		_, isPlaced := placedFiles[file]
		return isPlaced
	})
	kept.Ours = slices.DeleteFunc(slices.Clone(census.Ours), func(file string) bool {
		_, isPlaced := placedFiles[file]
		return isPlaced
	})
	return kept
}

// placedNotChecked is why the run won't check file, a file placedBy places, holding contents, empty when it will
// (#hkd0np1): its module is missing, the run asks for no lint, the one phase that loads a placed package, so no
// run that lints nothing calls it checked, or its own constraints leave it out of the placed build, read as go reads
// them under the host's target and the package's tags.
func placedNotChecked(
	placedBy project.Placed,
	request invocation,
	goEnvironment *load.GoEnvironment,
	file string,
	contents []byte,
) (string, error) {
	switch {
	case placedBy.Missing != "":
		return placedBy.Missing, nil
	case !request.requests(contract.PhaseLint):
		return "is checked only by the lint phase, which this run does not run", nil
	case goEnvironment == nil:
		return "is not judged, since go env gave no target to judge its constraints under", nil
	}
	buildContext, goFlags := goEnvironment.Target()
	target := project.HostBuild(buildContext, goFlags)
	target.Tags = placedBy.Entry.Tags
	// Judged under the name go list reads it at, whose name carries no constraint, so the two agree.
	virtual := file
	for _, each := range placedBy.Files {
		if each.Real == file {
			virtual = each.Virtual
		}
	}
	compiled, compileError := target.Compiles(virtual, contents)
	if compileError != nil {
		return "", compileError
	}
	if !compiled {
		return fmt.Sprintf("leaves it out by its build constraints under %s", target), nil
	}
	return "", nil
}
