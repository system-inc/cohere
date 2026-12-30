package format_options

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Resolver resolves directories for one run, remembering each directory's answer so a tree of many
// directories walks each ancestor once, and sharing every settings file's chain across runs (see
// chainOf).
//
// A directory's answer is kept for the Resolver's life, which is one run: a Prettier config or a
// settings file appearing mid-run is not seen until the next one. Measured on a project of 3,926 program files
// (#mtf2sxt): 888 directories resolving afresh re-read and re-parsed one of 3 chains each, about
// 1.8ms and 2.6 megabytes a directory, most of the formatter's processor time.
type Resolver struct {
	mutex       sync.Mutex
	byDirectory map[string]resolved
}

// Resolve answers as the package's Resolve does, from memory where it can.
func (resolver *Resolver) Resolve(directory string) (Resolution, error) {
	absolute, absolutePathError := filepath.Abs(directory)
	if absolutePathError != nil {
		return Resolution{}, absolutePathError
	}
	answer := resolver.resolve(absolute)
	return answer.resolution, answer.resolveError
}

func (resolver *Resolver) resolve(directory string) resolved {
	resolver.mutex.Lock()
	known, present := resolver.byDirectory[directory]
	resolver.mutex.Unlock()
	if present {
		return known
	}

	answer := resolver.resolveHere(directory)
	resolver.mutex.Lock()
	resolver.byDirectory[directory] = answer
	resolver.mutex.Unlock()
	return answer
}

// resolveHere is one step of the walk up. Old config is refused wherever the walk meets it, up to and
// including the directory whose settings win: cohere never reads it, so keeping it is a second
// statement of the options that nothing checks. A repository's root answers with its own Cohere.ts, or the
// standard format when it keeps none (#r1wsj43). A Cohere.ts in any other folder of a repository is refused, naming the
// one that governs in its place; outside every repository it is the nearest, and answers. A directory with
// neither answers as its parent does.
func (resolver *Resolver) resolveHere(directory string) resolved {
	leftover, found, holdsManifest, prettierConfigurationInError := prettierConfigurationIn(directory)
	if prettierConfigurationInError != nil {
		return resolved{resolveError: prettierConfigurationInError}
	}
	if found {
		return resolved{
			resolveError: fmt.Errorf(
				"%s: %w; delete it, since cohere reads format options only from a \"format\" block in %s",
				leftover,
				ErrorPrettierConfigurationRemains,
				settings_file.FileName,
			),
		}
	}

	if refusal := settings_file.Refuse(directory); refusal != nil {
		return resolved{resolveError: refusal}
	}
	path := settings_file.PathIn(directory)
	_, statError := os.Stat(path)
	holdsSettings := statError == nil
	isRepository := settings_file.IsRepositoryRoot(directory)
	step := &Climb{directory: directory, holdsSettings: holdsSettings, holdsManifest: holdsManifest,
		isRepository: isRepository}
	if isRepository {
		if holdsSettings {
			resolution, chainOfError := chainOf(path)
			return resolved{resolution: reachedBy(resolution, step), resolveError: chainOfError, boundary: directory}
		}
		// A repository that keeps no settings is judged by cohere's defaults, never by a parent's.
		resolution, standardResolutionError := standardResolution()
		return resolved{resolution: reachedBy(resolution, step), resolveError: standardResolutionError,
			boundary: directory}
	}
	if holdsSettings && gitignore.RepositoryOf(directory) == "" {
		resolution, chainOfError := chainOf(path)
		return resolved{resolution: reachedBy(resolution, step), resolveError: chainOfError}
	}

	parent := filepath.Dir(directory)
	if parent == directory {
		// No settings anywhere above: zero config, which is the detected sets and the standard format.
		resolution, standardResolutionError := standardResolution()
		return resolved{resolution: reachedBy(resolution, step), resolveError: standardResolutionError}
	}
	above := resolver.resolve(parent)
	if holdsSettings && above.resolveError == nil && !leftOutByTheRun(above, path) {
		return resolved{resolveError: settings_file.RefusePlainFolders(settings_file.Governing{
			Directory:  above.boundary,
			File:       settings_file.PathIn(above.boundary),
			Repository: true,
			Between:    []string{path},
		}, above.boundary)}
	}
	step.above = above.resolution.Climb
	above.resolution = reachedBy(above.resolution, step)
	return above
}

// reachedBy is resolution as the climb that ends at step asked for it. Its options are shared between the directories
// that resolve to them, and the climb is each one's own.
func reachedBy(resolution Resolution, step *Climb) Resolution {
	resolution.Climb = step
	return resolution
}

// leftOutByTheRun reports whether a run leaves the settings file at path out, as discovery does: the ignorePatterns of
// the boundary's settings match it, or the boundary's repository's .gitignore files do. Nothing reads such a file, so
// it hides no debt and is never refused (#r1wsj43).
//
// Only the innermost boundary is asked, where lint asks every configuration enclosing the file up to the run's
// (driver.ignoredByEnclosing): a resolver knows no run's root to stop at. The two agree wherever an enclosing
// repository's ignore takes the folder whole, since the format walk of a nested repository holds the ignorePatterns
// of every repository enclosing it as layers and never offers a file below, so no option of that folder is resolved.
// They part only where an enclosing repository names the settings file alone and not the folder's other files: then
// formatting those files refuses it here, and each is named as not checked.
func leftOutByTheRun(boundary resolved, path string) bool {
	relative, relativeError := filepath.Rel(boundary.boundary, path)
	if relativeError != nil {
		return false
	}
	return settings_file.MatchAny(boundary.resolution.IgnorePatterns, filepath.ToSlash(relative)) ||
		settings_file.GitignoreLeavesOut(boundary.boundary, path)
}
