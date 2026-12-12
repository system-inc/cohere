package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/git_tree"
)

// What the Swift tests read of the Go rules and of policy (#51pncv9), keyed by that alone rather than by the two
// directories whole: 7 of 8 landings that ran swift-tests again on Shackler changed only a Go rule's code or a message
// only TypeScript renders, about 300 s each, and no Swift test reads either. Each selection below is broader than the
// Swift test's own, so it can move the key when that test's reading didn't, and never hold it when the reading moved.

// swiftTestsRuleSources is the directory HouseRuleVerdictsTests walks for the house rules cohere-go registers, and
// swiftTestsPolicy the vocabularies and message catalog the Swift tests hold their compiled-in copies to, its messages
// under swiftTestsMessages.
const (
	swiftTestsRuleSources = "internal/typescript_language/rules"
	swiftTestsPolicy      = "policy"
	swiftTestsMessages    = swiftTestsPolicy + "/messages"
)

// swiftTestsNameMarker opens every stretch HouseRuleVerdictsTests reads a rule's name from, by its pattern
// `Name:\s+"((?:nexus|structure|base)/[a-z0-9-]+)"`.
const swiftTestsNameMarker = "Name:"

// swiftTestsMessageDepth is the deepest a messages file may nest for its parse to be taken as Foundation's too.
const swiftTestsMessageDepth = 32

// swiftTestsReads is the input lines of what the Swift tests read of swiftTestsRuleSources and swiftTestsPolicy, at
// listing's revision of root's repository:
//
//   - one line for the rule names: every stretch a name could be read from (swiftTestsNameRegions) of every file under
//     swiftTestsRuleSources, at any depth, whose name ends `.go`, by path; such a file that isn't UTF-8, or is a
//     directory, by its object, since the Swift test throws reading it. The Swift test also leaves out names ending
//     `_test.go`, but it asks that of characters, and a Unicode Prepend character just before `_test.go` joins the
//     underscore, so Swift reads a file these bytes would skip: every `.go` file is held;
//   - each file under swiftTestsPolicy, outside swiftTestsMessages, whose name doesn't end `.go`, by its object: the
//     word lists and vocabularies the Swift tests compare byte for byte, and no Swift test reads Go there;
//   - each entry directly in swiftTestsMessages whose name ends `.json`, as RuleMessagesTests lists them, by its
//     object, but a file swiftTestsMessageReachesNoSwiftRule proves names no Swift rule.
//
// A symbolic link or a submodule at either, under either or at any directory above either refuses a key, since its
// object doesn't hold what a test reading through it reads, and the check runs.
func swiftTestsReads(root string, listing *treeListing) ([]string, error) {
	for _, read := range []string{swiftTestsRuleSources, swiftTestsMessages} {
		for directory := read; directory != "."; directory = path.Dir(directory) {
			if mode := listing.modes[directory]; mode == git_tree.ModeSymbolicLink || mode == git_tree.ModeGitlink {
				return nil, fmt.Errorf("%s is recorded as mode %s, whose object doesn't hold what a Swift test "+
					"reading through it reads", directory, mode)
			}
		}
	}
	ruleSources, messages := map[string]string{}, map[string]string{}
	inputs := []string{}
	for entryPath, object := range listing.objects {
		inRules := strings.HasPrefix(entryPath, swiftTestsRuleSources+"/")
		inPolicy := strings.HasPrefix(entryPath, swiftTestsPolicy+"/")
		if !inRules && !inPolicy {
			continue
		}
		mode := listing.modes[entryPath]
		if mode == git_tree.ModeSymbolicLink || mode == git_tree.ModeGitlink {
			return nil, fmt.Errorf("%s is recorded as mode %s, whose object doesn't hold what a Swift test reading "+
				"through it reads", entryPath, mode)
		}
		name, inMessages := strings.CutPrefix(entryPath, swiftTestsMessages+"/")
		switch {
		case inRules:
			if strings.HasSuffix(entryPath, ".go") {
				ruleSources[entryPath] = object
			}
		case inMessages:
			if !strings.Contains(name, "/") && strings.HasSuffix(name, ".json") {
				messages[entryPath] = object
			}
		case mode != git_tree.ModeTree && !strings.HasSuffix(entryPath, ".go"):
			inputs = append(inputs, entryPath+" "+object)
		}
	}
	blobs := []string{}
	for _, objects := range []map[string]string{ruleSources, messages} {
		for entryPath, object := range objects {
			if listing.modes[entryPath] != git_tree.ModeTree {
				blobs = append(blobs, object)
			}
		}
	}
	contents, readError := listing.readObjects(root, blobs)
	if readError != nil {
		return nil, readError
	}
	names := sha256.New()
	for _, entryPath := range slices.Sorted(maps.Keys(ruleSources)) {
		object := ruleSources[entryPath]
		if listing.modes[entryPath] == git_tree.ModeTree || !utf8.Valid(contents[object]) {
			fmt.Fprintf(names, "%s whole %s\n", entryPath, object)
			continue
		}
		for _, region := range swiftTestsNameRegions(contents[object]) {
			fmt.Fprintf(names, "%s %q\n", entryPath, region)
		}
	}
	inputs = append(inputs, swiftTestsRuleSources+" names "+hex.EncodeToString(names.Sum(nil)))
	for entryPath, object := range messages {
		if listing.modes[entryPath] != git_tree.ModeTree && swiftTestsMessageReachesNoSwiftRule(contents[object]) {
			continue
		}
		inputs = append(inputs, entryPath+" "+object)
	}
	slices.Sort(inputs)
	return inputs, nil
}

// swiftTestsNameRegions is every stretch of contents, valid UTF-8, a rule's name could be read from by
// HouseRuleVerdictsTests' pattern, in the order the file holds them: from the start of the line holding each `Name:`
// through the end of the line holding the first printable ASCII character after it, or to the file's end when none
// follows. The region opens at its line's start since Swift matches characters, not bytes: a Unicode Prepend character
// just before `Name:` joins its `N`, and Swift's pattern no longer matches there, though the bytes from `Name:` on
// are the same. The pattern's `\s+`
// is Swift's, which takes any Unicode whitespace and a newline with it, so a name may sit lines below its `Name:`; but
// no character Swift counts as whitespace holds a printable ASCII byte, so the quote that opens a name is the first
// such byte after `Name:`, and the name and its closing quote, holding no newline, end on that line. Swift compares
// characters by canonical equivalence, and no other character is canonically one of `Name:`'s, so every match opens
// on these bytes.
func swiftTestsNameRegions(contents []byte) []string {
	regions := []string{}
	for start := 0; ; {
		found := bytes.Index(contents[start:], []byte(swiftTestsNameMarker))
		if found < 0 {
			return regions
		}
		opening := start + found
		lineStart := bytes.LastIndexByte(contents[:opening], '\n') + 1
		after, end := opening+len(swiftTestsNameMarker), len(contents)
		if printable := bytes.IndexFunc(contents[after:], func(character rune) bool {
			return character > ' ' && character <= '~'
		}); printable >= 0 {
			if newline := bytes.IndexByte(contents[after+printable:], '\n'); newline >= 0 {
				end = after + printable + newline
			}
		}
		regions = append(regions, string(contents[lineStart:end]))
		start = opening + 1
	}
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
