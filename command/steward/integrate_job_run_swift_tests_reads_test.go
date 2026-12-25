//go:build unix

package main

import (
	"errors"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/swift_tests_read_paths"
)

// swiftTestsRule is the source of a TypeScript rule of our own, its name on a `Name:` line, which the Swift tests read
// nothing of: Go's TestEveryRuleThatTakesASwiftVerdictHasOne holds the Swift verdicts to the registry (#ycqg4sc).
const swiftTestsRule = "internal/typescript_language/rules/nexus/alpha.go"

// swiftTestsReadsTree is a tree with every kind of file the Swift tests' key reads of policy, and beside them the
// kinds it leaves out: a TypeScript rule, its test and its documentation, policy's Go, a word list no Swift test
// reads, a message only TypeScript renders, and a messages file below the directory RuleMessagesTests lists.
var swiftTestsReadsTree = map[string]string{
	swiftTestsRule: "package nexus\n\nvar Alpha = Rule{\n\tName: \"nexus/alpha\",\n}\n\n" +
		"func alpha() int { return 1 }\n",
	"internal/typescript_language/rules/nexus/alpha_test.go": "Rule{Name: \"nexus/fixture\"}\n",
	"internal/typescript_language/rules/nexus/alpha.md":      "# alpha\n",
	"policy/Words.txt":                  "alpha\n",
	"policy/Verbs.txt":                  "add\n",
	"policy/words.go":                   "package policy\n",
	"policy/messages/swift.json":        `{"rules": {"Swift": "s", "TypeScript": "nexus/s"}, "messages": {}}`,
	"policy/messages/escaped.json":      `{"rules": {"\u0053wift": "e"}, "messages": {}}`,
	"policy/messages/typescript.json":   `{"rules": {"TypeScript": "nexus/t"}, "messages": {"a": {"text": "A."}}}`,
	"policy/messages/nested/swift.json": `{"rules": {"Swift": "n"}}`,
	"README.md":                         "# fixture\n",
}

// The Swift tests' key moves with every policy file the Swift tests compare, and holds for what they never read
// (#51pncv9, #ycqg4sc): a TypeScript rule's code, its name, its tests and documentation, policy's Go, a word list only
// another language's rules read, and a message no Swift rule renders. A messages file the key can't prove is
// TypeScript's alone is keyed: one that fails to parse, or holds a number, a key twice, an escape or the word Swift.
func TestTheSwiftTestsKeyMovesWithWhatTheyReadOfPolicy(test *testing.T) {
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
		{"a rule's code", swiftTestsRule,
			func(was string) string { return strings.Replace(was, "return 1", "return 2", 1) }, false},
		{"a rule's name", swiftTestsRule,
			func(was string) string { return strings.Replace(was, "nexus/alpha", "nexus/beta", 1) }, false},
		{"a name in a rule's test", "internal/typescript_language/rules/nexus/alpha_test.go",
			func(was string) string { return strings.Replace(was, "fixture", "renamed", 1) }, false},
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
			func(string) string { return "Rule{Name: \"nexus/added\"}\n" }, false},
		{"a vocabulary", "policy/Words.txt", func(was string) string { return was + "beta\n" }, true},
		{"a vocabulary they read, added", "policy/Shouting.json", func(string) string { return "[]\n" }, true},
		{"a word list only another language reads", "policy/Verbs.txt",
			func(was string) string { return was + "deduct\n" }, false},
		{"such a word list added", "policy/NotVerbs.txt", func(string) string { return "add\n" }, false},
		{"a notice added", "policy/Verbs.NOTICE", func(string) string { return "Public domain.\n" }, false},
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

// A symbolic link or a submodule at policy's messages or policy gives no key, since the listing holds no entry below
// it to read, and the Swift tests run.
func TestTheSwiftTestsKeyRefusesALinkAtOrAboveWhatTheyRead(test *testing.T) {
	test.Parallel()
	for _, directory := range []string{swift_tests_read_paths.Messages, swift_tests_read_paths.Policy} {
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

// The Swift tests' key itself holds for a TypeScript rule's change, its `Name:` line among it, since no Swift test
// reads the rules (#ycqg4sc), and moves with what they do read: their package, a path they read whole, a policy word
// list, a message naming a Swift rule, and their toolchain. What swiftTestsReads gives reaches the key.
func TestTheSwiftTestsKeyHoldsForATypeScriptRuleAndMovesWithWhatTheyRead(test *testing.T) {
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
	keyWith := func(tree map[string]string, toolchain string, xcodegen string) key {
		test.Helper()
		root, _ := committedTree(test, tree)
		keyed, inputs, keyError := swiftTestsKeyWith(root, func() string { return toolchain },
			func() (string, error) { return xcodegen, nil })
		if keyError != nil || keyed == "" {
			test.Fatalf("no key: %q, %v", keyed, keyError)
		}
		return key{keyed, inputs}
	}
	keyOf := func(tree map[string]string, toolchain string) key {
		test.Helper()
		return keyWith(tree, toolchain, "none")
	}
	base := keyOf(tree, "swift 6.2")
	// edited is tree with one file's contents replaced by edit's.
	edited := func(file string, edit func(string) string) map[string]string {
		test.Helper()
		changed := maps.Clone(tree)
		changed[file] = edit(tree[file])
		if changed[file] == tree[file] {
			test.Fatalf("the edit left %s as it was", file)
		}
		return changed
	}
	held := map[string]map[string]string{
		"a rule's name": edited(swiftTestsRule, func(was string) string {
			return strings.Replace(was, "nexus/alpha", "nexus/beta", 1)
		}),
		"a rule's code": edited(swiftTestsRule, func(was string) string {
			return strings.Replace(was, "return 1", "return 2", 1)
		}),
		"a rule added": edited("internal/typescript_language/rules/base/added.go", func(string) string {
			return "package base\n\nvar Added = Rule{Name: \"base/added\"}\n"
		}),
		"a rule's Swift verdict": edited("internal/documentation_data/SwiftPortVerdicts.json", func(string) string {
			return "[]\n"
		}),
	}
	for name, changed := range held {
		if changedKey := keyOf(changed, "swift 6.2"); changedKey.key != base.key {
			test.Errorf("%s moved the Swift tests' key:\nwas %q\nnow %q", name, base.inputs, changedKey.inputs)
		}
	}
	moved := map[string]map[string]string{
		"a Swift source": edited(swift_tests_read_paths.Package+"/Sources/Alpha/Alpha.swift", func(string) string {
			return "let alpha = 1\n"
		}),
		"a path they read whole": edited(swift_tests_read_paths.Files[0]+"/sample.txt", func(was string) string {
			return was + "more\n"
		}),
		"a policy word list": edited("policy/Words.txt", func(was string) string { return was + "beta\n" }),
		"a Swift rule's message": edited("policy/messages/swift.json", func(was string) string {
			return strings.Replace(was, `"s"`, `"t"`, 1)
		}),
	}
	for name, changed := range moved {
		if keyOf(changed, "swift 6.2").key == base.key {
			test.Errorf("%s left the Swift tests' key where it was", name)
		}
	}
	if keyOf(tree, "swift 6.3").key == base.key {
		test.Error("another toolchain left the Swift tests' key where it was")
	}
	if keyWith(tree, "swift 6.2", strings.Repeat("a", 64)).key == base.key {
		test.Error("another xcodegen left the Swift tests' key where it was")
	}
	root, _ := committedTree(test, tree)
	if keyed, _, keyError := swiftTestsKeyWith(root, func() string { return "swift 6.2" },
		func() (string, error) { return "", errors.New("a planted failure") }); keyed != "" || keyError == nil {
		test.Errorf("an xcodegen that doesn't read keyed %q (%v), want no key", keyed, keyError)
	}
}

// The key holds the xcodegen the Swift tests find by its contents (#fm9c50d): two installs of the same files at two
// places are one, and one with a preset changed beside the program, a file added or the program itself changed is
// another. An install holding a link gives no answer, since its digest can't vouch for what the link reads.
func TestTheSwiftTestsKeyHoldsXcodegenByItsContents(test *testing.T) {
	test.Parallel()
	files := map[string]string{"bin/xcodegen": "a program\n", "share/xcodegen/SettingPresets/base.yml": "A: 1\n"}
	// installed lays files out as an install at a place of its own, and is its bin directory.
	installed := func(files map[string]string) string {
		test.Helper()
		install := test.TempDir()
		for file, contents := range files {
			writeFixtureFile(test, filepath.Join(install, filepath.FromSlash(file)), contents)
		}
		return filepath.Join(install, "bin")
	}
	foundOf := func(files map[string]string) string {
		test.Helper()
		found, foundError := swiftTestsXcodegenFound(installed(files))
		if foundError != nil {
			test.Fatal(foundError)
		}
		return found
	}
	base := foundOf(files)
	if again := foundOf(files); again != base {
		test.Errorf("the same install at another place is %q, want %q", again, base)
	}
	for file, contents := range map[string]string{"bin/xcodegen": "another program\n",
		"share/xcodegen/SettingPresets/base.yml": "A: 2\n", "share/xcodegen/SettingPresets/added.yml": "B: 1\n"} {
		changed := maps.Clone(files)
		changed[file] = contents
		if foundOf(changed) == base {
			test.Errorf("%s changed, and the install reads as it did", file)
		}
	}
	linked := installed(files)
	if linkError := os.Symlink("xcodegen", filepath.Join(linked, "another")); linkError != nil {
		test.Fatal(linkError)
	}
	if found, foundError := swiftTestsXcodegenFound(linked); foundError == nil {
		test.Errorf("an install holding a link is %q, want no answer", found)
	}
}

// A symbolic link under policy gives no key, since its object is its target's name and not what a test reading
// through it reads, and the Swift tests run.
func TestTheSwiftTestsKeyRefusesALinkUnderWhatTheyRead(test *testing.T) {
	test.Parallel()
	// Each link's target is read from the link's own directory, the tree's README either way.
	for link, target := range map[string]string{
		"policy/Linked.txt":           "../README.md",
		"policy/messages/Linked.json": "../../README.md",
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
