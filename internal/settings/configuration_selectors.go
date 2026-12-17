package settings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// ValidateSelectors proves that every override selector reaches at least one file the linter can
// visit.
//
// This cannot run during Load: a configuration file describes patterns, while only the type graph
// knows the exact project-file population those patterns are meant to select. Keeping the check on
// Config lets the command join those two facts before a rule runs and prevents a misspelled glob
// from turning an override into a clean-looking no-op.
//
// Each pattern is checked independently rather than treating an override's files array as one or.
// If one of two patterns is stale, the other still makes the block run somewhere and a block-level
// check passes while half the intended scope is absent. A pattern that reaches only globally ignored
// files is also a no-op, so ignored files are not part of the population.
//
// An override a set cohere carries wrote is left out. Its patterns are shapes any project may or may
// not have (`**/*.generated.*`), not paths in this one, so a project with no generated file is not a
// broken config, and refusing it would make every outsider's zero-config run fail on the house's
// patterns rather than its own.
func (configuration *Configuration) ValidateSelectors(fileNames []string) error {
	return configuration.ValidateSelectorsGoverning(fileNames, nil)
}

// ValidateSelectorsGoverning is ValidateSelectors over fileNames, the files this configuration governs, where the
// files each nested repository's settings govern, elsewhere, keyed by its settings file, are no part of the
// population (#r1wsj43). An override pattern that reaches none of fileNames and reaches files one of them governs is
// refused in words that send it there: a nested repository's file inherits nothing of its parent's, so the override
// would apply to nothing.
func (configuration *Configuration) ValidateSelectorsGoverning(
	fileNames []string,
	elsewhere map[string][]string,
) error {
	// Each file split once and each pattern compiled once, rather than both on every pairing (#hsd2dfb).
	globs := configuration.globs()
	lintable := make([][]string, 0, len(fileNames))
	for _, fileName := range fileNames {
		segments := settings_file.SplitPath(configuration.relativePath(fileName))
		if settings_file.MatchesAnyGlob(globs.ignore, segments) {
			continue
		}
		lintable = append(lintable, segments)
	}

	elsewhereFiles := map[string][][]string{}
	for settingsFile, files := range elsewhere {
		for _, fileName := range files {
			elsewhereFiles[settingsFile] = append(elsewhereFiles[settingsFile],
				settings_file.SplitPath(configuration.relativePath(fileName)))
		}
	}

	type miss struct {
		override int
		pattern  string
		empty    bool
	}
	var misses []miss
	var sentElsewhere []string
	for overrideIndex, override := range configuration.Overrides {
		if settings_file.IsSet(override.File) {
			continue
		}
		if len(override.Files) == 0 {
			misses = append(misses, miss{override: overrideIndex, empty: true})
			continue
		}
		for patternIndex, pattern := range override.Files {
			compiled := globs.overrides[overrideIndex][patternIndex]
			matched := false
			for _, segments := range lintable {
				if compiled.Matches(segments) {
					matched = true
					break
				}
			}
			if matched {
				continue
			}
			if governing := reachedOnlyElsewhere(compiled, elsewhereFiles); governing != "" {
				sentElsewhere = append(sentElsewhere,
					configuration.overrideBelongsElsewhere(pattern, override.File, governing))
				continue
			}
			misses = append(misses, miss{override: overrideIndex, pattern: pattern})
		}
	}
	sort.Strings(sentElsewhere)
	if len(sentElsewhere) > 0 {
		return errors.New(strings.Join(sentElsewhere, "; "))
	}
	if len(misses) == 0 {
		return nil
	}

	sort.Slice(misses, func(first, second int) bool {
		if misses[first].override != misses[second].override {
			return misses[first].override < misses[second].override
		}
		return misses[first].pattern < misses[second].pattern
	})
	descriptions := make([]string, 0, len(misses))
	for _, missing := range misses {
		if missing.empty {
			descriptions = append(descriptions, fmt.Sprintf("override %d with no files patterns", missing.override))
			continue
		}
		descriptions = append(descriptions, fmt.Sprintf(
			"override %d pattern %s", missing.override, strconv.Quote(missing.pattern)))
	}

	return fmt.Errorf(
		"lint config declares %s, which matched none of the %d non-ignored project files; "+
			"a selector that reaches no files makes its rules vacuous",
		strings.Join(descriptions, ", "), len(lintable))
}

// reachedOnlyElsewhere is the settings file of the first nested repository, in name order, holding a file pattern
// matches, empty when it matches none of theirs.
func reachedOnlyElsewhere(pattern settings_file.Glob, elsewhere map[string][][]string) string {
	settingsFiles := make([]string, 0, len(elsewhere))
	for settingsFile := range elsewhere {
		settingsFiles = append(settingsFiles, settingsFile)
	}
	sort.Strings(settingsFiles)
	for _, settingsFile := range settingsFiles {
		for _, segments := range elsewhere[settingsFile] {
			if pattern.Matches(segments) {
				return settingsFile
			}
		}
	}
	return ""
}

// overrideBelongsElsewhere is the refusal of pattern, written in writtenIn, which reaches only files the nested
// repository whose settings file is governing governs, paths named from the configuration's root. When the
// repository keeps no settings file the words name the one to create.
func (configuration *Configuration) overrideBelongsElsewhere(
	pattern string,
	writtenIn string,
	governing string,
) string {
	where := configuration.relativePath(writtenIn)
	file := configuration.relativePath(governing)
	if _, statError := os.Stat(governing); statError != nil {
		return fmt.Sprintf("override pattern %s in %s reaches only files of %s, a repository of its own that keeps "+
			"no %s: create %s and write the override there", strconv.Quote(pattern), where,
			configuration.relativePath(filepath.Dir(governing)), settings_file.FileName, file)
	}
	return fmt.Sprintf("override pattern %s in %s reaches only files %s governs, a repository of its own: write the "+
		"override there", strconv.Quote(pattern), where, file)
}
