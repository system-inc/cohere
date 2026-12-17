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

// refuseNestedPlainFolderSettings refuses each settings file in a plain folder of a submodule root declares, at any
// depth (declaredNestedRepositories), as refusePlainFolderSettings refuses one below root (#r1wsj43). Discovery never
// enters a nested repository, and the lint dispatch meets a plain folder only on the way up from a program file, so a
// folder holding none, of data or documentation, would keep a file that looks in force under a run that only lints,
// and that the nested format pass reads for its neighbours' options. Asked on every run that discovers, a replayed
// one included, since discovery runs before the run cache answers.
//
// Each submodule is walked as the nested format pass walks it (format_files.SettingsFilesGovernedBy), so a file that
// git's rules, the house list or the ignorePatterns of any repository enclosing it leave out is never refused:
// nothing reads it. The walk costs what its directories cost: on a copy of Structure, 665 directories with Nexus
// inside, about 25ms of a replayed run. A submodule whose walk can't be read is left to the nested pass, which names
// that gap on a run that formats, rather than ending a run that doesn't (#71njcj8). Nil outside every repository,
// where a folder holding a settings file is a boundary of its own.
func refuseNestedPlainFolderSettings(root string) error {
	if gitignore.RepositoryOf(root) == "" {
		return nil
	}
	repositories, _, declaredNestedRepositoriesError := declaredNestedRepositories(root)
	if declaredNestedRepositoriesError != nil {
		return nil
	}
	var refusals []error
	listing := readDirectoryListing()
	for _, relative := range repositories {
		repositoryRoot := filepath.Join(root, relative)
		settingsFiles, settingsFilesError := format_files.SettingsFilesGovernedBy(repositoryRoot, root, listing)
		if settingsFilesError != nil {
			continue
		}
		var plainFolders []string
		for _, file := range settingsFiles {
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
	return errors.Join(refusals...)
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
