package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// PlacedPackage is one entry of the go block's placedPackages (#hkd0np1): files of the project that compile only as a
// package of another module, never in a build of their own, as adamic's lint oracles compile only in its nested cohere
// module under an overlay. cohere-go loads Files there as one package, named As, in the module at Module, under Tags,
// and checks them at their own paths with the project's settings.
//
//	{ "go": { "placedPackages": [ {
//		"files": ["lint/oracle_main.go", "lint/rules/*/oracle.go"],
//		"module": "cohere", "as": "adamic_lint_oracle", "tags": ["lintoracle"],
//		"reason": "Each oracle imports cohere's internals, which only a package of cohere's module may."
//	} ] } }
type PlacedPackage struct {
	// Files are the package's files, each a slash path from the settings file's directory, where a segment may hold
	// path.Match's `*`, `?` and classes, and none may climb out with `..`.
	Files []string

	// Module is the directory, a slash path from the settings file's directory, of the module the package compiles in.
	Module string

	// As is the package's directory below Module, one segment, which must not be on the disk: cohere-go places the
	// files there through an overlay alone.
	As string

	// Tags are the build tags the package loads under, each a word, sorted and each once.
	Tags []string

	// Reason is why the files compile only there, in a sentence.
	Reason string
}

// PlacedSegmentPattern is a placed package's As, and each of its tags: a Go identifier's letters, digits and
// underscores, starting with a letter, as a package directory and a build tag are spelled, for the settings schema
// (internal/settings/schema) to read rather than copy.
const PlacedSegmentPattern = `^[A-Za-z][A-Za-z0-9_]*$`

// placedSegmentPattern is PlacedSegmentPattern, compiled.
var placedSegmentPattern = regexp.MustCompile(PlacedSegmentPattern)

// placedPackageKeys are the keys a placedPackages entry takes.
var placedPackageKeys = []string{"as", "files", "module", "reason", "tags"}

// ReadPlacedPackages is the go block's placedPackages in the file Path names, as Load reads them (parsePlacedPackages),
// and none when the file or its go block gives none, for the census, which reads them before the rules are known, as
// ReadTargets is for build selection.
func ReadPlacedPackages(root string, explicitPath string) ([]PlacedPackage, error) {
	path := Path(root, explicitPath)
	contents, readError := settings_file.Read(path)
	if errors.Is(readError, fs.ErrNotExist) && explicitPath == "" {
		return nil, nil
	}
	if readError != nil {
		return nil, fmt.Errorf("reading %s: %w", path, readError)
	}
	block, hasBlock, blockError := goBlock(contents, path)
	if blockError != nil || !hasBlock {
		return nil, blockError
	}
	rawPlaced, hasPlaced := block["placedPackages"]
	if !hasPlaced {
		return nil, nil
	}
	placed, placedError := parsePlacedPackages(rawPlaced)
	if placedError != nil {
		return nil, fmt.Errorf("reading %s: %w", path, placedError)
	}
	return placed, nil
}

// parsePlacedPackages reads the go block's placedPackages. Every entry names its files, its module, the package
// directory it is placed as and why, and an entry that would place nothing or place it somewhere ambiguous is refused:
// an unknown key, no files, a path that climbs out or is absolute, an As that is no single identifier, a tag that is no
// word, a blank reason, and two entries placed at the same directory.
func parsePlacedPackages(value json.RawMessage) ([]PlacedPackage, error) {
	var entries []json.RawMessage
	if jsonKind(value) != '[' || json.Unmarshal(value, &entries) != nil {
		return nil, fmt.Errorf("the go block's placedPackages is %s, which is not a list of placed packages", value)
	}
	placed := make([]PlacedPackage, 0, len(entries))
	seen := map[string]bool{}
	for index, entry := range entries {
		parsed, parseError := parsePlacedPackage(entry)
		if parseError != nil {
			return nil, fmt.Errorf("the go block's placedPackages entry %d %w", index+1, parseError)
		}
		at := path.Join(parsed.Module, parsed.As)
		if seen[at] {
			return nil, fmt.Errorf("the go block's placedPackages place two packages at %s", at)
		}
		seen[at] = true
		placed = append(placed, parsed)
	}
	return placed, nil
}

// parsePlacedPackage reads one placedPackages entry, or says what is wrong with it, as a phrase after the entry's name.
func parsePlacedPackage(value json.RawMessage) (PlacedPackage, error) {
	object, isObject := decodeObject(value)
	if !isObject {
		return PlacedPackage{}, fmt.Errorf("is %s, which is not an object", value)
	}
	var unknown []string
	for key := range object {
		if !slices.Contains(placedPackageKeys, key) {
			unknown = append(unknown, fmt.Sprintf("%q", key))
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return PlacedPackage{}, fmt.Errorf("declares %s, which cohere-go does not read; an entry takes \"files\", "+
			"\"module\", \"as\", \"tags\" and \"reason\"", strings.Join(unknown, ", "))
	}
	var placed PlacedPackage
	files, filesError := stringList(object["files"], "files")
	if filesError != nil {
		return PlacedPackage{}, filesError
	}
	if len(files) == 0 {
		return PlacedPackage{}, errors.New("names no files, so it would place nothing")
	}
	for _, file := range files {
		if problem := relativePathProblem(file); problem != "" {
			return PlacedPackage{}, fmt.Errorf("names the file %q, which %s", file, problem)
		}
		if _, matchError := path.Match(file, ""); matchError != nil {
			return PlacedPackage{}, fmt.Errorf("names the file %q, which is no pattern path.Match reads", file)
		}
	}
	placed.Files = files
	module, moduleError := oneString(object["module"], "module")
	if moduleError != nil {
		return PlacedPackage{}, moduleError
	}
	if problem := relativePathProblem(module); problem != "" {
		return PlacedPackage{}, fmt.Errorf("names the module %q, which %s", module, problem)
	}
	placed.Module = module
	as, asError := oneString(object["as"], "as")
	if asError != nil {
		return PlacedPackage{}, asError
	}
	if !placedSegmentPattern.MatchString(as) {
		return PlacedPackage{}, fmt.Errorf("places its package as %q, which is not one directory spelled as a Go "+
			"identifier", as)
	}
	placed.As = as
	if rawTags, hasTags := object["tags"]; hasTags {
		tags, tagsError := stringList(rawTags, "tags")
		if tagsError != nil {
			return PlacedPackage{}, tagsError
		}
		for _, tag := range tags {
			if !placedSegmentPattern.MatchString(tag) {
				return PlacedPackage{}, fmt.Errorf("names the tag %q, which is not a build tag's word", tag)
			}
		}
		slices.Sort(tags)
		placed.Tags = slices.Compact(tags)
	}
	reason, reasonError := oneString(object["reason"], "reason")
	if reasonError != nil {
		return PlacedPackage{}, reasonError
	}
	if strings.TrimSpace(reason) == "" {
		return PlacedPackage{}, errors.New("gives no reason: say why its files compile only in the other module, " +
			"in a sentence")
	}
	placed.Reason = reason
	return placed, nil
}

// relativePathProblem is what makes name no slash path below the settings file's directory, empty when it is one.
func relativePathProblem(name string) string {
	switch {
	case name == "":
		return "is empty"
	case strings.HasPrefix(name, "/") || strings.Contains(name, "\\"):
		return "is not a slash path from the settings file's directory"
	case path.Clean(name) != name:
		return fmt.Sprintf("is not written cleanly, as %q", path.Clean(name))
	case name == ".." || strings.HasPrefix(name, "../"):
		return "climbs out of the settings file's directory"
	}
	return ""
}

// oneString is value as a string, or why it is none, naming the key it was read under. A key not there is a nil value.
func oneString(value json.RawMessage, key string) (string, error) {
	var text string
	if value == nil || jsonKind(value) != '"' || json.Unmarshal(value, &text) != nil {
		return "", fmt.Errorf("has no %q written as a string", key)
	}
	return text, nil
}

// stringList is value as a list of strings, or why it is none, naming the key it was read under.
func stringList(value json.RawMessage, key string) ([]string, error) {
	var items []json.RawMessage
	if value == nil || jsonKind(value) != '[' || json.Unmarshal(value, &items) != nil {
		return nil, fmt.Errorf("has no %q written as a list of strings", key)
	}
	list := make([]string, 0, len(items))
	for _, item := range items {
		text, textError := oneString(item, key)
		if textError != nil {
			return nil, fmt.Errorf("has a %q entry %s, which is not a string", key, item)
		}
		list = append(list, text)
	}
	return list, nil
}
