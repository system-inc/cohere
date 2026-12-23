package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/command/steward/internal/swift_tests_read_paths"
	"github.com/system-inc/cohere/internal/git_tree"
)

// What the Swift tests read of policy (#51pncv9), keyed by that alone rather than by the directory whole: 7 of 8
// landings that ran swift-tests again on Shackler changed only a Go rule's code or a message only TypeScript renders,
// about 300 s each, and no Swift test reads either. Each selection below is broader than the Swift test's own, so it
// can move the key when that test's reading didn't, and never hold it when the reading moved. Of the TypeScript rules
// the Swift tests read nothing (#ycqg4sc), nor of the verdict each takes in Swift (#554g9kj): Go's
// TestEveryRuleThatTakesASwiftVerdictHasOne holds those verdicts to both registries, and they sit outside
// swift_tests_read_paths.Package, so a TypeScript rule added, renamed or changed never runs them again.

// swiftTestsMessageDepth is the deepest a messages file may nest for its parse to be taken as Foundation's too.
const swiftTestsMessageDepth = 32

// swiftTestsReads is the input lines of what the Swift tests read of swift_tests_read_paths.Policy, at listing's
// revision of root's repository:
//
//   - each file under swift_tests_read_paths.Policy, outside swift_tests_read_paths.Messages, whose name doesn't end
//     `.go`, by its object: the word lists and vocabularies the Swift tests compare byte for byte, and no Swift test
//     reads Go there;
//   - each entry directly in swift_tests_read_paths.Messages whose name ends `.json`, as RuleMessagesTests lists them,
//     by its object, but a file swiftTestsMessageReachesNoSwiftRule proves names no Swift rule.
//
// A symbolic link or a submodule at swift_tests_read_paths.Messages, under swift_tests_read_paths.Policy or at any
// directory above the messages refuses a key, since its object doesn't hold what a test reading through it reads, and
// the check runs.
func swiftTestsReads(root string, listing *treeListing) ([]string, error) {
	for directory := swift_tests_read_paths.Messages; directory != "."; directory = path.Dir(directory) {
		if mode := listing.modes[directory]; mode == git_tree.ModeSymbolicLink || mode == git_tree.ModeGitlink {
			return nil, fmt.Errorf("%s is recorded as mode %s, whose object doesn't hold what a Swift test "+
				"reading through it reads", directory, mode)
		}
	}
	messages := map[string]string{}
	inputs := []string{}
	for entryPath, object := range listing.objects {
		if !strings.HasPrefix(entryPath, swift_tests_read_paths.Policy+"/") {
			continue
		}
		mode := listing.modes[entryPath]
		if mode == git_tree.ModeSymbolicLink || mode == git_tree.ModeGitlink {
			return nil, fmt.Errorf("%s is recorded as mode %s, whose object doesn't hold what a Swift test reading "+
				"through it reads", entryPath, mode)
		}
		name, inMessages := strings.CutPrefix(entryPath, swift_tests_read_paths.Messages+"/")
		switch {
		case inMessages:
			if !strings.Contains(name, "/") && strings.HasSuffix(name, ".json") {
				messages[entryPath] = object
			}
		case mode != git_tree.ModeTree && !strings.HasSuffix(entryPath, ".go"):
			inputs = append(inputs, entryPath+" "+object)
		}
	}
	blobs := []string{}
	for entryPath, object := range messages {
		if listing.modes[entryPath] != git_tree.ModeTree {
			blobs = append(blobs, object)
		}
	}
	contents, readError := listing.readObjects(root, blobs)
	if readError != nil {
		return nil, readError
	}
	for entryPath, object := range messages {
		if listing.modes[entryPath] != git_tree.ModeTree && swiftTestsMessageReachesNoSwiftRule(contents[object]) {
			continue
		}
		inputs = append(inputs, entryPath+" "+object)
	}
	slices.Sort(inputs)
	return inputs, nil
}

// swiftTestsMessageReachesNoSwiftRule reports whether a messages file, contents, provably holds no rule
// RuleMessagesTests reads: that test parses every file with Foundation and takes one whose `rules` names a Swift rule,
// and a file it can't parse fails it. So a file is proved only when no string in it can spell `Swift`, the bytes
// holding neither the word nor a `\u` escape that could spell it, and Go's parse is one Foundation agrees with: UTF-8,
// one object at the top, no number, no key twice in an object, and nesting no deeper than swiftTestsMessageDepth, so
// none of the places the two parsers part ways is in it. Any other file is keyed, though most name no Swift rule.
func swiftTestsMessageReachesNoSwiftRule(contents []byte) bool {
	if !utf8.Valid(contents) || bytes.Contains(contents, []byte("Swift")) || bytes.Contains(contents, []byte(`\u`)) ||
		!json.Valid(contents) {
		return false
	}
	// level is an object or array being read: an object's keys so far, and whether its next token is a key.
	type level struct {
		keys      map[string]bool
		expectKey bool
	}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.UseNumber()
	stack := []*level{}
	opened := false
	for {
		token, tokenError := decoder.Token()
		if errors.Is(tokenError, io.EOF) {
			return opened && len(stack) == 0
		}
		if tokenError != nil {
			return false
		}
		if !opened {
			if token != json.Delim('{') {
				return false
			}
			opened = true
		}
		if len(stack) > 0 && stack[len(stack)-1].expectKey {
			if key, isKey := token.(string); isKey {
				if stack[len(stack)-1].keys[key] {
					return false
				}
				stack[len(stack)-1].keys[key] = true
				stack[len(stack)-1].expectKey = false
				continue
			}
		}
		switch token {
		case json.Delim('{'):
			stack = append(stack, &level{keys: map[string]bool{}, expectKey: true})
			if len(stack) > swiftTestsMessageDepth {
				return false
			}
			continue
		case json.Delim('['):
			stack = append(stack, &level{})
			if len(stack) > swiftTestsMessageDepth {
				return false
			}
			continue
		case json.Delim('}'), json.Delim(']'):
			stack = stack[:len(stack)-1]
		}
		if _, isNumber := token.(json.Number); isNumber {
			return false
		}
		// A value ended, so an object holding it reads a key next.
		if len(stack) > 0 && stack[len(stack)-1].keys != nil {
			stack[len(stack)-1].expectKey = true
		}
	}
}
