package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// Runtime is one place a project's TypeScript runs, named in the project's own file under `runtimes`: the
// globals its files see decide what type-checks, so each runtime is judged by its own tsconfig, one program each.
type Runtime struct {
	// Name is how the project calls the runtime (`WebBrowser`, `Node`), PascalCase and unique within the project.
	Name string

	// Configuration is the runtime's tsconfig, absolute and slash separated, a file that exists. The project wrote
	// it relative to its settings file.
	Configuration string

	// Roots are what makes a file part of the runtime's program, each a glob or a directive. At least one.
	Roots []RuntimeRoot

	// DeclaredIn is the settings file that wrote the runtime, absolute, so a refusal later can name it.
	DeclaredIn string
}

// RuntimeRoot is one way a file becomes a root of a runtime's program. Exactly one of its fields is set.
type RuntimeRoot struct {
	// Glob matches files by path, relative to the configuration's Root, the directory `overrides` globs resolve
	// against.
	Glob string

	// Directive matches a file whose prologue holds this directive (`use client`). The driver finds those files
	// later; the loader only decodes the entry.
	Directive string
}

// runtimeNamePattern is what a runtime's name may be: PascalCase, so it reads like the type names it stands for.
var runtimeNamePattern = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

// runtimeKeys are the keys a runtime may write.
var runtimeKeys = []string{"configuration", "roots"}

// runtimesOf reads and checks the `runtimes` block of a project's own file. Every refusal names the file and the key
// at fault, since a block that half-loads would leave a later run checking under globals the project did not choose.
func runtimesOf(own settings_file.Layer) ([]Runtime, error) {
	refuse := func(format string, arguments ...any) ([]Runtime, error) {
		return nil, fmt.Errorf("lint config %s: %s", own.Path, fmt.Sprintf(format, arguments...))
	}

	entries, entriesError := objectEntries(own.Raw.Runtimes)
	if entriesError != nil {
		return refuse("\"runtimes\" %v", entriesError)
	}
	if len(entries) == 0 {
		return refuse("\"runtimes\" names no runtime, and a project that writes the key runs in at least one")
	}

	runtimes := make([]Runtime, 0, len(entries))
	for index, entry := range entries {
		if !runtimeNamePattern.MatchString(entry.key) {
			return refuse("\"runtimes\" names a runtime %q, and a runtime's name is PascalCase "+
				"(%s)", entry.key, runtimeNamePattern)
		}
		// A runtime keeps its cache in a directory named for it, and a disk that folds case, as macOS's does, makes
		// two names that differ in case alone one directory.
		for _, earlier := range entries[:index] {
			if strings.EqualFold(earlier.key, entry.key) {
				return refuse("\"runtimes\" names %q and %q, which differ in case alone, and a disk that folds case "+
					"would keep both runtimes' caches in one directory: name them apart", earlier.key, entry.key)
			}
		}
		runtime, runtimeError := runtimeOf(own, entry.key, entry.value)
		if runtimeError != nil {
			return nil, runtimeError
		}
		runtimes = append(runtimes, runtime)
	}
	slices.SortFunc(runtimes, func(left, right Runtime) int { return strings.Compare(left.Name, right.Name) })
	return runtimes, nil
}

// runtimeOf checks one runtime's block.
func runtimeOf(own settings_file.Layer, name string, block json.RawMessage) (Runtime, error) {
	refuse := func(key string, format string, arguments ...any) (Runtime, error) {
		keyPath := "runtimes." + name
		if key != "" {
			keyPath += "." + key
		}
		return Runtime{}, fmt.Errorf("lint config %s: %q %s", own.Path, keyPath, fmt.Sprintf(format, arguments...))
	}

	fields, fieldsError := objectEntries(block)
	if fieldsError != nil {
		return refuse("", "%v", fieldsError)
	}
	written := map[string]json.RawMessage{}
	for _, field := range fields {
		if !slices.Contains(runtimeKeys, field.key) {
			return refuse(field.key, "is not a key of a runtime, which writes %s", strings.Join(runtimeKeys, " and "))
		}
		written[field.key] = field.value
	}

	configurationBytes, hasConfiguration := written["configuration"]
	if !hasConfiguration {
		return refuse("configuration", "is missing, and a runtime names the tsconfig it is checked under")
	}
	var configurationPath string
	if decodeError := json.Unmarshal(configurationBytes, &configurationPath); decodeError != nil ||
		configurationPath == "" {
		return refuse("configuration", "must be a non-empty path, relative to the settings file")
	}
	absolute := configurationPath
	if !filepath.IsAbs(absolute) {
		absolute = filepath.Join(filepath.Dir(own.Path), absolute)
	}
	absolute = filepath.Clean(absolute)
	if information, statError := os.Stat(absolute); statError != nil || !information.Mode().IsRegular() {
		return refuse("configuration", "names %s, which is not a file", absolute)
	}

	rootsBytes, hasRoots := written["roots"]
	if !hasRoots {
		return refuse("roots", "is missing, and a runtime names what roots its program")
	}
	var rawRoots []json.RawMessage
	if decodeError := json.Unmarshal(rootsBytes, &rawRoots); decodeError != nil {
		return refuse("roots", "must be a list of globs and {directive} entries")
	}
	if len(rawRoots) == 0 {
		return refuse("roots", "is empty, and a runtime needs at least one root")
	}
	roots := make([]RuntimeRoot, 0, len(rawRoots))
	for index, rawRoot := range rawRoots {
		root, rootError := runtimeRootOf(rawRoot)
		if rootError != nil {
			return refuse(fmt.Sprintf("roots[%d]", index), "%v", rootError)
		}
		roots = append(roots, root)
	}

	return Runtime{
		Name:          name,
		Configuration: filepath.ToSlash(absolute),
		Roots:         roots,
		DeclaredIn:    own.Path,
	}, nil
}

// runtimeRootOf decodes one root: a non-empty glob, or an object whose only key is a non-empty `directive`.
func runtimeRootOf(rawRoot json.RawMessage) (RuntimeRoot, error) {
	// Go whitespace: rawRoot is JSON the settings reader wrote, whose whitespace (space, tab, line feed, carriage
	// return) Go's set holds whole, and no JavaScript tool reads it.
	trimmed := bytes.TrimSpace(rawRoot)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var glob string
		if decodeError := json.Unmarshal(trimmed, &glob); decodeError != nil || glob == "" {
			return RuntimeRoot{}, errors.New("is an empty glob, and a glob root names the files it matches")
		}
		return RuntimeRoot{Glob: glob}, nil
	}
	fields, fieldsError := objectEntries(trimmed)
	if fieldsError != nil {
		return RuntimeRoot{}, errors.New("must be a glob or an object with one key, \"directive\"")
	}
	for _, field := range fields {
		if field.key != "directive" {
			return RuntimeRoot{}, fmt.Errorf("has the key %q, and a root object writes only \"directive\"", field.key)
		}
	}
	if len(fields) != 1 {
		return RuntimeRoot{}, errors.New("must be an object with exactly one key, \"directive\"")
	}
	var directive string
	if decodeError := json.Unmarshal(fields[0].value, &directive); decodeError != nil || directive == "" {
		return RuntimeRoot{}, errors.New("has an empty \"directive\", and a directive root names what it finds")
	}
	return RuntimeRoot{Directive: directive}, nil
}

// objectEntry is one key of a JSON object and its value as written.
type objectEntry struct {
	key   string
	value json.RawMessage
}

// objectEntries is the keys of the JSON object in raw, in the order written. A key written twice is refused by
// name, which decoding into a map would hide by keeping the last, and so is anything that is not an object.
func objectEntries(raw json.RawMessage) ([]objectEntry, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	opening, openingError := decoder.Token()
	if delimiter, isDelimiter := opening.(json.Delim); openingError != nil || !isDelimiter || delimiter != '{' {
		return nil, errors.New("must be an object")
	}
	var entries []objectEntry
	seen := map[string]bool{}
	for decoder.More() {
		keyToken, keyError := decoder.Token()
		key, isKey := keyToken.(string)
		if keyError != nil || !isKey {
			return nil, errors.New("must be an object")
		}
		if seen[key] {
			return nil, fmt.Errorf("writes %q twice", key)
		}
		seen[key] = true
		var value json.RawMessage
		if decodeError := decoder.Decode(&value); decodeError != nil {
			return nil, fmt.Errorf("has an unreadable value for %q", key)
		}
		entries = append(entries, objectEntry{key: key, value: value})
	}
	if _, closingError := decoder.Token(); closingError != nil && !errors.Is(closingError, io.EOF) {
		return nil, errors.New("must be an object")
	}
	return entries, nil
}
