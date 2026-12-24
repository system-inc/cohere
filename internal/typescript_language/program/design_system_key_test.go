package program

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A key is made only over what the reader was told: a path that isn't now what every answer said is declined, since
// hashing what is there would key findings on a stylesheet no rule read. And a key that is made holds until anything it
// covers changes, an absence included.
func TestDesignSystemKeyDeclinesAMovedFileAndHoldsUntilAChange(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	theme := filepath.Join(directory, "theme.css")
	missing := filepath.Join(directory, "missing.css")
	if writeError := os.WriteFile(theme, []byte("@theme {}\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	read := rule.FileRead{
		Path:   theme,
		Kinds:  rule.FileThere,
		IsRead: true,
		Text:   rule.HashReadText("@theme {}\n"),
	}
	absent := rule.FileRead{Path: missing, Kinds: rule.NothingThere | rule.DirectoryThere}

	key, made := designSystemKeyFromReads([]rule.FileRead{read, absent}, PathAnchor{})
	if !made || !key.stillHolds(PathAnchor{}) {
		test.Fatalf("a key over unmoved reads was not made, or does not hold: made %v", made)
	}

	other := read
	other.Text = rule.HashReadText("@theme[]\n\n")
	if _, made := designSystemKeyFromReads([]rule.FileRead{other}, PathAnchor{}); made {
		test.Error("a file whose reader was given another text of its size was keyed anyway")
	}
	changing := read
	changing.Kinds = 0
	if _, made := designSystemKeyFromReads([]rule.FileRead{changing}, PathAnchor{}); made {
		test.Error("a file whose readers were given two answers was keyed anyway")
	}
	refused := rule.FileRead{Path: theme, Kinds: rule.FileThere, IsRead: true}
	if _, made := designSystemKeyFromReads([]rule.FileRead{refused}, PathAnchor{}); made {
		test.Error("a file whose reader was given no text was keyed as the text it now holds")
	}
	came := rule.FileRead{Path: theme, Kinds: rule.NothingThere | rule.DirectoryThere}
	if _, made := designSystemKeyFromReads([]rule.FileRead{came}, PathAnchor{}); made {
		test.Error("a file that was missing when it was looked for was keyed as there")
	}
	found := rule.FileRead{Path: theme, Kinds: rule.FileThere}
	if _, made := designSystemKeyFromReads([]rule.FileRead{found}, PathAnchor{}); !made {
		test.Error("a file that was looked for and never read was not keyed, though it is still there")
	}
	folder := rule.FileRead{Path: directory, Kinds: rule.NothingThere | rule.DirectoryThere}
	if _, made := designSystemKeyFromReads([]rule.FileRead{folder}, PathAnchor{}); !made {
		test.Error("a folder where a file was looked for was not keyed, though the answer is still true")
	}

	if writeError := os.WriteFile(theme, []byte("@theme { --color-x: red; }\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if key.stillHolds(PathAnchor{}) {
		test.Error("the key still holds after the stylesheet it covers was edited")
	}
	if writeError := os.WriteFile(theme, []byte("@theme {}\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if !key.stillHolds(PathAnchor{}) {
		test.Error("the key does not hold once the stylesheet is back to the bytes it covers")
	}
	if writeError := os.WriteFile(missing, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if key.stillHolds(PathAnchor{}) {
		test.Error("the key still holds after a path it recorded absent was created")
	}

	var unset *DesignSystemKey
	if unset.stillHolds(PathAnchor{}) || (&DesignSystemKey{}).stillHolds(PathAnchor{}) {
		test.Error("a missing or zero key holds, which would replay findings produced under no design system")
	}
}

// Two keys join into one over both their reads, whatever order either read them in, and never when they disagree on
// what is at a path: a finding made under one of them would then be kept under bytes it never saw (#p6en9km).
func TestDesignSystemKeysJoinOnlyWhereTheyAgree(test *testing.T) {
	test.Parallel()
	read := func(path string, contents string) DesignSystemKeyRead {
		if contents == "" {
			return DesignSystemKeyRead{Path: path}
		}
		return DesignSystemKeyRead{Path: path, Present: true, Hash: sha256.Sum256([]byte(contents))}
	}
	keyOver := func(reads ...DesignSystemKeyRead) *DesignSystemKey {
		key, agrees := designSystemKeyOver(reads)
		if !agrees {
			test.Fatalf("the reads %v disagree with one another, so no key is made to join", reads)
		}
		return key
	}
	both := keyOver(read("a.css", "one"), read("b.css", "two"), read("missing.css", ""))
	for name, row := range map[string]struct {
		first, second *DesignSystemKey
		want          *DesignSystemKey
	}{
		"apart": {
			first:  keyOver(read("missing.css", ""), read("b.css", "two")),
			second: keyOver(read("a.css", "one")),
			want:   both,
		},
		"one within the other": {first: keyOver(read("b.css", "two")), second: both, want: both},
		"other bytes at a path": {
			first:  keyOver(read("b.css", "three")),
			second: both,
		},
		"a path there and missing": {
			first:  keyOver(read("missing.css", "now here")),
			second: both,
		},
	} {
		joined, agrees := row.first.joinedWith(row.second)
		if agrees != (row.want != nil) || !reflect.DeepEqual(joined, row.want) {
			test.Errorf("%s: joined into %v, %t, want %v", name, joined, agrees, row.want)
		}
	}
}

// A key recorded in a project holds in a copy of it at another path, as a commit gate's extract is (#cqzwpnc), when
// the design system read through a link into the project's own node_modules, where pnpm links each package by a
// relative link. The link pointed at another package is noticed by the sheet read through it, and at one that holds
// the same sheet it isn't, since the design system was told nothing else.
func TestDesignSystemKeyHoldsInACopyReadThroughItsOwnLink(test *testing.T) {
	test.Parallel()
	addPackage := func(root string, version string, sheet string) string {
		test.Helper()
		store := filepath.Join(root, "node_modules", ".pnpm", "theme@"+version, "node_modules", "theme")
		if makeError := os.MkdirAll(store, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(filepath.Join(store, "theme.css"), []byte(sheet), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		return filepath.Join(".pnpm", "theme@"+version, "node_modules", "theme")
	}
	link := func(root string, target string) {
		test.Helper()
		path := filepath.Join(root, "node_modules", "theme")
		// Ignored: nothing is there to remove the first time.
		_ = os.Remove(path)
		if linkError := os.Symlink(target, path); linkError != nil {
			test.Skipf("this file system cannot make symbolic links: %v", linkError)
		}
	}
	const sheet = "@theme {}\n"
	original := filepath.Join(test.TempDir(), "lane")
	copied := filepath.Join(test.TempDir(), "extract", "deeper", "tree")
	for _, root := range []string{original, copied} {
		link(root, addPackage(root, "1.0.0", sheet))
	}

	folder := filepath.Join(original, "node_modules", "theme")
	key, made := designSystemKeyFromReads([]rule.FileRead{
		{Path: folder, Kinds: rule.DirectoryThere},
		{
			Path: filepath.Join(folder, "theme.css"), Kinds: rule.FileThere,
			IsRead: true, Text: rule.HashReadText(sheet),
		},
	}, NewPathAnchor(original))
	if !made {
		test.Fatal("a key over an unmoved link was not made")
	}
	if !key.stillHolds(NewPathAnchor(copied)) {
		test.Fatal("a key recorded through the project's own link does not hold in a copy of the project")
	}
	link(copied, addPackage(copied, "1.0.1", sheet))
	if !key.stillHolds(NewPathAnchor(copied)) {
		test.Error("a key no longer holds in a copy whose link leads to another package with the same sheet")
	}
	link(copied, addPackage(copied, "2.0.0", "@theme[]\n\n"))
	if key.stillHolds(NewPathAnchor(copied)) {
		test.Error("a key holds in a copy whose link now leads to a package with another sheet")
	}
}
