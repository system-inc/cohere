//go:build unix

package main

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/swift_tests_read_paths"
)

// swiftTestsRulePattern is HouseRuleVerdictsTests' pattern in Go's syntax, its `\s` Swift's: every character of
// Unicode's White_Space, where Go's `\s` takes ASCII's alone.
var swiftTestsRulePattern = regexp.MustCompile(`Name:[\t\n\v\f\r \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}` +
	`\x{2029}\x{202f}\x{205f}\x{3000}]+"((?:nexus|structure|base)/[a-z0-9-]+)"`)

// swiftTestsNamesFiles are rule sources whose names HouseRuleVerdictsTests reads, one a way its pattern and file
// filter take: a space, a tab, many spaces, the name lines below its `Name:`, a Windows line end, Unicode whitespace,
// a directory deep down, a testdata directory, a hidden file, and a test file whose name Swift reads as not ending
// `_test.go`, since a Prepend character before it joins its underscore.
var swiftTestsNamesFiles = map[string]string{
	"internal/typescript_language/rules/nexus/alpha.go": "package nexus\n\nvar Alpha = Rule{\n\tName: " +
		"\"nexus/alpha\",\n}\n\nfunc alpha() int { return 1 }\n",
	"internal/typescript_language/rules/structure/tabbed.go":         "Rule{Name:\t\"structure/tabbed\"}\n",
	"internal/typescript_language/rules/base/spaced.go":              "Rule{Name:    \"base/spaced\"}\n",
	"internal/typescript_language/rules/base/below.go":               "Rule{\n\tName:\n\n\t\t\"base/below\",\n}\n",
	"internal/typescript_language/rules/base/windows.go":             "Rule{\r\n\tName:\r\n\t\"base/windows\",\r\n}\r\n",
	"internal/typescript_language/rules/base/wide.go":                "Rule{Name:\u00a0\u2028\u3000\"base/wide\"}\n",
	"internal/typescript_language/rules/nexus/deep/deeper/nested.go": "Rule{Name: \"nexus/nested\"}\n",
	"internal/typescript_language/rules/base/testdata/sample.go":     "Rule{Name: \"base/sample\"}\n",
	"internal/typescript_language/rules/.hidden.go":                  "Rule{Name: \"nexus/hidden\"}\n",
	"internal/typescript_language/rules/base/prepend\u0600_test.go":  "Rule{Name: \"base/prepend\"}\n",
}

// The stretches a rule's name is read from hold every match of HouseRuleVerdictsTests' own pattern, in every way it
// matches, so a key over them moves whenever that test's reading does: each match lies inside a region.
func TestTheSwiftTestsNameRegionsHoldEveryMatchOfTheirPattern(test *testing.T) {
	test.Parallel()
	matched := 0
	for file, contents := range swiftTestsNamesFiles {
		regions := swiftTestsNameRegions([]byte(contents))
		for _, match := range swiftTestsRulePattern.FindAllString(contents, -1) {
			matched++
			if !slices.ContainsFunc(regions, func(region string) bool { return strings.Contains(region, match) }) {
				test.Errorf("%s: the match %q lies in no region of %q", file, match, regions)
			}
		}
	}
	// A pattern that matched nothing would hold every region to nothing.
	if matched != len(swiftTestsNamesFiles) {
		test.Errorf("the pattern matched %d names in %d files, want one a file", matched, len(swiftTestsNamesFiles))
	}
}

// swiftTestsReadsTree is a tree with every kind of file the Swift tests' key reads of the rules and of policy, and
// beside them the kinds it leaves out: a rule's test and its documentation, policy's Go, a message only TypeScript
// renders, and a messages file below the directory RuleMessagesTests lists.
var swiftTestsReadsTree = func() map[string]string {
	tree := maps.Clone(swiftTestsNamesFiles)
	maps.Copy(tree, map[string]string{
		"internal/typescript_language/rules/nexus/alpha_test.go": "Rule{Name: \"nexus/fixture\"}\n",
		"internal/typescript_language/rules/nexus/alpha.md":      "# alpha\n",
		"policy/Words.txt":                  "alpha\n",
		"policy/words.go":                   "package policy\n",
		"policy/messages/swift.json":        `{"rules": {"Swift": "s", "TypeScript": "nexus/s"}, "messages": {}}`,
		"policy/messages/escaped.json":      `{"rules": {"\u0053wift": "e"}, "messages": {}}`,
		"policy/messages/typescript.json":   `{"rules": {"TypeScript": "nexus/t"}, "messages": {"a": {"text": "A."}}}`,
		"policy/messages/nested/swift.json": `{"rules": {"Swift": "n"}}`,
		"README.md":                         "# fixture\n",
	})
	return tree
}()

// The Swift tests' key moves with every name HouseRuleVerdictsTests reads and every policy file the Swift tests
// compare, and holds for what they never read (#51pncv9): a rule's code beside its name, its tests and documentation,
// policy's Go, and a message no Swift rule renders. A messages file the key can't prove is TypeScript's alone is
// keyed: one that fails to parse, or holds a number, a key twice, an escape or the word Swift.
func TestTheSwiftTestsKeyMovesWithWhatTheyReadOfTheRulesAndPolicy(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, swiftTestsReadsTree)
	base, baseError := swiftTestsReads(root, listing)
	if baseError != nil {
		test.Fatal(baseError)
	}
	typescript := "policy/messages/typescript.json"
	// row is an edit of one file of the tree, and whether the key moves with it.
	type row struct {
		name  string
		path  string
		edit  func(string) string
		moves bool
	}
	rows := []row{
		{"a rule's code beside its name", "internal/typescript_language/rules/nexus/alpha.go",
			func(was string) string { return strings.Replace(was, "return 1", "return 2", 1) }, false},
		{"a Prepend character before a name, which Swift then doesn't match",
			"internal/typescript_language/rules/nexus/alpha.go",
			func(was string) string { return strings.Replace(was, "\tName:", "\t\u0600Name:", 1) }, true},
		{"a name in a rule's test, held since Swift reads some",
			"internal/typescript_language/rules/nexus/alpha_test.go",
			func(was string) string { return strings.Replace(was, "fixture", "renamed", 1) }, true},
		{"a rule's documentation", "internal/typescript_language/rules/nexus/alpha.md",
			func(was string) string { return was + "more\n" }, false},
		{"a rule source added with no name", "internal/typescript_language/rules/nexus/helper.go",
			func(string) string { return "package nexus\n\nfunc helper() {}\n" }, false},
		{"policy's Go", "policy/words.go", func(was string) string { return was + "// more\n" }, false},
		{"a message only TypeScript renders", typescript,
			func(was string) string { return strings.Replace(was, "A.", "B.", 1) }, false},
		{"a messages file below the listed directory", "policy/messages/nested/swift.json",
			func(was string) string { return strings.Replace(was, `"n"`, `"m"`, 1) }, false},
		{"something outside both", "README.md", func(was string) string { return was + "more\n" }, false},
		{"a rule source added with a name", "internal/typescript_language/rules/nexus/added.go",
			func(string) string { return "Rule{Name: \"nexus/added\"}\n" }, true},
		{"a vocabulary", "policy/Words.txt", func(was string) string { return was + "beta\n" }, true},
		{"a policy file added", "policy/Shouting.json", func(string) string { return "[]\n" }, true},
		{"a Swift rule's message", "policy/messages/swift.json",
			func(was string) string { return strings.Replace(was, `"s"`, `"t"`, 1) }, true},
		{"a Swift rule spelled by an escape", "policy/messages/escaped.json",
			func(was string) string { return strings.Replace(was, `"e"`, `"f"`, 1) }, true},
		{"a message that no longer parses", typescript, func(was string) string { return was + "," }, true},
		{"a message holding a number", typescript,
			func(was string) string { return strings.Replace(was, `"A."`, `1e400`, 1) }, true},
		{"a message with a key twice", typescript,
			func(was string) string { return strings.Replace(was, `"messages"`, `"rules": {}, "messages"`, 1) }, true},
		{"a message with an escape", typescript,
			func(was string) string { return strings.Replace(was, `"A."`, `"\u00c0."`, 1) }, true},
		{"a message naming Swift", typescript,
			func(was string) string { return strings.Replace(was, `"A."`, `"Swift."`, 1) }, true},
		{"a message that is an array", typescript, func(was string) string { return "[" + was + "]" }, true},
	}
	for file, contents := range swiftTestsNamesFiles {
		match := swiftTestsRulePattern.FindStringSubmatch(contents)
		if match == nil {
			test.Fatalf("%s holds no name the Swift tests' pattern reads", file)
		}
		rows = append(rows, row{"the name in " + file, file, func(was string) string {
			return strings.Replace(was, match[1], match[1]+"-renamed", 1)
		}, true})
	}
	for _, each := range rows {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			tree := maps.Clone(swiftTestsReadsTree)
			tree[each.path] = each.edit(tree[each.path])
			if tree[each.path] == swiftTestsReadsTree[each.path] {
				test.Fatalf("the edit left %s as it was", each.path)
			}
			editedRoot, edited := committedTree(test, tree)
			reads, readsError := swiftTestsReads(editedRoot, edited)
			if readsError != nil {
				test.Fatal(readsError)
			}
			if moved := !slices.Equal(reads, base); moved != each.moves {
				test.Errorf("the key moved %t, want %t:\nwas %q\nnow %q", moved, each.moves, base, reads)
			}
		})
	}
}

// A symbolic link or a submodule at the rules, policy's messages or any directory above either gives no key, since
// the listing holds no entry below it to read, and the Swift tests run.
func TestTheSwiftTestsKeyRefusesALinkAtOrAboveWhatTheyRead(test *testing.T) {
	test.Parallel()
	for _, directory := range []string{swift_tests_read_paths.RuleSources, "internal", swift_tests_read_paths.Messages,
		swift_tests_read_paths.Policy} {
		for _, kind := range []string{"link", "submodule"} {
			test.Run(kind+" at "+directory, func(test *testing.T) {
				test.Parallel()
				tree := maps.Clone(swiftTestsReadsTree)
				maps.DeleteFunc(tree, func(file, _ string) bool { return strings.HasPrefix(file, directory+"/") })
				// A file beside it keeps its parent directory, where a link's target is read from.
				if parent := path.Dir(directory); parent != "." {
					tree[parent+"/kept.txt"] = "kept\n"
				}
				var gitlinks map[string]string
				var links map[string]string
				if kind == "link" {
					// Read from the link's own directory, the tree's README.
					above := strings.Repeat("../", strings.Count(directory, "/"))
					links = map[string]string{directory: above + "README.md"}
				} else {
					gitlinks = map[string]string{directory: strings.Repeat("a", 40)}
				}
				root, listing := committedTreeWith(test, tree, nil, gitlinks, links)
				if _, readsError := swiftTestsReads(root, listing); readsError == nil ||
					!strings.Contains(readsError.Error(), directory+" is recorded") {
					test.Errorf("a %s at %s keyed, or refused not naming it: %v", kind, directory, readsError)
				}
			})
		}
	}
}

// The Swift tests' key itself moves with a name they read and with their toolchain, and holds for a rule's code: what
// swiftTestsReads gives reaches the key.
func TestTheSwiftTestsKeyMovesWithANameTheyRead(test *testing.T) {
	test.Parallel()
	tree := maps.Clone(swiftTestsReadsTree)
	tree[swiftTestsManifest] = "// swift-tools-version:6.0\n"
	// Each path the tests read whole is there, since a path the tree lacks is keyed by the directory above it.
	for _, read := range swift_tests_read_paths.Files {
		tree[read+"/sample.txt"] = "sample\n"
	}
	// key is the key of tree with toolchain, its inputs beside it for a failure to show.
	type key struct {
		key    string
		inputs []string
	}
	keyOf := func(tree map[string]string, toolchain string) key {
		test.Helper()
		root, _ := committedTree(test, tree)
		keyed, inputs, keyError := swiftTestsKeyWith(root, func() string { return toolchain })
		if keyError != nil || keyed == "" {
			test.Fatalf("no key: %q, %v", keyed, keyError)
		}
		return key{keyed, inputs}
	}
	base := keyOf(tree, "swift 6.2")
	alpha := "internal/typescript_language/rules/nexus/alpha.go"
	renamed, recoded := maps.Clone(tree), maps.Clone(tree)
	renamed[alpha] = strings.Replace(tree[alpha], "nexus/alpha", "nexus/beta", 1)
	recoded[alpha] = strings.Replace(tree[alpha], "return 1", "return 2", 1)
	if keyOf(renamed, "swift 6.2").key == base.key {
		test.Error("a renamed rule left the Swift tests' key where it was")
	}
	if recodedKey := keyOf(recoded, "swift 6.2"); recodedKey.key != base.key {
		test.Errorf("a rule's code beside its name moved the Swift tests' key:\nwas %q\nnow %q", base.inputs,
			recodedKey.inputs)
	}
	if keyOf(tree, "swift 6.3").key == base.key {
		test.Error("another toolchain left the Swift tests' key where it was")
	}
}

// A symbolic link under the rules or policy gives no key, since its object is its target's name and not what a test
// reading through it reads, and the Swift tests run.
func TestTheSwiftTestsKeyRefusesALinkUnderWhatTheyRead(test *testing.T) {
	test.Parallel()
	// Each link's target is read from the link's own directory, the tree's README either way.
	for link, target := range map[string]string{
		"internal/typescript_language/rules/nexus/linked.go": "../../../../README.md",
		"policy/Linked.txt": "../README.md",
	} {
		test.Run(link, func(test *testing.T) {
			test.Parallel()
			root, listing := committedTreeWith(test, swiftTestsReadsTree, nil, nil, map[string]string{link: target})
			if _, readsError := swiftTestsReads(root, listing); readsError == nil ||
				!strings.Contains(readsError.Error(), link) {
				test.Errorf("a link at %s keyed, or refused not naming it: %v", link, readsError)
			}
		})
	}
}
