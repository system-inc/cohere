// Package cache_directory names cohere's cache directories and makes each so that it ignores itself.
//
// A run keeps one folder, at its run root: `<runRoot>/.cache/cohere`, which holds the root project's cache and, under
// `projects/`, every other project's at its path from the root (For). A mixed repository's projects each kept a
// `.cache/cohere` of their own, so a job that kept the root's folder kept only the root's records, and every other
// project's were cleaned away with the tree: swift_language's self-check never replayed (#f2dnhaz).
//
// The call that creates a directory writes a `.gitignore` in it holding `*`, which git reads as ignoring every file
// beside it and itself, so a run in a repository whose own rules say nothing of `.cache/` still leaves `git status`
// as it found it (#6vhp0vd). Go's build cache and pytest's do the same.
//
// Only the call that made the directory writes the file, and never over one that is there: a directory that already
// existed is the project's to keep as it is, a cache an older cohere made without the file among them, which the
// driver's note still names (prepareCacheDirectory). The driver, the TypeScript cache table and content
// pack, and cohere-go's store each make the directory through Make, and cohere-swift through its own
// CacheDirectory (swift_language/Sources/CohereSwift/Pipeline/CacheDirectory.swift), which writes the same bytes.
package cache_directory

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
)

// Variable names the environment variable a run hands each project's run its cache directory in, For(runRoot,
// project), as it hands it the settings file. Only the run that started discovery knows the run root: each project's
// run is a process of its own started in its project, and cohere-go and cohere-swift under it read the same value.
const Variable = "COHERE_CACHE_DIRECTORY"

// OutsideTreeVariable, set to "1" beside Variable, tells a project's run that its folder came from `--cache-directory`,
// so every cache it keeps lives under that folder, a nested repository's format record included (Under), and none in
// the tree it judges (#hc8kmzc). Without it a nested repository's record is the repository's own, in its tree.
const OutsideTreeVariable = "COHERE_CACHE_DIRECTORY_OUTSIDE_TREE"

// IgnoreFileContents is what the ignore file holds: a comment saying whose it is, then `*`, which matches the file
// itself too, so nothing under the directory shows as untracked.
const IgnoreFileContents = "# cohere's cache, made by cohere and ignored whole, this file with it.\n*\n"

// ignoreFileName is git's per-directory ignore file.
const ignoreFileName = ".gitignore"

// For is the cache directory a run at runRoot keeps for project, the project's path from runRoot in slashes, as
// discovery spells it: `<runRoot>/.cache/cohere` for the root itself, ".", and `<runRoot>/.cache/cohere/projects/
// <project>` for any other, so a run's every cache is one folder that deleting is always a correct answer for.
//
// It lived in the user cache under a hash of the root path, which nothing ever reclaimed. A moved or deleted project
// left its table behind for good, and 38 of them had piled up by 2026-10-02. A worktree has its own because it is its
// own root, and so does a nested repository, which is never a project of the run above it.
//
// A project that is absolute or would leave runRoot is no path discovery gives, so it panics rather than name a
// directory outside the run's folder.
func For(runRoot string, project string) string {
	return Under(filepath.Join(runRoot, ".cache", "cohere"), project)
}

// Under is the cache directory of project, a path below the run root in slashes, inside folder, the run root's own
// cache directory: folder itself for the root, ".", and `<folder>/projects/<project>` for any other, the layout For
// spells under `<runRoot>/.cache/cohere`. A run given `--cache-directory` keeps its folder there instead (#hc8kmzc).
//
// A project that is absolute or would leave the run root is no path discovery gives, so it panics rather than name a
// directory outside the run's folder.
func Under(folder string, project string) string {
	local := filepath.FromSlash(project)
	if !filepath.IsLocal(local) {
		// Invariant: every project is a directory discovery found below the run root, named by its path from there,
		// or "." for the root itself, so none is absolute, empty or climbs out of it.
		panic(fmt.Sprintf("cache_directory: the project %q is no path below the run root of %s", project, folder))
	}
	if filepath.Clean(local) == "." {
		return folder
	}
	return filepath.Join(folder, "projects", local)
}

// Runtime is the cache directory of one runtime's program (#zbed9xx), its own types section and build info, inside
// projectDirectory, the cache directory of the project that runs it: `<projectDirectory>/runtimes/<name>` for a
// runtime of the project's own settings, and `<projectDirectory>/runtimes/<name>@<repository>` for one a nested
// repository's settings name, repository its path from the project's root in slashes, query-escaped.
//
// No two runtimes share one. A runtime's name is PascalCase letters and digits, so it holds no `@`, and a directory
// with one is always a nested repository's, whose name ends at its `@`. The escape leaves letters, digits and `-_.~`
// as they are and spells every other byte, `/`, `@` and `%` among them, as `%XX` (a space as `+`, a `+` as `%2B`), so
// it holds no `@` or `/` and two repositories' paths escape to two names. Beside the root project's directory the
// other projects' are under `projects/`, so none is in `runtimes/`.
//
// A disk that folds case parts them too, since one settings file may not name two runtimes that differ in case alone
// (settings.runtimesOf), and two repositories whose paths do can't both be on it. One case still shares a directory: a
// project's directory below the root's is `projects/<project>`, so a discovered project at `<project>/runtimes/<name>`
// names this runtime's. There a types section written for the other program is read as missing, since a runtime's is
// keyed on its name, its repository and its own tsconfig chain, and build info is named by its tsconfig's path. The
// shapes the table holds carry no key, and are taken as each file's bytes allow, as a project's own are.
func Runtime(projectDirectory string, repository string, name string) string {
	leaf := name
	if repository != "" {
		leaf += "@" + url.QueryEscape(repository)
	}
	return filepath.Join(projectDirectory, "runtimes", leaf)
}

// BaseShare is the directory under projectDirectory that holds the findings of the rules that read other files, which
// the project's own program walks over the files runtimes lint (driver.lintBaseShare), apart from the project's own
// table, whose one entry per file the fix phase's walk of every rule would otherwise share and replace.
func BaseShare(projectDirectory string) string {
	return filepath.Join(projectDirectory, "base-share")
}

// Handed is the cache directory a run at root keeps, given handed, Variable's value: handed itself when a parent run
// named one, and For(root, ".") when it is empty, since a run started with none is its own run root, as a person's
// run inside a project below a repository's root is. A handed value that is no absolute path is an error, since a
// run's working directory differs from project to project, and a cache under each would be neither the folder its
// parent chose nor its own.
func Handed(root string, handed string) (string, error) {
	if handed == "" {
		return For(root, "."), nil
	}
	if !filepath.IsAbs(handed) {
		return "", fmt.Errorf("$%s is %q, a relative path, and must be absolute", Variable, handed)
	}
	return filepath.Clean(handed), nil
}

// Make makes directory, a project's cache directory, and every parent it needs. When this call is the one that
// created directory, it writes the ignore file in it; one that found it there writes nothing.
//
// Mkdir rather than MkdirAll for directory itself, since only Mkdir says whether this call created it: of two runs
// creating it at once, exactly one is told it did. The ignore file is created exclusively, so a file put there in
// between is never written over.
func Make(directory string) error {
	if createParentError := os.MkdirAll(filepath.Dir(directory), 0o755); createParentError != nil {
		return createParentError
	}
	createDirectoryError := os.Mkdir(directory, 0o755)
	if errors.Is(createDirectoryError, fs.ErrExist) {
		information, statError := os.Stat(directory)
		if statError != nil {
			return statError
		}
		if !information.IsDir() {
			return fmt.Errorf("%s is a file, not a directory", directory)
		}
		return nil
	}
	if createDirectoryError != nil {
		return createDirectoryError
	}
	return writeIgnoreFile(directory)
}

// writeIgnoreFile creates the ignore file in directory, never over one that is there.
func writeIgnoreFile(directory string) error {
	path := filepath.Join(directory, ignoreFileName)
	file, openError := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(openError, fs.ErrExist) {
		return nil
	}
	if openError != nil {
		return openError
	}
	_, writeError := file.WriteString(IgnoreFileContents)
	closeError := file.Close()
	if joinedError := errors.Join(writeError, closeError); joinedError != nil {
		// Ignored: the write already failed, and a file cut short could hold the comment without the `*`, which
		// ignores nothing while looking like it does.
		_ = os.Remove(path)
		return fmt.Errorf("writing %s: %w", path, joinedError)
	}
	return nil
}
