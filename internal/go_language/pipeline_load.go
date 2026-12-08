package go_language

import (
	"maps"
	"slices"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
)

// loadRequest is what differs between cohere-go's loads of the workspace: every one reads the workspace's root and
// patterns, and counts its readable files of ours (loadPackages).
type loadRequest struct {
	environment []string
	// caching, when set, is the load's findings cache and held bytes (load.PackagesCached); a load without it is
	// load.Packages, but for its inputs, collected at the load (loadPackages).
	caching *load.Caching
	// overlay, when withOverlay is set, is read in place of the disk (load.PackagesWithOverlay).
	overlay     map[string][]byte
	withOverlay bool
	// rootSyntaxOnly keeps syntax and type maps for the roots alone (load.PackagesWithRootSyntax), for the rename's
	// plan and platform loads, which never read a dependency's. It reads overlay, nil for none, and takes no caching.
	rootSyntaxOnly bool
	// patterns, when set, are loaded in place of the workspace's, with no census of ours to account for, for a load of
	// other packages than the workspace's: the standard library's side load under `--build-dependence` (#ss4t5g6).
	patterns []string
	// root, when set, is the directory loaded in place of the workspace's root, with patterns and no census of ours,
	// for a placed package's load in its module (lintPlaced, #hkd0np1), and fileNames the path on the disk each of its
	// virtual files' syntax carries (load.PackagesPlaced).
	root      string
	fileNames map[string]string
}

// loadPackages is every load of the workspace cohere-go makes, the only caller of package load's loads in it (a test
// holds it to that), so each is the same story: every go command started from its start is late (#sktb2y8), a cached
// load takes the run's pool, account and walks (runCaching), and a go.work.sum it ran go list beside unguarded is the
// run's to say (unguardedWorkspaceSums). Every load is one: the first, the long-line wrap's, the rename's and its
// proofs, a lint reload and an extra build's.
func (pipeline *pipeline) loadPackages(request loadRequest) (*load.Loaded, error) {
	// Every go command started from here on is late (#sktb2y8).
	pipeline.described.children.LoadBegins()
	workspace := pipeline.described.workspace
	// The workspace, unless this is the editor's save, which loads its file's package alone (stdinPackage).
	patterns, census := workspace.Patterns(), pipeline.described.readableOurs
	if pipeline.request.stdinPath != "" {
		patterns, census = pipeline.stdinPackage()
	}
	if request.patterns != nil {
		patterns, census = request.patterns, nil
	}
	var loaded *load.Loaded
	var loadError error
	switch {
	case request.rootSyntaxOnly:
		loaded, loadError = load.PackagesWithRootSyntax(workspace.Root, workspace.Patterns(), request.environment,
			pipeline.described.readableOurs, request.overlay, pipeline.request.standardLibrary.toolchainReads)
	case request.fileNames != nil:
		loaded, loadError = load.PackagesPlaced(request.root, patterns, request.environment, request.overlay,
			request.fileNames, pipeline.request.standardLibrary.toolchainReads)
	case request.withOverlay:
		loaded, loadError = load.PackagesWithOverlay(workspace.Root, patterns, request.environment, census,
			request.overlay)
	case request.caching != nil:
		loaded, loadError = load.PackagesCached(workspace.Root, patterns, request.environment, census,
			pipeline.runCaching(*request.caching))
	default:
		// The rename's reload, the load the lint runs over once the rename wrote, so its inputs are the record's and
		// are collected at the load, as a cached load's are (load.Caching.InputsAtLoad); it takes nothing else of the
		// run's.
		loaded, loadError = load.PackagesCached(workspace.Root, patterns, request.environment, census,
			load.Caching{InputsAtLoad: true, FileNames: pipeline.described.flagsOverlayNames(),
				ToolchainReads: pipeline.request.standardLibrary.toolchainReads})
	}
	if loaded != nil && loaded.UnguardedWorkspaceSum != "" {
		pipeline.unguardedSumsLock.Lock()
		if pipeline.unguardedSums == nil {
			pipeline.unguardedSums = map[string]bool{}
		}
		pipeline.unguardedSums[loaded.UnguardedWorkspaceSum] = true
		pipeline.unguardedSumsLock.Unlock()
	}
	if loaded != nil && loaded.GoVersionsDiffer != nil {
		pipeline.goVersionsDifferLock.Lock()
		if pipeline.goVersionsDiffer == nil {
			pipeline.goVersionsDiffer = loaded.GoVersionsDiffer
		}
		pipeline.goVersionsDifferLock.Unlock()
	}
	return loaded, loadError
}

// unguardedWorkspaceSums are the go.work.sum files any load of the run ran go list beside with no side copy of the
// go.work, sorted, nil for none, for the summary.
func (pipeline *pipeline) unguardedWorkspaceSums() []string {
	pipeline.unguardedSumsLock.Lock()
	defer pipeline.unguardedSumsLock.Unlock()
	if len(pipeline.unguardedSums) == 0 {
		return nil
	}
	return slices.Sorted(maps.Keys(pipeline.unguardedSums))
}

// goVersionsDifferRecord is the go command's version and cohere-go's when any load of the run listed its packages
// through go list because the two differ, nil when none did, for the summary.
func (pipeline *pipeline) goVersionsDifferRecord() *contract.GoVersionsDiffer {
	pipeline.goVersionsDifferLock.Lock()
	defer pipeline.goVersionsDifferLock.Unlock()
	if pipeline.goVersionsDiffer == nil {
		return nil
	}
	return &contract.GoVersionsDiffer{
		GoCommand: pipeline.goVersionsDiffer.GoCommand,
		BuiltWith: pipeline.goVersionsDiffer.BuiltWith,
	}
}

// runCaching is caching with what every cached load of the run shares set on it.
func (pipeline *pipeline) runCaching(caching load.Caching) load.Caching {
	// Every cached load of the run, the host's and every extra build's, takes its slots from the run's one pool,
	// records the go commands it starts in the run's account, and names the directories of its roots from the run's
	// walks of them.
	caching.Pool = pipeline.workPool()
	caching.Children = pipeline.described.children
	caching.ModuleRootWalks = pipeline.moduleRootWalks
	// Each load collects its inputs at the load, from the tree it read, since the run writes after its loads and its
	// inputs record names what they read (load.Caching.InputsAtLoad).
	caching.InputsAtLoad = true
	// Each load collects its inputs beside it only in a run whose findings cache reads a store, the run's own fact
	// (withFindingsStore, the host's session), the same for every load of the run: warm, beside wins, and cold, under
	// `--no-cache`, every core is busy to the end and inline wins (load.Caching.InputsBeside).
	caching.InputsBeside = pipeline.withFindingsStore()
	// Every load of the workspace runs under the run's go flags, so each lists a go flags overlay's members at their
	// virtual names, which it names by their replacements' paths (#b5shc3f).
	caching.FileNames = pipeline.described.flagsOverlayNames()
	// A test process's reads of the Go installation, which a load that shares none of the run's reads reads it through,
	// nil in every real run (load.Caching.ToolchainReads).
	caching.ToolchainReads = pipeline.request.standardLibrary.toolchainReads
	return caching
}
