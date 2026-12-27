package driver

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

/*
 * Each file is judged by the Cohere.ts at the root of its own repository (#r1wsj43). A program holds
 * the files of the run's repository and of every submodule its tsconfig reaches, so one run carries many
 * configurations: the run's own, and one for each nested repository holding a program file and each repository
 * enclosing one, loaded from that repository's Cohere.ts with its directory as root, or cohere's defaults when it keeps
 * none. The run's configuration dispatches each file to its repository's (settings.Configuration.AttachNested), after
 * the ignores of every configuration enclosing it, so a parent's ignore still wins. A program file outside the run's
 * repository, which a tsconfig's `include` or a path alias reaches in a sibling tree, takes the run's own settings
 * (settings_file.GoverningResolver.For): nobody ran cohere in the repository it sits in.
 */

// nestedConfigurations is what attachNestedConfigurations found in the program: which files the run's own
// configuration governs, which each nested repository's governs, and every directory between a program file and the
// settings file that governs it.
type nestedConfigurations struct {
	// rootFiles are the program's files the run's own configuration governs, absolute.
	rootFiles []string

	// governed are each nested repository's files, by its settings file, absolute, the ones an enclosing
	// configuration ignores left out.
	governed map[string][]string

	// enclosingRoot is the run's own root, the project every repository here is nested in, whose tsconfig an AliasRoot
	// row asks (projectLocation.EnclosingRoot).
	enclosingRoot string

	// walked is every directory from a program file's up to its boundary, the boundary included, so a settings
	// file or a `.git` created in any of them moves the run cache's key.
	walked []string

	// ignoreFiles and indexes are what a nested repository's git rules were read from to leave out a plain folder's
	// settings file (refusePlainFoldersTheRunReads): an edit to one, or a `git add -f` of the file, makes the next
	// run refuse it, so each is an input of the run.
	ignoreFiles []gitignore.LookedFor
	indexes     []trackedIgnoredIndex
}

// attachNestedConfigurations loads the configuration of each nested repository the program's files sit in and hands
// them to lintConfiguration, the run's own. A settings file in a plain folder on the way up from a program file is
// refused by name, unless the run leaves it out (refusePlainFoldersTheRunReads).
//
// A nested repository is loaded when a program file at or below it survives the ignores of every configuration
// enclosing it, one that holds no program file of its own included, since its ignores still reach the repositories
// nested in it (settings.NestedRepository.GovernsNoFile), and so is one the project only imports a file of. One whose
// every file below is ignored above is never loaded: the parent decided not to check it, as a `libraries/**` does
// the submodules there.
//
// listing, the run's own, answers which folders hold a settings file or a `.git`, nil for a run that asks the disk.
// ahead is the settings read beside the build, nil for a run that began none.
//
// Mutates: lintConfiguration it dispatches each nested repository's files to that repository's configuration
func attachNestedConfigurations(
	graph *program.Graph,
	location projectLocation,
	lintConfiguration *settings.Configuration,
	listing gitignore.Listing,
	ahead *nestedSettingsAhead,
) (nestedConfigurations, error) {
	found := nestedConfigurations{governed: map[string][]string{}, enclosingRoot: location.Root}
	resolver := settings_file.NewGoverningResolver(location.Root).WithListing(listing)
	rootGoverning, rootGoverningError := resolver.For(location.Root)
	if rootGoverningError != nil {
		return found, rootGoverningError
	}
	byBoundary := map[string]settings_file.Governing{}
	boundaryFiles := map[string][]*ast.SourceFile{}
	// The files the project only imports, by boundary. Nothing but the type check reads one, so the settings of its
	// repository are asked for their ignores alone, and it is no file of theirs for a selector to match.
	boundaryImports := map[string][]*ast.SourceFile{}
	var plainFolders []settings_file.Governing
	walked := map[string]bool{}
	for _, sourceFile := range graph.ProjectFiles() {
		path := sourceFile.FileName().AsString()
		governing, governingError := resolver.For(filepath.Dir(path))
		if governingError != nil {
			return found, governingError
		}
		if len(governing.Between) > 0 {
			plainFolders = append(plainFolders, governing)
		}
		markWalked(walked, filepath.Dir(path), governing.Directory)
		if governing.Directory == rootGoverning.Directory {
			found.rootFiles = append(found.rootFiles, path)
			continue
		}
		byBoundary[governing.Directory] = governing
		boundaryFiles[governing.Directory] = append(boundaryFiles[governing.Directory], sourceFile)
	}
	for _, sourceFile := range graph.ImportedFiles() {
		directory := filepath.Dir(sourceFile.FileName().AsString())
		governing, governingError := resolver.For(directory)
		if governingError != nil {
			return found, governingError
		}
		markWalked(walked, directory, governing.Directory)
		if governing.Directory != rootGoverning.Directory {
			byBoundary[governing.Directory] = governing
			boundaryImports[governing.Directory] = append(boundaryImports[governing.Directory], sourceFile)
		}
	}
	// Every repository between one holding a program file and the run's own is a boundary too, one holding no program
	// file of its own included, since its ignores reach the repositories nested in it as the run's reach them all.
	for _, directory := range slices.Concat(
		slices.Collect(maps.Keys(boundaryFiles)),
		slices.Collect(maps.Keys(boundaryImports)),
	) {
		if enclosingError := addEnclosingBoundaries(
			resolver,
			rootGoverning.Directory,
			directory,
			byBoundary,
			walked,
		); enclosingError != nil {
			return found, enclosingError
		}
	}
	for directory := range walked {
		found.walked = append(found.walked, directory)
	}
	sort.Strings(found.walked)

	boundaries := make([]string, 0, len(byBoundary))
	for directory := range byBoundary {
		boundaries = append(boundaries, directory)
	}
	// Outermost first, so a repository's enclosing ones are loaded, and their ignores known, before it.
	sort.Slice(boundaries, func(first, second int) bool {
		if len(boundaries[first]) != len(boundaries[second]) {
			return len(boundaries[first]) < len(boundaries[second])
		}
		return boundaries[first] < boundaries[second]
	})
	var repositories []settings.NestedRepository
	for _, directory := range boundaries {
		governing := byBoundary[directory]
		// A repository is loaded when a program file at or below it survives the ignores of those enclosing it, and
		// governs those of its own that do.
		reached := false
		var files []*ast.SourceFile
		for below, belowFiles := range boundaryFiles {
			if !pathWithin(below, directory) {
				continue
			}
			for _, sourceFile := range belowFiles {
				if ignoredByEnclosing(lintConfiguration, repositories, sourceFile.FileName().AsString()) {
					continue
				}
				reached = true
				if below == directory {
					files = append(files, sourceFile)
				}
			}
		}
		for below, belowFiles := range boundaryImports {
			reached = reached || pathWithin(below, directory) &&
				slices.ContainsFunc(belowFiles, func(sourceFile *ast.SourceFile) bool {
					return !ignoredByEnclosing(lintConfiguration, repositories, sourceFile.FileName().AsString())
				})
		}
		if !reached {
			continue
		}
		where := projectLocation{
			Root:                      directory,
			Kind:                      location.Kind,
			LintConfigurationFileName: governing.File,
			EnclosingRoot:             location.Root,
			WorkingDirectory:          location.WorkingDirectory,
		}
		nested, loadError, isRead := ahead.take(where)
		if !isRead {
			nested, loadError = loadLintConfigurationOver(files, graph, where, true)
		}
		if loadError != nil {
			return found, fmt.Errorf("loading %s: %w", relativeWhereBelow(location.Root, governing.File), loadError)
		}
		repositories = append(repositories, settings.NestedRepository{
			Directory:     directory,
			SettingsFile:  governing.File,
			Configuration: nested,
			GovernsNoFile: len(files) == 0,
		})
		for _, sourceFile := range files {
			found.governed[governing.File] = append(found.governed[governing.File], sourceFile.FileName().AsString())
		}
	}
	if refusal := refusePlainFoldersTheRunReads(
		location.Root,
		lintConfiguration,
		repositories,
		plainFolders,
		&found,
	); refusal != nil {
		return found, refusal
	}
	lintConfiguration.AttachNested(repositories)
	return found, nil
}

// addEnclosingBoundaries adds to byBoundary every repository enclosing boundary, a nested repository's root, up to
// the run's own, rootBoundary, left out, and marks walked each directory the resolver read on the way, so a `.git`
// created between two of them, which makes a repository of its own, moves the run cache's key. It stops at a
// repository byBoundary already holds, whose own enclosing ones are added when it is asked.
//
// Mutates: byBoundary and walked, as named above
func addEnclosingBoundaries(
	resolver *settings_file.GoverningResolver,
	rootBoundary string,
	boundary string,
	byBoundary map[string]settings_file.Governing,
	walked map[string]bool,
) error {
	for directory := filepath.Dir(boundary); ; {
		enclosing, enclosingError := resolver.For(directory)
		if enclosingError != nil {
			return enclosingError
		}
		markWalked(walked, directory, enclosing.Directory)
		if enclosing.Directory == rootBoundary || filepath.Dir(enclosing.Directory) == enclosing.Directory {
			return nil
		}
		if _, known := byBoundary[enclosing.Directory]; known {
			return nil
		}
		byBoundary[enclosing.Directory] = enclosing
		directory = filepath.Dir(enclosing.Directory)
	}
}

// markWalked marks walked each directory from directory up to boundary, the one the resolver answered it with, both
// included, as the resolver read them. A directory outside boundary, one outside the run's repository that takes the
// run's settings, was read by nothing, so it and those above it are left unmarked: marked, every directory up to the
// file system's root would be an input, and any file created beside the run's tree would miss the run cache.
//
// Mutates: walked as named above
func markWalked(walked map[string]bool, directory string, boundary string) {
	for walking := directory; pathWithin(walking, boundary) && !walked[walking]; walking = filepath.Dir(walking) {
		walked[walking] = true
		if walking == boundary || filepath.Dir(walking) == walking {
			return
		}
	}
}

// ignoredByEnclosing reports whether the run's configuration, or a nested repository's already loaded that encloses
// path, ignores it.
func ignoredByEnclosing(
	lintConfiguration *settings.Configuration,
	repositories []settings.NestedRepository,
	path string,
) bool {
	if lintConfiguration.Resolve(path).Ignored {
		return true
	}
	for _, repository := range repositories {
		if pathWithin(path, repository.Directory) && repository.Configuration.Resolve(path).Ignored {
			return true
		}
	}
	return false
}

// refusePlainFoldersTheRunReads refuses each settings file met in a plain folder on the way up from a program file,
// one line each, sorted and named from root, except one the run leaves out: a file the ignorePatterns of a
// configuration enclosing it match, or one .gitignore leaves out, is read by nothing, so it hides no debt, as
// discovery leaves it alone too. What the git rules were read from to leave one out is added to found's inputs.
//
// Mutates: found its ignoreFiles and indexes are what the git rules that left a file out were read from
func refusePlainFoldersTheRunReads(
	root string,
	lintConfiguration *settings.Configuration,
	repositories []settings.NestedRepository,
	plainFolders []settings_file.Governing,
	found *nestedConfigurations,
) error {
	refused := map[string]bool{}
	var refusals []error
	for _, governing := range plainFolders {
		var between []string
		for _, file := range governing.Between {
			if refused[file] || ignoredByEnclosing(lintConfiguration, repositories, file) {
				continue
			}
			if decision := settings_file.DecideGitignore(governing.Directory, file); decision.LeavesOut {
				found.ignoreFiles = append(found.ignoreFiles, decision.IgnoreFiles...)
				if decision.Index != "" {
					found.indexes = append(found.indexes, trackedIgnoredIndex{
						index: decision.Index,
						root:  governing.Directory,
						scope: relativeWhereBelow(governing.Directory, filepath.Dir(file)),
					})
				}
				continue
			}
			refused[file] = true
			between = append(between, file)
		}
		if len(between) == 0 {
			continue
		}
		governing.Between = between
		refusals = append(refusals, settings_file.RefusePlainFolders(governing, root))
	}
	sort.Slice(refusals, func(first, second int) bool { return refusals[first].Error() < refusals[second].Error() })
	return errors.Join(refusals...)
}

// checkNestedConfigurations checks each nested repository's configuration over the files it governs, as
// configureLint checks the run's own, and gives the graph the registry each decodes its rules' options through:
// anchored at its own directory and reading its own `settings`, which a nested repository's file may carry as the
// run's may. Its workers and Base folders are the run's, facts of the program found from the project root.
//
// Mutates: graph its NestedRuleOptions are each nested repository's
func checkNestedConfigurations(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
	lintConfiguration *settings.Configuration,
	found nestedConfigurations,
) error {
	for _, nested := range lintConfiguration.Nested() {
		nested.Configuration.Workers = lintConfiguration.Workers
		nested.Configuration.BaseFolders = lintConfiguration.BaseFolders
		where := relativeWhereBelow(location.Root, nested.SettingsFile)
		// A repository that governs no program file has no file of the program for its overrides to reach.
		if !nested.GovernsNoFile {
			if validateSelectorsError := nested.Configuration.ValidateSelectors(
				found.governed[nested.SettingsFile],
			); validateSelectorsError != nil {
				return fmt.Errorf("validating %s: %w", where, validateSelectorsError)
			}
		}
		if checkSettingsError := registry.CheckSettings(
			optionsBase(directoryNoter(invocation), nested.Configuration, location.Root),
		); checkSettingsError != nil {
			return fmt.Errorf("validating %s: %w", where, checkSettingsError)
		}
	}
	graph.NestedRuleOptions = nestedRuleOptions(invocation, lintConfiguration, location.Root)
	return nil
}

// nestedRuleOptions is the options registry of each nested repository's configuration, by its settings file, nil for
// a run with none.
func nestedRuleOptions(
	invocation *cohereInvocation,
	lintConfiguration *settings.Configuration,
	projectRoot string,
) map[string]settings.OptionsRegistry {
	nested := lintConfiguration.Nested()
	if len(nested) == 0 {
		return nil
	}
	options := make(map[string]settings.OptionsRegistry, len(nested))
	for _, repository := range nested {
		options[repository.SettingsFile] = registry.OptionsAt(
			optionsBase(directoryNoter(invocation), repository.Configuration, projectRoot),
		)
	}
	return options
}

// nestedLocation is the location a nested repository's configuration was loaded for, which the caches read its sources
// and its library from as they read the run's. enclosingRoot is the run's own root, as attachNestedConfigurations
// loaded it with.
func nestedLocation(repository settings.NestedRepository, enclosingRoot string) projectLocation {
	return projectLocation{
		Root:                      repository.Directory,
		LintConfigurationFileName: repository.SettingsFile,
		EnclosingRoot:             enclosingRoot,
	}
}

// nestedSetsLines is the sets line of each nested repository whose configuration has one, prefixed by its directory
// relative to root, so a nested repository judged by the detected sets alone, or by its library's sets, says so: a
// repository that loses its sets is never silent.
func nestedSetsLines(lintConfiguration *settings.Configuration, root string) []string {
	var lines []string
	for _, nested := range lintConfiguration.Nested() {
		if nested.GovernsNoFile {
			continue
		}
		if line := nested.Configuration.SetsLine(); line != "" {
			lines = append(lines, relativeWhereBelow(root, nested.Directory)+" "+line)
		}
	}
	return lines
}

// relativeWhereBelow is path relative to root, slash-separated, when it is below root, and path as it is otherwise.
func relativeWhereBelow(root string, path string) string {
	relative, relativeError := filepath.Rel(root, path)
	if relativeError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}
