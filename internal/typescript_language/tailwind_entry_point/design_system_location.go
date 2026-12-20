package tailwind_entry_point

import (
	"errors"
	"fmt"
	"path/filepath"
)

// ErrorTailwindNotInstalled is returned when no `tailwindcss` resolves from a configured `cwd`. Upstream
// disables the rule with a warning there, so a rule holding it skips the file rather than declining
// loudly.
var ErrorTailwindNotInstalled = errors.New("tailwindcss does not resolve from the configured cwd")

// DesignSystemLocation is where a rule's options say the design system is: upstream's `cwd`,
// `entryPoint` and `tailwindConfig`, with the directory a relative path anchors to. The zero value is
// the default, the project's own stylesheet found by FindEntryPoint.
type DesignSystemLocation struct {
	// Anchor is upstream's `ctx.cwd`, the directory ESLint runs from, which is the config file's
	// directory here. Empty means the project root.
	Anchor string
	// WorkingDirectory is upstream's `cwd`, as written: where Tailwind and the stylesheet are looked for from,
	// relative to Anchor when relative.
	WorkingDirectory string
	// ConfigurationPaths is upstream's `entryPoint ?? tailwindConfig`, as written: entryPoint's candidates in order,
	// or tailwindConfig alone.
	ConfigurationPaths ConfigurationPaths
	// Tsconfig is upstream's `tsconfig`, as written. It never chooses the stylesheet, only how its
	// imports resolve, so it leaves a location default.
	Tsconfig string
}

// LocationOf is the location the four options upstream reads name, anchored at the config's directory: the
// stylesheet is `entryPoint ?? tailwindConfig`, entryPoint's candidates when it names any.
func LocationOf(
	anchor string,
	entryPoint EntryPointPaths,
	tailwindConfiguration string,
	workingDirectory string,
	tsconfig string,
) DesignSystemLocation {
	configurationPaths := ConfigurationPathsOf(entryPoint...)
	if len(entryPoint) == 0 && tailwindConfiguration != "" {
		configurationPaths = ConfigurationPathsOf(tailwindConfiguration)
	}
	return DesignSystemLocation{
		Anchor:             anchor,
		WorkingDirectory:   workingDirectory,
		ConfigurationPaths: configurationPaths,
		Tsconfig:           tsconfig,
	}
}

// IsDefault reports whether no option named a location, so the project's own stylesheet is used.
func (location DesignSystemLocation) IsDefault() bool {
	return location.WorkingDirectory == "" && location.ConfigurationPaths == ""
}

// WorkingDirectoryFrom is upstream's `ctx.cwd` for this location: the anchor, or the project root when there is none,
// with `cwd` resolved against it when written.
func (location DesignSystemLocation) WorkingDirectoryFrom(projectRoot string) string {
	anchor := location.Anchor
	if anchor == "" {
		anchor = projectRoot
	}
	if location.WorkingDirectory != "" {
		return ResolvePath(anchor, location.WorkingDirectory)
	}
	return anchor
}

// ConfiguredEntryPoint is the stylesheet a named location resolves to, and the installed tailwindcss
// it reads with, as upstream's getTailwindConfigPath resolves them. Zero config's detection of cohere:tailwind
// (internal/typescript_language/detected_sets) calls it, so a project whose settings name its stylesheet is found by
// the same search its rules then make.
func ConfiguredEntryPoint(
	projectRoot string,
	location DesignSystemLocation,
	fileExists func(path string) bool,
) (string, string, error) {
	anchor := location.Anchor
	if anchor == "" {
		anchor = projectRoot
	}
	cwd := anchor
	if location.WorkingDirectory != "" {
		cwd = ResolvePath(anchor, location.WorkingDirectory)
	}

	packageRoot := FindPackageRoot(cwd, fileExists)
	if packageRoot == "" {
		return "", "", fmt.Errorf("%w: %s", ErrorTailwindNotInstalled, cwd)
	}

	// The candidates are looked for in order, each by upstream's search, and the first found is read. Every probe
	// goes through fileExists, the program's filesystem, so the run cache signs each candidate's presence and
	// absence: a project that moves its stylesheet between candidates recomputes. None found falls back to the
	// default theme, as upstream does for its one path, which then warns in every message; the warning is not
	// ported, since these rules' messages are their own.
	entryPoint := ""
	for _, candidate := range location.ConfigurationPaths.List() {
		entryPoint = findPathRecursive(cwd, cwd, candidate, fileExists)
		if entryPoint != "" {
			break
		}
	}
	if entryPoint == "" {
		entryPoint = filepath.Join(packageRoot, "theme.css")
		if !fileExists(entryPoint) {
			return "", "", fmt.Errorf("no default Tailwind theme at %s", entryPoint)
		}
	}
	return entryPoint, packageRoot, nil
}

// findPathRecursive is upstream's search (async-utils/fs.js at 4.7.0) for one path: the path resolved
// against start, and if it is not there, the same file name one directory up, and so on, stopping at
// the filesystem root or once the directory searched is cwd itself.
func findPathRecursive(cwd string, start string, entry string, fileExists func(path string) bool) string {
	for candidate := ResolvePath(start, entry); ; {
		if fileExists(candidate) {
			return candidate
		}
		directory := filepath.Dir(candidate)
		parent := filepath.Dir(directory)
		if parent == directory || directory == cwd {
			return ""
		}
		candidate = filepath.Join(parent, filepath.Base(candidate))
	}
}

// ResolvePath is Node's path.resolve for two segments: an absolute path stands, a relative one joins.
func ResolvePath(base string, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}
