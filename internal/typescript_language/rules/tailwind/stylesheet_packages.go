package tailwind

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	tailwindcollapse "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
)

// packageStylesheetResolver resolves a bare `@import` specifier through node_modules, the way Tailwind's own
// resolver finds `@import "highlight.js/styles/night-owl.css"`. Tailwind resolves with enhanced-resolve under
// the `style` condition, the `style` main field and the `.css` extension (@tailwindcss/node at 4.3.5), and
// this is that resolution for the shapes a stylesheet import takes:
//
//   - The package is the first directory named for it in a node_modules, walking up from the importing file.
//   - When its package.json has `exports`, the subpath resolves through it, by exact key or by the one `*`
//     pattern Node picks, under the `style` and `default` conditions in the order they are written. A subpath
//     `exports` does not map is refused with an error naming the package and the subpath, never read at its
//     plain path: the package said that file is not part of its interface.
//   - Without `exports`, the subpath is the file at that path, with `.css` added when only that exists, and
//     the bare package is its `style` field or its `index.css`.
//
// Every question goes through fileSystem, so each node_modules probed, each package.json read and each
// stylesheet found is recorded, and the findings cache keys the Tailwind rules on all of them.
//
// `tailwindcss` itself, and a specifier no node_modules holds, go to next, which resolves `tailwindcss` against
// the installed package the load found and reads anything else relative to the importing file, as this loader
// always has.
func packageStylesheetResolver(
	next tailwindcollapse.StylesheetResolver,
	fileSystem *rule.RecordingFileSystem,
) tailwindcollapse.StylesheetResolver {
	return func(specifier string, base string) (string, error) {
		packageName, subpath, isBare := splitPackageSpecifier(specifier)
		if !isBare {
			return next(specifier, base)
		}
		packageDirectory := findPackageDirectory(base, packageName, fileSystem)
		if packageDirectory == "" {
			return next(specifier, base)
		}
		return resolvePackageStylesheet(packageDirectory, packageName, subpath, fileSystem)
	}
}

// splitPackageSpecifier reads a bare specifier as a package name and the subpath inside it, `.` for the package
// itself: `highlight.js/styles/night-owl.css` is `highlight.js` and `./styles/night-owl.css`, and
// `@scope/name/theme.css` is `@scope/name` and `./theme.css`. A relative or absolute path, a URL, and
// `tailwindcss` are not bare here.
func splitPackageSpecifier(specifier string) (packageName string, subpath string, isBare bool) {
	if specifier == "" || strings.HasPrefix(specifier, ".") || strings.HasPrefix(specifier, "/") ||
		strings.Contains(specifier, ":") {
		return "", "", false
	}
	nameParts := 1
	if strings.HasPrefix(specifier, "@") {
		nameParts = 2
	}
	parts := strings.SplitN(specifier, "/", nameParts+1)
	if len(parts) < nameParts {
		return "", "", false
	}
	for _, part := range parts[:nameParts] {
		if part == "" || part == "@" {
			return "", "", false
		}
	}
	packageName = strings.Join(parts[:nameParts], "/")
	if packageName == "tailwindcss" {
		return "", "", false
	}
	subpath = "."
	if len(parts) > nameParts {
		subpath = "./" + parts[nameParts]
	}
	return packageName, subpath, true
}

// findPackageDirectory is the first node_modules directory named for the package, walking up from base to the
// filesystem root, or empty when there is none.
func findPackageDirectory(base string, packageName string, fileSystem *rule.RecordingFileSystem) string {
	directory := base
	for {
		candidate := filepath.Join(directory, "node_modules", filepath.FromSlash(packageName))
		if fileSystem.DirectoryExists(tspath.RootedDirectoryPath(candidate)) {
			return candidate
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return ""
		}
		directory = parent
	}
}

// resolvePackageStylesheet is the file a subpath of an installed package names, through its `exports` when it
// has them.
func resolvePackageStylesheet(
	packageDirectory string,
	packageName string,
	subpath string,
	fileSystem *rule.RecordingFileSystem,
) (string, error) {
	var manifest map[string]json.RawMessage
	manifestPath := filepath.Join(packageDirectory, "package.json")
	manifestText, hasManifest := fileSystem.ReadFile(tspath.RootedFilePath(manifestPath))
	if hasManifest {
		if decodeError := json.Unmarshal([]byte(manifestText), &manifest); decodeError != nil {
			return "", fmt.Errorf("reading %s's package.json: %w", packageName, decodeError)
		}
	}

	// `"exports": null` is the same as no `exports`, as Node reads it.
	exports, hasExports := manifest["exports"]
	if hasExports && string(bytes.Trim(exports, json_value.Whitespace)) != "null" {
		target, isMapped, exportsError := exportsTargetFor(exports, subpath)
		if exportsError != nil {
			return "", fmt.Errorf("%s's package.json `exports`: %w", packageName, exportsError)
		}
		if !isMapped {
			return "", fmt.Errorf(
				"%s's package.json `exports` maps no stylesheet to %q, so the package does not offer that file",
				packageName, subpath,
			)
		}
		return filepath.Join(packageDirectory, filepath.FromSlash(target)), nil
	}

	if subpath == "." {
		var style string
		// Ignored: a `style` field that is absent or not a string names nothing, and index.css is the fallback.
		_ = json.Unmarshal(manifest["style"], &style)
		if style == "" {
			style = "index.css"
		}
		return filepath.Join(packageDirectory, filepath.FromSlash(style)), nil
	}
	plain := filepath.Join(packageDirectory, filepath.FromSlash(subpath))
	if !strings.HasSuffix(plain, ".css") && !fileSystem.FileExists(tspath.RootedFilePath(plain)) &&
		fileSystem.FileExists(tspath.RootedFilePath(plain+".css")) {
		return plain + ".css", nil
	}
	return plain, nil
}

// exportsTargetFor is the package-relative file `exports` maps subpath to, and whether it maps it at all.
//
// An object whose keys start with `.` maps subpaths: an exact key wins, then the `*` pattern with the longest
// part before its star, and the longer key on a tie, which is Node's PATTERN_KEY_COMPARE. Anything else is the
// mapping for `.` alone.
func exportsTargetFor(exports json.RawMessage, subpath string) (string, bool, error) {
	trimmed := bytes.Trim(exports, json_value.Whitespace)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		keys, keysError := json_value.ObjectKeysInOrder(trimmed)
		if keysError != nil {
			return "", false, keysError
		}
		if len(keys) > 0 && strings.HasPrefix(keys[0], ".") {
			var subpaths map[string]json.RawMessage
			if decodeError := json.Unmarshal(trimmed, &subpaths); decodeError != nil {
				return "", false, decodeError
			}
			if value, isExact := subpaths[subpath]; isExact && !strings.Contains(subpath, "*") {
				return conditionalTarget(value, "")
			}
			bestKey := ""
			for _, key := range keys {
				star := strings.Index(key, "*")
				if star < 0 || strings.LastIndex(key, "*") != star {
					continue
				}
				if !strings.HasPrefix(subpath, key[:star]) || !strings.HasSuffix(subpath, key[star+1:]) ||
					len(subpath) < len(key) {
					continue
				}
				if bestKey == "" || patternKeyIsBetter(key, bestKey) {
					bestKey = key
				}
			}
			if bestKey == "" {
				return "", false, nil
			}
			star := strings.Index(bestKey, "*")
			matched := subpath[star : len(subpath)-(len(bestKey)-star-1)]
			return conditionalTarget(subpaths[bestKey], matched)
		}
	}
	if subpath != "." {
		return "", false, nil
	}
	return conditionalTarget(trimmed, "")
}

// patternKeyIsBetter is Node's PATTERN_KEY_COMPARE for two `*` keys: the longer part before the star wins, and
// the longer key when those tie.
func patternKeyIsBetter(key string, best string) bool {
	keyBase := strings.Index(key, "*") + 1
	bestBase := strings.Index(best, "*") + 1
	if keyBase != bestBase {
		return keyBase > bestBase
	}
	return len(key) > len(best)
}

// conditionalTarget resolves one `exports` value: a path, null for a file deliberately not exported, an array
// whose first resolving entry wins, or conditions read in the order they are written, where `style` and
// `default` match and the first that resolves wins. matched replaces each `*` in the path.
func conditionalTarget(value json.RawMessage, matched string) (string, bool, error) {
	trimmed := bytes.Trim(value, json_value.Whitespace)
	if len(trimmed) == 0 {
		return "", false, fmt.Errorf("an empty value")
	}
	switch trimmed[0] {
	case 'n':
		return "", false, nil
	case '"':
		var target string
		if decodeError := json.Unmarshal(trimmed, &target); decodeError != nil {
			return "", false, decodeError
		}
		target = strings.ReplaceAll(target, "*", matched)
		cleaned := path.Clean(target)
		if !strings.HasPrefix(target, "./") || cleaned == ".." || strings.HasPrefix(cleaned, "../") ||
			strings.Contains("/"+cleaned+"/", "/node_modules/") {
			return "", false, fmt.Errorf("the target %q is not a path inside the package", target)
		}
		return cleaned, true, nil
	case '[':
		var entries []json.RawMessage
		if decodeError := json.Unmarshal(trimmed, &entries); decodeError != nil {
			return "", false, decodeError
		}
		for _, entry := range entries {
			// An entry that is not a valid target is passed over for the next, as Node passes over it.
			if target, isMapped, entryError := conditionalTarget(entry, matched); entryError == nil && isMapped {
				return target, true, nil
			}
		}
		return "", false, nil
	case '{':
		keys, keysError := json_value.ObjectKeysInOrder(trimmed)
		if keysError != nil {
			return "", false, keysError
		}
		var conditions map[string]json.RawMessage
		if decodeError := json.Unmarshal(trimmed, &conditions); decodeError != nil {
			return "", false, decodeError
		}
		for _, key := range keys {
			if key != "style" && key != "default" {
				continue
			}
			target, isMapped, conditionError := conditionalTarget(conditions[key], matched)
			if conditionError != nil {
				return "", false, conditionError
			}
			if isMapped {
				return target, true, nil
			}
		}
		return "", false, nil
	}
	return "", false, fmt.Errorf("the value %s is not a path, a list or conditions", trimmed)
}
