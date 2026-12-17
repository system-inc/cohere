package driver

import (
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// checkNestedPlainFolderSettings refuses each settings file in a plain folder of a submodule declared by the
// repository location's project sits in (refuseNestedPlainFolderSettings), and declares to the run cache what the
// scan read, so the run that replays this one is answered by the same tree. It is asked after the run cache's replay
// check, never before: a replayed run pays nothing for it, and a Cohere.ts created anywhere a scan listed moves that
// directory's listing, so the next run misses, scans and refuses. A refused run ends in an error, which is never
// recorded, so no replay can hide the refusal.
//
// A project's run that discovery started (runDepthVariable) scans only when it stands at its repository's root, so a
// root of several projects scans its submodules once for the project there, the format project when it formats,
// rather than once for each project below it.
//
// Mutates: invocation the scan's listings, ignore files and index are inputs of its run cache
func checkNestedPlainFolderSettings(invocation *cohereInvocation, location projectLocation) error {
	repository := gitignore.RepositoryOf(location.Root)
	if repository == "" {
		return nil
	}
	if invocation.environmentValue(runDepthVariable) != "" && filepath.Clean(location.Root) != repository {
		return nil
	}
	walks, refusal := refuseNestedPlainFolderSettings(repository)
	for _, walk := range walks {
		declareNestedPlainFolderScan(invocation, walk)
	}
	return refusal
}

// refuseNestedPlainFolderSettings refuses each settings file in a plain folder of a submodule root declares, at any
// depth (declaredNestedRepositories), as discovery refuses one below root (refusePlainFolderSettings, #r1wsj43), and
// returns each submodule's walk. Discovery never enters a nested repository, and the lint dispatch meets a plain
// folder only on the way up from a program file, so a folder holding none, of data or documentation, would keep a
// file that looks in force under a run that only lints, and that the nested format pass reads for its neighbours'
// options.
//
// Each submodule is walked as the nested format pass walks it (format_files.SettingsFilesGovernedBy), so a file that
// git's rules, the house list or the ignorePatterns of any repository enclosing it leave out is never refused:
// nothing reads it. A submodule whose walk can't be read is left to the nested pass, which names that gap on a run
// that formats, rather than ending a run that doesn't (#71njcj8). Nil outside every repository, where a folder
// holding a settings file is a boundary of its own.
func refuseNestedPlainFolderSettings(root string) ([]format_files.Enumeration, error) {
	repositories, _, declaredNestedRepositoriesError := declaredNestedRepositories(root)
	if declaredNestedRepositoriesError != nil {
		return nil, nil
	}
	var walks []format_files.Enumeration
	var refusals []error
	listing := readDirectoryListing()
	for _, relative := range repositories {
		repositoryRoot := filepath.Join(root, relative)
		walk, walkError := format_files.SettingsFilesGovernedBy(repositoryRoot, root, listing)
		if walkError != nil {
			continue
		}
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

// declareNestedPlainFolderScan adds what one submodule's scan read to the run cache's inputs: every directory it
// listed, so a settings file created in one moves an input; each ignore file it read that is there, since an edit in
// place moves no listing, and one it looked for and found absent only when no listed directory holds it, the exclude
// file, since one created in a listed directory moves that listing; and the submodule's index, keyed on what it
// decides for the walk, so a `git add -f` misses too. A directory the nested format pass lists as well is one input:
// the record keeps one entry per path (program.RecordRunCacheWithin).
//
// Mutates: invocation the walk's directories, ignore files and index are inputs of its run cache
func declareNestedPlainFolderScan(invocation *cohereInvocation, walk format_files.Enumeration) {
	session := invocation.runCache
	if session == nil {
		return
	}
	session.extraDirectories = append(session.extraDirectories, walk.Directories...)
	listed := make(map[string]bool, len(walk.Directories))
	for _, directory := range walk.Directories {
		listed[filepath.Clean(directory)] = true
	}
	for _, ignoreFile := range walk.IgnoreFiles {
		if _, statError := os.Stat(ignoreFile); statError == nil {
			session.extraFiles = append(session.extraFiles, ignoreFile)
		} else if !listed[filepath.Dir(ignoreFile)] {
			session.extraAbsent = append(session.extraAbsent, ignoreFile)
		}
	}
	if walk.Index != "" {
		session.extraFiles = append(session.extraFiles, walk.Index)
		session.trackedIgnored = append(session.trackedIgnored,
			trackedIgnoredIndex{index: walk.Index, root: walk.IndexRoot, scope: walk.IndexScope})
	}
}

// readDirectoryListing is a listing that reads each directory once, with os.ReadDir, when first asked of it. A walk
// handed it takes each entry's type from its directory's entries, where filepath.Walk lstats every entry, and asks
// the listing, not the disk, whether a directory holds a `.gitignore` or a `.git`.
func readDirectoryListing() gitignore.Listing {
	read := map[string][]os.DirEntry{}
	return func(directory string) ([]os.DirEntry, bool) {
		if entries, known := read[directory]; known {
			return entries, entries != nil
		}
		entries, readDirectoryError := os.ReadDir(directory)
		if readDirectoryError != nil {
			// Not listed, so the walk reads the directory from the disk and meets the error itself.
			read[directory] = nil
			return nil, false
		}
		read[directory] = entries
		return entries, true
	}
}
