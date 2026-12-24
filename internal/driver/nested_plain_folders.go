package driver

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// submoduleScanVariable marks the one project's run, of a root of several, that scans the repository's submodules for
// a plain folder's settings file (checkNestedPlainFolderSettings). It is a fact of that run's cache key
// (beginRunCacheSession), so a run that scans never replays one that didn't, whose record holds none of the listings.
const submoduleScanVariable = "COHERE_SCANS_SUBMODULES"

// checkNestedPlainFolderSettings refuses each settings file in a plain folder of a submodule declared by the
// repository location's project sits in (refuseNestedPlainFolderSettings), and declares to the run cache what the
// scan read, so the run that replays this one is answered by the same tree. It is asked after the run cache's replay
// check, never before: a replayed run pays nothing for it, and a Cohere.ts created anywhere a scan listed moves that
// directory's listing, so the next run misses, scans and refuses. A refused run ends in an error, which is never
// recorded, so no replay can hide the refusal.
//
// A project's run that discovery started (runDepthVariable) scans only when the run above named it the one that does
// (submoduleScanVariable, submoduleScanner), so a root of several projects scans its submodules once, whichever
// projects it holds and whatever the run leaves out, rather than once for each project or not at all.
//
// The folders it lists join the run's listings, since the build's tsconfig enumeration lists the same submodules next.
//
// Mutates: invocation the scan's listings, ignore files and index are inputs of its run cache, and its listings are
// the run's
func checkNestedPlainFolderSettings(invocation *cohereInvocation, location projectLocation) error {
	repository := gitignore.RepositoryOf(location.Root)
	if repository == "" {
		return nil
	}
	if invocation.environmentValue(runDepthVariable) != "" && invocation.environmentValue(submoduleScanVariable) == "" {
		return nil
	}
	if invocation.discoveredListings == nil {
		invocation.discoveredListings = program.NewDirectoryListings()
	}
	walks, refusal := refuseNestedPlainFolderSettings(repository, invocation.discoveredListings)
	for _, walk := range walks {
		declareNestedPlainFolderScan(invocation, walk)
	}
	return refusal
}

// submoduleScanner is the index among launches of the project whose run scans the repository's submodules: the
// project at the root when there is one, the format project among them when the run formats, and otherwise the first
// project, so a root holding only projects below it, run with `--no-format`, scans them too. -1 for no launch.
func submoduleScanner(launches []projectLaunch) int {
	for position, launch := range launches {
		if launch.project.Directory == "." {
			return position
		}
	}
	if len(launches) == 0 {
		return -1
	}
	return 0
}

// refuseNestedPlainFolderSettings refuses each settings file in a plain folder of a submodule root declares, at any
// depth (declaredNestedRepositories), as discovery refuses one below root (refusePlainFolderSettings, #r1wsj43), and
// returns each submodule's walk. Discovery never enters a nested repository, and the lint dispatch meets a plain
// folder only on the way up from a program file, so a folder holding none, of data or documentation, would keep a
// file that looks in force under a run that only lints, and that the nested format pass reads for its neighbours'
// options.
//
// Only declared submodules, each read from its own repository's `.gitmodules`, as the nested format pass reads them:
// a clone nobody declares, one of the repositories ahra keeps under `projects/`, is no submodule of this run, and its
// plain folders' settings files are refused only where the lint dispatch meets one on the way up from a program file.
// Nothing else reads such a file, since the nested format pass leaves an undeclared clone alone.
//
// Each submodule is walked as the nested format pass walks it (format_files.SettingsFilesGovernedBy), so a file that
// git's rules, the format ignore list or the ignorePatterns of any repository enclosing it leave out is never refused:
// nothing reads it. A submodule whose walk can't be read is left to the nested pass, which names that gap on a run
// that formats, rather than ending a run that doesn't (#71njcj8). Nil outside every repository, where a folder
// holding a settings file is a boundary of its own.
//
// The submodules are walked side by side, each a tree no other's walk enters, and the walks and refusals keep the
// order they are declared in. Each directory is read from listings, or from the disk into them.
//
// Mutates: listings holds every directory the walks read
func refuseNestedPlainFolderSettings(
	root string,
	listings *program.DirectoryListings,
) ([]format_files.Enumeration, error) {
	repositories, _, declaredNestedRepositoriesError := declaredNestedRepositories(root)
	if declaredNestedRepositoriesError != nil {
		return nil, nil
	}
	walked := make([]format_files.Enumeration, len(repositories))
	walkErrors := make([]error, len(repositories))
	listing := readDirectoryListing(listings)
	var walking sync.WaitGroup
	for position, relative := range repositories {
		walking.Go(func() {
			walked[position], walkErrors[position] = format_files.SettingsFilesGovernedBy(
				filepath.Join(root, relative),
				root,
				listing,
			)
		})
	}
	walking.Wait()
	var walks []format_files.Enumeration
	var refusals []error
	for position, relative := range repositories {
		if walkErrors[position] != nil {
			continue
		}
		repositoryRoot, walk := filepath.Join(root, relative), walked[position]
		walks = append(walks, walk)
		var plainFolders []string
		for _, file := range walk.Files {
			if filepath.Dir(file) != filepath.Clean(repositoryRoot) {
				plainFolders = append(plainFolders, file)
			}
		}
		if len(plainFolders) == 0 {
			continue
		}
		sort.Strings(plainFolders)
		refusals = append(refusals, settings_file.RefusePlainFolders(settings_file.Governing{
			Directory:  repositoryRoot,
			File:       settings_file.PathIn(repositoryRoot),
			Present:    isRegularFile(settings_file.PathIn(repositoryRoot)),
			Repository: true,
			Between:    plainFolders,
		}, root))
	}
	return walks, errors.Join(refusals...)
}

// declareNestedPlainFolderScan adds what one submodule's scan read to the run cache's inputs (declareListedWalk).
//
// Mutates: invocation the walk's directories, ignore files and index are inputs of its run cache
func declareNestedPlainFolderScan(invocation *cohereInvocation, walk format_files.Enumeration) {
	declareListedWalk(invocation, walk.Directories, walk.IgnoreFiles,
		trackedIgnoredIndex{index: walk.Index, root: walk.IndexRoot, scope: walk.IndexScope})
}

// readDirectoryListing is a listing that reads a directory listings doesn't hold with os.ReadDir and keeps it there. A
// walk handed it takes each entry's type from its directory's entries, where filepath.Walk lstats every entry, and
// asks the listing, not the disk, whether a directory holds a `.gitignore` or a `.git`. Safe for concurrent use, as
// listings are.
//
// Mutates: listings holds each directory read
func readDirectoryListing(listings *program.DirectoryListings) gitignore.Listing {
	return func(directory string) ([]os.DirEntry, bool) {
		if entries, listed := listings.Listing(directory); listed {
			return entries, true
		}
		entries, readDirectoryError := os.ReadDir(directory)
		if readDirectoryError != nil {
			// Not listed, so the walk reads the directory from the disk and meets the error itself.
			return nil, false
		}
		listings.Add(directory, entries)
		return entries, true
	}
}
