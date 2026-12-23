package driver

import (
	"os"
	"path"
	"path/filepath"

	"github.com/system-inc/cohere/internal/go_language/go_directories"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// goIgnoreLineReason is why nothing checks the Go below a folder a go.mod's `ignore` line names.
const goIgnoreLineReason = "go lists no package in a folder this line names, so no Go check reads one there."

// goIgnoreLineAccounts are the `ignore` lines of each Go module this run checks, in the modules' order and then the
// lines', each with how many folders it names (#626rtme). cohere-go leaves such a folder out, as go does, so its Go is
// checked by nothing, and a line added to quiet go quiets cohere too: a run lists the line beside the other ignores. It
// is never a finding, with no folder to name or with one, since go allows both.
//
// The folders are counted and never read, since the line is commonly node_modules's, whose walk would cost every run.
// They are counted in the listings discovery read, so one below a folder discovery never enters isn't among them, and
// a module it never entered, as a submodule's, has no line here. A go.mod that can't be read names none: the module's
// own run fails on it by name.
func (found discovery) goIgnoreLineAccounts() []ignoreAccount {
	walked := make(map[string]bool, len(found.Walked))
	for _, directory := range found.Walked {
		walked[filepath.Clean(directory)] = true
	}
	var accounts []ignoreAccount
	for _, module := range found.checkedGoModules() {
		moduleDirectory := filepath.Join(found.Root, filepath.FromSlash(module))
		if !walked[moduleDirectory] {
			continue
		}
		lines, linesError := project.ReadIgnoreLines(moduleDirectory)
		if linesError != nil || len(lines) == 0 {
			continue
		}
		folders := found.goModuleFolders(moduleDirectory, walked)
		for _, line := range lines {
			accounts = append(accounts, ignoreAccount{
				Pattern:      line.Path,
				Reason:       goIgnoreLineReason,
				File:         filepath.Join(moduleDirectory, goModuleMarker),
				Matched:      foldersIgnoredBy(line.Path, folders),
				GoIgnoreLine: line.Line,
				shownFile:    path.Join(module, goModuleMarker),
			})
		}
	}
	return accounts
}

// checkedGoModules are the directories, relative to Root, of every module the run's Go projects check: a go.mod's own,
// and each one a go.work uses.
func (found discovery) checkedGoModules() []string {
	var modules []string
	for _, discovered := range found.Projects {
		if discovered.Kind != projectKindGoModule {
			continue
		}
		directory := filepath.Join(found.Root, filepath.FromSlash(discovered.Directory))
		if _, statError := os.Stat(filepath.Join(directory, goWorkspaceMarker)); statError != nil {
			modules = append(modules, discovered.Directory)
			continue
		}
		// Ignored: a go.work that can't be read uses nothing here, and the workspace's own run fails on it by name.
		uses, _ := workspaceUses(directory)
		for _, use := range uses {
			modules = append(modules, path.Join(discovered.Directory, use))
		}
	}
	return modules
}

// goModuleFolders are the folders of the module in moduleDirectory that go's walk would look in were none ignored,
// each a slash path relative to it, from the listings of the directories walked holds: a folder with a go.mod is
// another module's, and nothing below it is this one's.
func (found discovery) goModuleFolders(moduleDirectory string, walked map[string]bool) []string {
	var folders []string
	var visit func(relative string)
	visit = func(relative string) {
		entries, _ := found.Listings.Listing(filepath.Join(moduleDirectory, filepath.FromSlash(relative)))
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			folder := path.Join(relative, entry.Name())
			absolute := filepath.Join(moduleDirectory, filepath.FromSlash(folder))
			role := go_directories.RoleOf(folder, nil, func(name string) bool {
				_, statError := os.Lstat(filepath.Join(absolute, name))
				return statError == nil
			})
			if role == go_directories.NotPartOfModule {
				continue
			}
			folders = append(folders, folder)
			if walked[absolute] {
				visit(folder)
			}
		}
	}
	visit(".")
	return folders
}

// foldersIgnoredBy is how many of folders directive names, each counted once where it starts and none below it.
func foldersIgnoredBy(directive string, folders []string) int {
	named := 0
	for _, folder := range folders {
		if go_directories.IgnoredByDirective(folder, []string{directive}) &&
			!go_directories.IgnoredByDirective(path.Dir(folder), []string{directive}) {
			named++
		}
	}
	return named
}
