package load

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"go/parser"
	"go/token"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/package_walk"
	"github.com/system-inc/cohere/internal/go_language/timing"
)

// listingFormatVersion is hashed into every listing's key, so a listing kept in another shape is never read. A listing
// is checked against the files it names itself (storedList), and every executable shares the store, so the version
// moves whenever a listing must name more than one kept before it did, as well as when its shape does: one that names
// less would answer for as long as the little it names stands still. 2 is 1's shape under the package's name,
// go-language where 1 said go-engine (#9gjmwgs), 3 is 2's naming every file go chooses versions by (readModuleGraph,
// #hpz25fs), and 4 is 3's kept only where nothing it was read from moved as it was made (keepListing, #ybe1md5), with
// the patterns each package embeds by, so one an earlier cohere kept without a file is asked again.
const listingFormatVersion = "go-language-listing-4"

// cgoExtensions are the extensions of the sources only cgo compiles, C, C++, Objective-C and the wrapper generator
// swig's, which go list leaves out of a package when cgo is off, as it leaves out a Go file that imports "C".
var cgoExtensions = []string{".c", ".cc", ".cpp", ".cxx", ".m", ".swig", ".swigcxx"}

// ListingStore is where the load keeps go list's answer between runs, by a sha256 key: the findings cache's store for
// a listing, and the system cache's for a build context (KeepContext).
type ListingStore interface {
	ListingReader
	KeepListing(key [sha256.Size]byte, listing []byte) error
}

// ListingReader is a ListingStore read and never written, as the run's early batch reads the project's store to start
// no go list whose answer a load would read kept (ListEarly): the load reads and keeps through its session.
type ListingReader interface {
	KeptListing(key [sha256.Size]byte) ([]byte, bool)
}

// keptListing is go list's answer as the store keeps it, with what it was read from: the directories it walked for
// packages, the directories of every package it listed outside the module cache and the toolchain, and the module
// files, so a later run can tell whether any of them moved without asking go list again.
type keptListing struct {
	Fingerprint [sha256.Size]byte
	Roots       []string
	Directories []string
	ModuleFiles []string

	Packages  []*listedPackage
	RootPaths []string
	TestOnly  []string
}

// cachedList is list in goEnvironment's workspace under its whole environment, answered from listings when nothing
// go list reads has moved since it last answered.
//
// go list's answer is a function of the go environment, the patterns, the module files, and of each package directory's
// file names and each Go file's header: its build constraints, package clause and imports, which end the header, and
// its `//go:embed` lines, whose files a directory's listing names. Of a C, assembly or other file it can build beside
// them it reads the leading comments, whose build line decides whether the build holds the file. The module cache and
// the toolchain do not move under a version, so only the directories outside them are read: each directory the patterns
// walk to find packages, and each one a package it listed lives in, which reaches the workspace's other modules. An
// edit below a file's imports, the edit nearly every edit is, moves none of it. When the fingerprint of all of that is
// the one the kept answer was read from, the answer is go list's own; any difference, or anything that cannot be read,
// asks go list. It reports whether the answer was kept. Every file held holds is read from its held bytes, by the
// fingerprint and the lister alike. The kept answer's steady fingerprint is read through fingerprints, and each
// pattern's walk through walks, once for the run's loads, when each is set (Fingerprints, PackageWalks), and every
// module file a go command of the run can rewrite is read again at each ask (listingFingerprint). The listing adds its
// CPU to collector; a kept answer's fingerprint adds nothing but what the caller measures on its own goroutine, since a
// run under `--timing` keeps no listing.
//
// Before any of that, a listing a load of the run already made or read kept under the same fingerprints and key is
// answered as it was, with whether it was kept (Fingerprints.remembered): an extra build lists twice, for its first
// load and again for a load after its first check, and with no store each was a listing of its own, 0.47 s of a
// Loom run under `--no-cache` (#32594zm). Whatever this ask lists or reads kept is remembered for the asks after it
// (Fingerprints.remember). A nil fingerprints remembers and answers nothing.
func cachedList(
	goEnvironment *GoEnvironment,
	patterns []string,
	listings ListingStore,
	held Held,
	shared *SharedReads,
	fingerprints *Fingerprints,
	walks *PackageWalks,
	collector *timing.Collector,
) (*listing, bool, error) {
	key := listingKey(goEnvironment, patterns)
	if listed, kept, remembered := fingerprints.remembered(key); remembered {
		return listed, kept, nil
	}
	listed, kept, listError := storedList(goEnvironment, key, patterns, listings, held, shared, fingerprints, walks,
		collector)
	if listError != nil {
		return nil, false, listError
	}
	fingerprints.remember(goEnvironment, key, listed, kept)
	return listed, kept, nil
}

// storedList is cachedList once the run remembers no listing for key, listingKey's of goEnvironment and patterns: list,
// answered from listings when nothing go list reads has moved since it last answered, and kept there for the next run,
// unless the go flags name an overlay (keepsListings) or go list read other bytes than held's. It reports whether the
// answer was kept.
func storedList(
	goEnvironment *GoEnvironment,
	key [sha256.Size]byte,
	patterns []string,
	listings ListingStore,
	held Held,
	shared *SharedReads,
	fingerprints *Fingerprints,
	walks *PackageWalks,
	collector *timing.Collector,
) (*listing, bool, error) {
	if listings == nil || !keepsListings(goEnvironment) {
		listed, listError := list(goEnvironment, patterns, held, shared, fingerprints, walks, collector)
		return listed, false, listError
	}
	if contents, stored := listings.KeptListing(key); stored {
		var kept keptListing
		if gob.NewDecoder(bytes.NewReader(contents)).Decode(&kept) == nil {
			fingerprint, certain := listingFingerprint(kept.Roots, kept.Directories, kept.ModuleFiles, held,
				fingerprints)
			if certain && fingerprint == kept.Fingerprint {
				return kept.listing(), true, nil
			}
		}
	}
	listed, listError := list(goEnvironment, patterns, held, shared, fingerprints, walks, collector)
	if listError != nil {
		return nil, false, listError
	}
	kept, keepable := keepListing(goEnvironment, listed, held, fingerprints)
	if keepable && !listed.inProcess {
		// go list read the disk and none of held's bytes, so its answer is kept only where the two agree (#xx48xca).
		// An editor's save holds a buffer the disk doesn't have yet, and an answer kept under the buffer's bytes would
		// be read as current once the buffer is saved, without the import it added. One kept under the disk's would be
		// too, where a file was saved after go list read it.
		disks, certain := listingFingerprint(kept.Roots, kept.Directories, kept.ModuleFiles, nil,
			fingerprints.onDisk())
		keepable = certain && disks == kept.Fingerprint
	}
	var encoded bytes.Buffer
	if keepable && gob.NewEncoder(&encoded).Encode(kept) == nil {
		// Ignored: a listing that cannot be kept is asked of go list again next run, which is all its keeping saves.
		_ = listings.KeepListing(key, encoded.Bytes())
	}
	return listed, false, nil
}

// keepsListings reports whether a listing under goEnvironment may be kept between runs and read kept: never when its
// go flags name an overlay (#b5shc3f). go list then reads the overlay's bytes and each replacement's header, and the
// key holds the overlay's path alone while the fingerprint walks no replacement, which lies anywhere, below a testdata
// directory or outside the workspace, so an import added to a replacement would replay the old import list. No build
// context is kept under an overlay either (contextKey), and a cold go list is cheap beside the run it lists for.
func keepsListings(goEnvironment *GoEnvironment) bool {
	for _, flag := range strings.Fields(goEnvironment.value("GOFLAGS")) {
		if name, value, _ := strings.Cut(strings.TrimLeft(flag, "-"), "="); name == "overlay" && value != "" {
			return false
		}
	}
	return true
}

// listingEnvironment are the go environment's variables go list's answer can depend on: the toolchain and where it
// and the module cache are, the target and its variants, cgo, the flags and their build tags, and how modules and
// the workspace resolve. `GOGCCFLAGS` is not among them: it names a temporary directory, new each run.
var listingEnvironment = []string{
	"GOVERSION", "GOROOT", "GOMODCACHE", "GOPATH", "GOOS", "GOARCH", "GOAMD64", "GOARM", "GOARM64", "GO386",
	"GOEXPERIMENT", "GOFIPS140", "GODEBUG", "CGO_ENABLED", "GOFLAGS", "GO111MODULE", "GOWORK", "GOMOD", "GOTOOLCHAIN",
	"GOPROXY", "GONOPROXY", "GONOSUMDB", "GOPRIVATE", "GOINSECURE", "GOSUMDB", "GOVCS",
}

// listingCompilers are the C compilers' variables, which go list reads only to refuse a relative one, failing before it
// lists anything (go1.27.4's cmd/go/internal/work/init.go:89), so a listing kept before one was set is not its answer.
var listingCompilers = []string{"CC", "CXX", "FC"}

// listingProcessVariables are the variables go makes its architecture tags from, `ppc64le.power10` among them, which
// decide the files a build holds: the target and each architecture's level. It reads them from the process alone and
// never from the go env file (go1.27.4's internal/buildcfg/cfg.go:52, :409), where go env reports the file's value for
// one the process leaves unset, so go env's answer can stand still while the tags move.
var listingProcessVariables = []string{
	"GOOS", "GOARCH", "GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
}

// listingKey is where a workspace's listing is kept: one per workspace, patterns and go environment (see
// listingEnvironment and listingCompilers), with the variables go reads from the process alone as the process gives
// them (listingProcessVariables), so another target, toolchain or flag never reads it, but for the flags VerdictFlags
// leaves out, which change only what go prints. The test's listingKeyNames judges every variable go documents, in the
// key or left out and why. The go environment is goEnvironment's, as go env reports it under the whole environment go
// list runs with, `GOFLAGS` with its -pgo=off, so the key is the one a go env of its own asked there made (see
// GoEnvironment.value).
func listingKey(goEnvironment *GoEnvironment, patterns []string) [sha256.Size]byte {
	return listingKeyUnder(listingFormatVersion, goEnvironment, patterns)
}

// listingKeyUnder is listingKey under formatVersion, listingFormatVersion but where a test keeps a listing as an
// earlier cohere kept it.
func listingKeyUnder(formatVersion string, goEnvironment *GoEnvironment, patterns []string) [sha256.Size]byte {
	digest := sha256.New()
	writeParts(digest, []string{formatVersion, goEnvironment.workspace})
	for _, name := range slices.Concat(listingEnvironment, listingCompilers) {
		value := goEnvironment.value(name)
		// What go list answers never depends on the flags VerdictFlags leaves out, -p among them, which steward's
		// pool sets to each token's share: with them in the key, a run under another share missed every listing.
		if name == "GOFLAGS" {
			value = VerdictFlags(value)
		}
		writeParts(digest, []string{name, value})
	}
	for _, name := range listingProcessVariables {
		writeParts(digest, []string{"process " + name, goEnvironment.given(name)})
	}
	writeParts(digest, patterns)
	return [sha256.Size]byte(digest.Sum(nil))
}

// keepListing is listed under goEnvironment as the store keeps it: what it was read from (listingInputs), and their
// fingerprint as it is now. It reports whether the listing may be kept at all: one with an error in it, an import that
// does not resolve, say, or a fingerprint with anything unreadable, never is. Each file held holds is fingerprinted
// from its held bytes, and the fingerprint read as listingFingerprint reads it, through fingerprints when it is set.
// The fingerprint is read after the listing was made, so the two may be of different trees, and one isn't kept either
// where a module file moved since before it was made (moduleFilesMoved), or where it doesn't name the files that are
// there now (namesWhatIsThere, embedsWhatIsThere).
func keepListing(
	goEnvironment *GoEnvironment,
	listed *listing,
	held Held,
	fingerprints *Fingerprints,
) (keptListing, bool) {
	kept, keepable := listingInputs(goEnvironment, listed)
	if !keepable {
		return keptListing{}, false
	}
	// The fingerprint and what it read are asked apart, so they share one read of each directory even when the caller
	// shares none.
	shared := fingerprints
	if shared == nil {
		shared = NewFingerprints()
	}
	fingerprint, certain := listingFingerprint(kept.Roots, kept.Directories, kept.ModuleFiles, held, shared)
	kept.Fingerprint = fingerprint
	return kept, certain && !goEnvironment.moduleFilesMoved(shared) &&
		kept.namesWhatIsThere(goEnvironment, held, shared) && kept.embedsWhatIsThere()
}

// namesWhatIsThere reports whether kept names every file its fingerprint, read through fingerprints, read a header of,
// and none it didn't (#ybe1md5). A file added once its directory was listed and before it was fingerprinted is in the
// fingerprint alone, and one removed then is in the listing alone: kept, either listing would read as current in every
// later run, which would leave the added file unchecked, or look for the removed one. A header saved then is told by
// the bytes the run holds (storedList).
//
// It answers for the sources of the directories alone, the files go/build opens there. The module files are
// moduleFilesMoved's to answer for, and embedded files embedsWhatIsThere's.
//
// A listing names each file of a directory it lists a package of, the ones its build leaves out too. It names no
// package of a directory whose every file the build leaves out, so a file there is judged by its own constraints, and
// one the build would hold means the directory was added, or is one go passes over, by a go.mod's ignore line or in no
// module of the build. No listing is kept beside such a file, so each run asks go list again. A run says nothing of a
// folder an ignore line names (#626rtme).
func (kept keptListing) namesWhatIsThere(goEnvironment *GoEnvironment, held Held, fingerprints *Fingerprints) bool {
	// go/build tells a .syso file by its name alone, so the fingerprint opens none, and go list names no source only
	// cgo compiles when cgo is off (go1.27.4's cmd/go/internal/load/pkg.go:2101), so its answer depends on none there.
	passedOver := []string{".syso"}
	if goEnvironment.value("CGO_ENABLED") != "1" {
		passedOver = append(passedOver, cgoExtensions...)
	}
	isPassedOver := func(name string) bool { return slices.Contains(passedOver, filepath.Ext(name)) }
	named := map[string]map[string]bool{}
	for _, listedPackage := range kept.Packages {
		if listedPackage.Directory == "" {
			continue
		}
		names := named[listedPackage.Directory]
		if names == nil {
			names = map[string]bool{}
			named[listedPackage.Directory] = names
		}
		for _, files := range headerFilesOf(listedPackage) {
			for _, name := range files {
				if !isPassedOver(name) {
					names[name] = true
				}
			}
		}
	}
	directories, _ := fingerprintedDirectories(kept.Roots, kept.Directories, fingerprints)
	for _, directory := range directories {
		_, read, _ := fingerprints.directory(directory, held)
		opened := slices.DeleteFunc(slices.Clone(read), isPassedOver)
		names, isListed := named[directory]
		if !isListed && len(opened) > 0 {
			// A walk can spell a directory by a link that go list resolves.
			if resolved, resolveError := filepath.EvalSymlinks(directory); resolveError == nil {
				names, isListed = named[resolved]
			}
		}
		if isListed {
			isUnnamed := func(name string) bool { return !names[name] }
			if len(opened) != len(names) || slices.ContainsFunc(opened, isUnnamed) {
				return false
			}
			continue
		}
		for _, name := range opened {
			if filepath.Ext(name) != ".go" {
				continue
			}
			reason, reasonError := exclusionReason(goEnvironment.buildContext, filepath.Join(directory, name))
			if reasonError != nil || reason == "" {
				return false
			}
		}
	}
	return true
}

// embedsWhatIsThere reports whether each package kept fingerprinted embeds the files its `//go:embed` patterns match
// now, asked once the fingerprint has read the folders they reach. One added or removed as go list ended is in the
// fingerprint and not in the listing, as a source is (namesWhatIsThere): a removed one would be looked for in every
// later run. Patterns go list resolves and resolveEmbedPatterns doubts, below a folder named with a glob's character
// say, keep no listing, so each run asks go list again.
func (kept keptListing) embedsWhatIsThere() bool {
	for _, listedPackage := range kept.Packages {
		if _, isRead := slices.BinarySearch(kept.Directories, listedPackage.Directory); !isRead ||
			len(listedPackage.EmbedPatterns) == 0 {
			continue
		}
		files, doubt := resolveEmbedPatterns(listedPackage.Directory, listedPackage.EmbedPatterns)
		if doubt != "" || !slices.Equal(files, listedPackage.EmbedFiles) {
			return false
		}
	}
	return true
}

// headerFilesOf are the names of the files go/build read a header of to list listedPackage (opensHeader), by the list
// each is in: every file go list names but those its `//go:embed` lines match, with any `.syso` one its build leaves
// out.
func headerFilesOf(listedPackage *listedPackage) [][]string {
	return [][]string{listedPackage.GoFiles, listedPackage.CgoFiles, listedPackage.IgnoredGoFiles,
		listedPackage.TestGoFiles, listedPackage.XTestGoFiles, listedPackage.IgnoredOtherFiles, listedPackage.CFiles,
		listedPackage.CxxFiles, listedPackage.MFiles, listedPackage.HFiles, listedPackage.FFiles, listedPackage.SFiles,
		listedPackage.SwigFiles, listedPackage.SwigCxxFiles}
}

// listingInputs is listed as the store keeps it but for its fingerprint: the roots the patterns walk, every directory
// of a listed package that can move, and the module files of the workspace, of every module such a package is in, and
// of every module that decides a version whether or not a package of it is listed (readModuleGraph), vendor's
// modules.txt among them. It reports whether the listing may be kept, or remembered for the run
// (Fingerprints.remember), at all: one with an error in it, an import that does not resolve, say, which another ask
// could answer otherwise, never is.
//
// A package's directory is left out only when it cannot move: one in the module cache whose module has a version,
// which the cache never rewrites under that version, and one in the toolchain's root that is in no module, the
// standard library, which moves only with the toolchain's version the key hashes. Anything else there, a replace
// into the module cache by path, say, is read like any directory of the workspace.
func listingInputs(goEnvironment *GoEnvironment, listed *listing) (keptListing, bool) {
	for _, listedPackage := range listed.packages {
		if listedPackage.Error != nil {
			return keptListing{}, false
		}
	}
	return listingReads(goEnvironment, listed), true
}

// listingReads is listingInputs whatever errors listed holds: what go list's answer was read from, the roots, the
// directories that can move and the module files, which the early batch fingerprints a listing it never keeps by too,
// one with an error in it among them (ListEarly).
func listingReads(goEnvironment *GoEnvironment, listed *listing) keptListing {
	workspace := goEnvironment.workspace
	moduleCache := goEnvironment.value("GOMODCACHE")
	toolchainRoot := goEnvironment.value("GOROOT")
	roots := []string{workspace}
	directories := map[string]bool{}
	moduleFiles := map[string]bool{}
	for _, name := range slices.Concat([]string{"go.work", "go.work.sum"}, moduleFileNames) {
		moduleFiles[filepath.Join(workspace, filepath.FromSlash(name))] = true
	}
	graph := readModuleGraph(workspace, goEnvironment.reported)
	for _, file := range graph.files {
		moduleFiles[file] = true
	}
	// A module with no package yet, or none this build holds, is walked too, so the first file added to it moves the
	// fingerprint (#ybe1md5).
	for _, directory := range graph.matchedDirectories(workspace, listed.patterns) {
		if !slices.Contains(roots, directory) {
			roots = append(roots, directory)
		}
	}
	for _, listedPackage := range listed.packages {
		module := listedPackage.Module
		versioned := module != nil && module.Version != "" && (module.Replace == nil || module.Replace.Version != "")
		immutable := isUnder(listedPackage.Directory, []string{moduleCache}) && versioned ||
			isUnder(listedPackage.Directory, []string{toolchainRoot}) && module == nil
		if listedPackage.Directory == "" || immutable {
			continue
		}
		directories[listedPackage.Directory] = true
		if module != nil && module.Dir != "" {
			for _, name := range moduleFileNames {
				moduleFiles[filepath.Join(module.Dir, filepath.FromSlash(name))] = true
			}
			if listed.roots[listedPackage.ImportPath] && !slices.Contains(roots, module.Dir) {
				roots = append(roots, module.Dir)
			}
		}
	}
	return keptListing{
		Roots:       roots,
		Directories: sortedKeys(directories),
		ModuleFiles: sortedKeys(moduleFiles),
		Packages:    listed.packages,
		RootPaths:   sortedKeys(listed.roots),
		TestOnly:    sortedKeys(listed.testOnly),
	}
}

// listing is the kept answer as list gives it.
func (kept keptListing) listing() *listing {
	restored := &listing{
		packages: kept.Packages,
		byPath:   map[string]*listedPackage{},
		roots:    map[string]bool{},
		testOnly: map[string]bool{},
	}
	for _, listedPackage := range kept.Packages {
		restored.byPath[listedPackage.ImportPath] = listedPackage
	}
	for _, path := range kept.RootPaths {
		restored.roots[path] = true
	}
	for _, path := range kept.TestOnly {
		restored.testOnly[path] = true
	}
	return restored
}

// isUnder reports whether path is one of roots or below one.
func isUnder(path string, roots []string) bool {
	for _, root := range roots {
		if root == "" {
			continue
		}
		if path == root || strings.HasPrefix(path, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// listingFingerprint is the sha256 of everything go list's answer is read from outside the go environment: each
// module file's bytes, and each directory's entries with the header of each file go/build opens, the directories being
// those the roots hold, walked as go walks a pattern, and the listed ones. It reports whether it read all of it: a
// module file that is absent is read as absent, but anything that could not be read, a directory, a source file or a
// module file, is a doubt, and a doubt is never taken for nothing having moved.
//
// It is the steady fingerprint of every input no go command of the run can rewrite (steadyFingerprint), read through
// fingerprints, which a nil one reads again (Fingerprints), and then each module file one can (rewritableByGo), read
// from disk by every caller, so a build asking after another build's go list rewrote one reads
// the bytes it left. A go.work root's every listing names its go.work.sum, so each ask there reads that one file again
// and the walk, the directories and the other module files once a run.
func listingFingerprint(
	roots []string,
	directories []string,
	moduleFiles []string,
	held Held,
	fingerprints *Fingerprints,
) ([sha256.Size]byte, bool) {
	var steadyFiles []string
	var rewritableFiles []string
	for _, file := range moduleFiles {
		if rewritableByGo(file) {
			rewritableFiles = append(rewritableFiles, file)
			continue
		}
		steadyFiles = append(steadyFiles, file)
	}
	steady, certain := fingerprints.steady(roots, directories, steadyFiles, held)
	digest := sha256.New()
	writeParts(digest, []string{"steady", string(steady[:])})
	for _, file := range rewritableFiles {
		fileDigest, absent, readable := moduleFileDigest(file)
		certain = hashModuleFile(digest, file, fileDigest, absent, readable) && certain
	}
	return [sha256.Size]byte(digest.Sum(nil)), certain
}

// rewritableByGo reports whether a go command of a run can rewrite file, a module file a kept listing names, while
// the run's builds read it: a go.work.sum, by the name of the go.work `GOWORK` names, which go writes in workspace mode
// whatever -mod says and a build's go list writes in the tree when the workspace's guard cannot run it beside a side
// copy of the go.work (workspaceSumGuard).
// go.mod and go.sum it never writes: every go command of a load runs at -mod=readonly or -mod=vendor, a user's
// -mod=mod included (ReadGoEnvironment, #ycf4240).
func rewritableByGo(file string) bool {
	return strings.HasSuffix(file, ".work.sum")
}

// steadyFingerprint is listingFingerprint of every input it names but the module files a go command of the run can
// rewrite, which moduleFiles never holds: each module file's digest, each root's walk and each directory's own
// fingerprint is read through fingerprints, which a nil one reads again (Fingerprints). A file held holds is read from
// its held bytes, which are the disk's but for the buffer an editor's save holds.
func steadyFingerprint(
	roots []string,
	directories []string,
	moduleFiles []string,
	held Held,
	fingerprints *Fingerprints,
) ([sha256.Size]byte, bool) {
	if fingerprints != nil {
		fingerprints.listingsComputed.Add(1)
	}
	digest := sha256.New()
	certain := true
	for _, file := range moduleFiles {
		fileDigest, absent, readable := fingerprints.moduleFile(file)
		certain = hashModuleFile(digest, file, fileDigest, absent, readable) && certain
	}
	for _, root := range roots {
		writeParts(digest, []string{"root", root})
	}
	ordered, walkedWhole := fingerprintedDirectories(roots, directories, fingerprints)
	certain = certain && walkedWhole
	parts := make([][sha256.Size]byte, len(ordered))
	readWhole := make([]bool, len(ordered))
	var group sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for index, directory := range ordered {
		group.Add(1)
		slots <- struct{}{}
		go func() {
			defer group.Done()
			defer func() { <-slots }()
			parts[index], _, readWhole[index] = fingerprints.directory(directory, held)
		}()
	}
	group.Wait()
	for index, directory := range ordered {
		writeParts(digest, []string{directory, string(parts[index][:])})
		certain = certain && readWhole[index]
	}
	return [sha256.Size]byte(digest.Sum(nil)), certain
}

// fingerprintedDirectories are the directories a steady fingerprint of roots and directories reads, sorted:
// directories, and every one each root's walk finds, read through fingerprints. It reports whether every walk was
// whole.
func fingerprintedDirectories(roots []string, directories []string, fingerprints *Fingerprints) ([]string, bool) {
	walked := map[string]bool{}
	for _, directory := range directories {
		walked[directory] = true
	}
	whole := true
	for _, root := range roots {
		rootDirectories, walkedWhole := fingerprints.root(root)
		whole = whole && walkedWhole
		for _, directory := range rootDirectories {
			walked[directory] = true
		}
	}
	return sortedKeys(walked), whole
}

// moduleFileDigest is the sha256 of one module file's bytes, read from disk. It reports whether the file is absent,
// and whether it could be read: a file that is absent was read as absent.
func moduleFileDigest(file string) ([sha256.Size]byte, bool, bool) {
	contents, readError := os.ReadFile(file)
	if errors.Is(readError, fs.ErrNotExist) {
		return [sha256.Size]byte{}, true, true
	}
	if readError != nil {
		return [sha256.Size]byte{}, false, false
	}
	return sha256.Sum256(contents), false, true
}

// hashModuleFile hashes one module file into digest by its name and its fileDigest, or as absent, and reports whether
// it could be read: one that could not is hashed as nothing, a doubt.
func hashModuleFile(
	digest hash.Hash,
	file string,
	fileDigest [sha256.Size]byte,
	absent bool,
	readable bool,
) bool {
	if absent {
		writeParts(digest, []string{file, "absent"})
		return true
	}
	if !readable {
		return false
	}
	writeParts(digest, []string{file, string(fileDigest[:])})
	return true
}

// directoryFingerprint is the sha256 of one directory's entries, each by name and kind, and of the header of each file
// go/build opens to list the directory (opensHeader): a Go file's (goFileHeader), and the leading comments of a C,
// assembly or other file it can build, whose build line says whether the package holds it (otherFileHeader). A
// directory with a `//go:embed` line has every entry below it hashed too, since the files a pattern embeds are listed,
// and a pattern can reach into a subdirectory and into testdata. It gives the names of the files it read a header of,
// in order, and reports whether it read all of it. A file held holds is read from its held bytes.
//
// A subdirectory go's walk leaves out (package_walk.Skips) is left out of the entries: no pattern's walk reaches it,
// and a package's own listing never reads a subdirectory, since go/build's Import passes over every entry that is a
// directory (go1.27.0's go/build/build.go:887). So the findings store's `.cache`, which the store's first write makes
// in the root after the first run's fingerprint was read, moves no kept listing (#78whs52). The embed walk below still
// hashes it, since `//go:embed` can name a dot directory and `all:` reaches one.
func directoryFingerprint(directory string, held Held) ([sha256.Size]byte, []string, bool) {
	digest := sha256.New()
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return [sha256.Size]byte{}, nil, false
	}
	var opened []string
	whole := true
	embeds := false
	for _, entry := range entries {
		if entry.IsDir() && package_walk.Skips(entry.Name()) {
			continue
		}
		writeParts(digest, []string{entry.Name(), entry.Type().String()})
		file := filepath.Join(directory, entry.Name())
		if !opensHeader(file, entry) {
			continue
		}
		opened = append(opened, entry.Name())
		if filepath.Ext(entry.Name()) != ".go" {
			header, readable := otherFileHeader(file, held)
			writeParts(digest, []string{header})
			whole = whole && readable
			continue
		}
		header, embedding, readable := goFileHeader(file, held)
		writeParts(digest, []string{header})
		embeds = embeds || embedding
		whole = whole && readable
	}
	if embeds {
		walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, pathError error) error {
			if pathError != nil {
				whole = false
				return nil
			}
			if path != directory {
				writeParts(digest, []string{"embedded", path, entry.Type().String()})
			}
			return nil
		})
		whole = whole && walkError == nil
	}
	return [sha256.Size]byte(digest.Sum(nil)), opened, whole
}

// opensHeader reports whether go/build opens entry, at file, as it lists the directory it is in: a Go file, or one of
// another kind whose build line it reads (copiedbuild.BuildLineExtensions), but none whose name starts with a dot or
// an underscore, which it passes over by name. It opens a symbolic link as the file it leads to and passes over one to
// a directory (go1.27.4's go/build/build.go:889), so a link is a file here unless it leads to a directory. One that
// leads nowhere has no header, and has one once it leads to a file, which moves the fingerprint.
func opensHeader(file string, entry fs.DirEntry) bool {
	name := entry.Name()
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return false
	}
	if extension := filepath.Ext(name); extension != ".go" &&
		!slices.Contains(copiedbuild.BuildLineExtensions, extension) {
		return false
	}
	if entry.Type()&fs.ModeSymlink == 0 {
		return entry.Type().IsRegular()
	}
	target, statError := os.Stat(file)
	if statError != nil {
		return !errors.Is(statError, fs.ErrNotExist)
	}
	return !target.IsDir()
}

// otherFileHeader is what go list reads of one file other than Go that it can build, its leading comments
// (copiedbuild.LeadingComments), and whether it could be read. Only that much is read from disk, so a long C source
// costs its first block. A file held holds is read from its held bytes.
func otherFileHeader(file string, held Held) (string, bool) {
	if contents, isHeld := held.lookup(file); isHeld {
		header, readError := copiedbuild.LeadingComments(bytes.NewReader(contents))
		return string(header), readError == nil
	}
	opened, openError := os.Open(file)
	if openError != nil {
		return "", false
	}
	// Ignored: the file was only read.
	defer func() { _ = opened.Close() }()
	header, readError := copiedbuild.LeadingComments(opened)
	return string(header), readError == nil
}

// goFileHeader is what go list reads of one Go file, as go/build's readGoInfo reads it: its bytes up to the end of
// its imports, which hold its build constraints, its package clause and its imports, cgo's preamble and its #cgo
// lines included, and its `//go:embed` lines. Nothing below the imports reaches go list's answer, not even a parse
// error there, so an edit to a function's body moves no listing. readGoInfo is the reason this is enough, so a Go
// whose readGoInfo reads more of a file is a reason to look here again. A file that does not parse that far is hashed
// whole, since go list's error about it can depend on any of it. It returns whether the file embeds, and whether it
// could be read. A file held holds is read from its held bytes, and any other from disk.
func goFileHeader(file string, held Held) (string, bool, bool) {
	contents, readError := held.read(file)
	if readError != nil {
		return "", false, false
	}
	embeds := bytes.Contains(contents, []byte("//go:embed"))
	var header strings.Builder
	fileSet := token.NewFileSet()
	parsed, parseError := parser.ParseFile(fileSet, file, contents, parser.ImportsOnly)
	if parseError != nil || parsed == nil {
		header.Write(contents)
	} else {
		end := parsed.Name.End()
		if count := len(parsed.Decls); count > 0 {
			end = parsed.Decls[count-1].End()
		}
		header.Write(contents[:fileSet.Position(end).Offset])
	}
	if embeds {
		for line := range strings.Lines(string(contents)) {
			if strings.Contains(line, "//go:embed") {
				header.WriteString(line)
			}
		}
	}
	return header.String(), embeds, true
}

// sortedKeys is a set's members, sorted.
func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// writeParts hashes each of parts prefixed by its length, so no two lists of parts hash alike.
func writeParts(digest hash.Hash, parts []string) {
	for _, part := range parts {
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(part)))
		// Ignored: a hash.Hash never returns an error from Write.
		_, _ = digest.Write(length[:])
		// Ignored: as above.
		_, _ = io.WriteString(digest, part)
	}
}
