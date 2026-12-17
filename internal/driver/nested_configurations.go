package driver

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

/*
 * Each file is judged by the Cohere.ts at the root of its own repository (Kirk, Dec 16, #r1wsj43). A program holds
 * the files of the run's repository and of every submodule its tsconfig reaches, so one run carries many
 * configurations: the run's own, and one for each nested repository holding a program file, loaded from that
 * repository's Cohere.ts with its directory as root, or cohere's defaults when it keeps none. The run's
 * configuration dispatches each file to its repository's (settings.Configuration.AttachNested), after the ignores of
 * every configuration enclosing it, so a parent's ignore still wins.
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

	// walked is every directory from a program file's up to its boundary, the boundary included, so a settings
	// file or a `.git` created in any of them moves the run cache's key.
	walked []string
}

// attachNestedConfigurations loads the configuration of each nested repository the program's files sit in and hands
// them to lintConfiguration, the run's own. A settings file in a plain folder on the way up from a program file is
// refused by name, unless the run leaves it out (refusePlainFoldersTheRunReads).
//
// A nested repository whose files an enclosing configuration ignores, every one of them, is never loaded: the
// parent decided not to check it, as loom's `libraries/**` does its Structure submodule.
//
// Mutates: lintConfiguration it dispatches each nested repository's files to that repository's configuration
func attachNestedConfigurations(
	graph *program.Graph,
	location projectLocation,
	lintConfiguration *settings.Configuration,
) (nestedConfigurations, error) {
	found := nestedConfigurations{governed: map[string][]string{}}
	resolver := settings_file.NewGoverningResolver(location.Root)
	rootGoverning, rootGoverningError := resolver.For(location.Root)
	if rootGoverningError != nil {
		return found, rootGoverningError
	}
	byBoundary := map[string]settings_file.Governing{}
	boundaryFiles := map[string][]*ast.SourceFile{}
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
		for directory := filepath.Dir(path); !walked[directory]; directory = filepath.Dir(directory) {
			walked[directory] = true
			if directory == governing.Directory || filepath.Dir(directory) == directory {
				break
			}
		}
		if governing.Directory == rootGoverning.Directory {
			found.rootFiles = append(found.rootFiles, path)
			continue
		}
		byBoundary[governing.Directory] = governing
		boundaryFiles[governing.Directory] = append(boundaryFiles[governing.Directory], sourceFile)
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
		var files []*ast.SourceFile
		for _, sourceFile := range boundaryFiles[directory] {
			if !ignoredByEnclosing(lintConfiguration, repositories, sourceFile.FileName().AsString()) {
				files = append(files, sourceFile)
			}
		}
		if len(files) == 0 {
			continue
		}
		nested, loadError := loadLintConfigurationOver(files, graph, projectLocation{
			Root:               directory,
			Kind:               location.Kind,
			LintConfigFileName: governing.File,
			WorkingDirectory:   location.WorkingDirectory,
		})
		if loadError != nil {
			return found, fmt.Errorf("loading %s: %w", relativeWhereBelow(location.Root, governing.File), loadError)
		}
		repositories = append(repositories, settings.NestedRepository{
			Directory:     directory,
			SettingsFile:  governing.File,
			Configuration: nested,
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
	); refusal != nil {
		return found, refusal
	}
	lintConfiguration.AttachNested(repositories)
	return found, nil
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
// discovery leaves it alone too.
func refusePlainFoldersTheRunReads(
	root string,
	lintConfiguration *settings.Configuration,
	repositories []settings.NestedRepository,
	plainFolders []settings_file.Governing,
) error {
	refused := map[string]bool{}
	var refusals []error
	for _, governing := range plainFolders {
		var between []string
		for _, file := range governing.Between {
			if refused[file] || ignoredByEnclosing(lintConfiguration, repositories, file) ||
				settings_file.GitignoreLeavesOut(governing.Directory, file) {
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
	graph *program.Graph,
	location projectLocation,
	lintConfiguration *settings.Configuration,
	found nestedConfigurations,
) error {
	for _, nested := range lintConfiguration.Nested() {
		nested.Configuration.Workers = lintConfiguration.Workers
		nested.Configuration.BaseFolders = lintConfiguration.BaseFolders
		where := relativeWhereBelow(location.Root, nested.SettingsFile)
		if validateSelectorsError := nested.Configuration.ValidateSelectors(
			found.governed[nested.SettingsFile],
		); validateSelectorsError != nil {
			return fmt.Errorf("validating %s: %w", where, validateSelectorsError)
		}
		if checkSettingsError := registry.CheckSettings(
			optionsBase(nested.Configuration, location.Root),
		); checkSettingsError != nil {
			return fmt.Errorf("validating %s: %w", where, checkSettingsError)
		}
	}
	graph.NestedRuleOptions = nestedRuleOptions(lintConfiguration, location.Root)
	return nil
}

// nestedRuleOptions is the options registry of each nested repository's configuration, by its settings file, nil for
// a run with none.
func nestedRuleOptions(
	lintConfiguration *settings.Configuration,
	projectRoot string,
) map[string]settings.OptionsRegistry {
	nested := lintConfiguration.Nested()
	if len(nested) == 0 {
		return nil
	}
	options := make(map[string]settings.OptionsRegistry, len(nested))
	for _, repository := range nested {
		options[repository.SettingsFile] = registry.OptionsAt(optionsBase(repository.Configuration, projectRoot))
	}
	return options
}

// nestedLocation is the location a nested repository's configuration was loaded for, which the caches read its sources
// and its library from as they read the run's.
func nestedLocation(repository settings.NestedRepository) projectLocation {
	return projectLocation{Root: repository.Directory, LintConfigFileName: repository.SettingsFile}
}

// nestedSetsLines is the sets line of each nested repository whose configuration has one, prefixed by its directory
// relative to root, so a nested repository judged by the house stack alone, or by its library's sets, says so: a
// repository that loses its sets is never silent.
func nestedSetsLines(lintConfiguration *settings.Configuration, root string) []string {
	var lines []string
	for _, nested := range lintConfiguration.Nested() {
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
