package program

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A key is made only over bytes the reader could have seen: a present path whose size or time moved between
// the read and the hashing is declined, since hashing its new bytes would key findings on a stylesheet no rule
// read. And a key that is made holds until anything it covers changes, an absence included.
func TestDesignSystemKeyDeclinesAMovedFileAndHoldsUntilAChange(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	theme := filepath.Join(directory, "theme.css")
	missing := filepath.Join(directory, "missing.css")
	if writeError := os.WriteFile(theme, []byte("@theme {}\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	fileInformation, statError := os.Stat(theme)
	if statError != nil {
		test.Fatal(statError)
	}
	read := rule.FileRead{
		Path:                theme,
		Present:             true,
		Size:                fileInformation.Size(),
		ModifiedNanoseconds: fileInformation.ModTime().UnixNano(),
	}
	absent := rule.FileRead{Path: missing}

	key, made := designSystemKeyFromReads([]rule.FileRead{read, absent}, PathAnchor{})
	if !made || !key.stillHolds(PathAnchor{}) {
		test.Fatalf("a key over unmoved reads was not made, or does not hold: made %v", made)
	}

	moved := read
	moved.ModifiedNanoseconds -= int64(time.Second)
	if _, made := designSystemKeyFromReads([]rule.FileRead{moved}, PathAnchor{}); made {
		test.Error("a file whose time moved after it was read was keyed anyway")
	}
	grown := read
	grown.Size++
	if _, made := designSystemKeyFromReads([]rule.FileRead{grown}, PathAnchor{}); made {
		test.Error("a file whose size moved after it was read was keyed anyway")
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
// the design system read through a link into the project's own node_modules: pnpm links each package there, by a
// relative link, and where it leads was hashed as a whole path, which in a copy leads into the copy. It still names a
// link retargeted in the copy as a change.
func TestDesignSystemKeyHoldsInACopyReadThroughItsOwnLink(test *testing.T) {
	test.Parallel()
	makeTree := func(root string) {
		test.Helper()
		store := filepath.Join(root, "node_modules", ".pnpm", "theme@1.0.0", "node_modules", "theme")
		if makeError := os.MkdirAll(store, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		theme := filepath.Join(store, "theme.css")
		if writeError := os.WriteFile(theme, []byte("@theme {}\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		if linkError := os.Symlink(".pnpm/theme@1.0.0/node_modules/theme",
			filepath.Join(root, "node_modules", "theme")); linkError != nil {
			test.Skipf("this file system cannot make symbolic links: %v", linkError)
		}
	}
	original := filepath.Join(test.TempDir(), "lane")
	copied := filepath.Join(test.TempDir(), "extract", "deeper", "tree")
	makeTree(original)
	makeTree(copied)

	link := filepath.Join(original, "node_modules", "theme")
	information, statError := os.Stat(link)
	if statError != nil {
		test.Fatal(statError)
	}
	read := rule.FileRead{Path: link, Present: true, Size: information.Size(),
		ModifiedNanoseconds: information.ModTime().UnixNano()}
	key, made := designSystemKeyFromReads([]rule.FileRead{read}, NewPathAnchor(original))
	if !made {
		test.Fatal("a key over an unmoved link was not made")
	}
	if !key.stillHolds(NewPathAnchor(copied)) {
		test.Fatal("a key recorded through the project's own link does not hold in a copy of the project")
	}

	other := filepath.Join(copied, "node_modules", ".pnpm", "theme@2.0.0", "node_modules", "theme")
	if makeError := os.MkdirAll(other, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(filepath.Join(other, "theme.css"), []byte("@theme {}\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if removeError := os.Remove(filepath.Join(copied, "node_modules", "theme")); removeError != nil {
		test.Fatal(removeError)
	}
	if linkError := os.Symlink(".pnpm/theme@2.0.0/node_modules/theme",
		filepath.Join(copied, "node_modules", "theme")); linkError != nil {
		test.Fatal(linkError)
	}
	if key.stillHolds(NewPathAnchor(copied)) {
		test.Error("a key holds in a copy whose link now leads to another package, with the same listing")
	}
}

// A key recorded through a link that leads outside the project holds in a copy at another depth, whose link leads to
// the same place: a target outside the root is named by its whole path, never by its steps from the root, which a
// copy deeper or shallower than the original would count differently (#cqzwpnc).
func TestDesignSystemKeyHoldsInACopyReadThroughALinkOutsideTheRoot(test *testing.T) {
	test.Parallel()
	store := filepath.Join(test.TempDir(), "store", "theme")
	if makeError := os.MkdirAll(store, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(filepath.Join(store, "theme.css"), []byte("@theme {}\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	linkInto := func(root string) string {
		test.Helper()
		if makeError := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		link := filepath.Join(root, "node_modules", "theme")
		if linkError := os.Symlink(store, link); linkError != nil {
			test.Skipf("this file system cannot make symbolic links: %v", linkError)
		}
		return link
	}
	original := filepath.Join(test.TempDir(), "lane")
	copied := filepath.Join(test.TempDir(), "extract", "deeper", "tree")
	link := linkInto(original)
	linkInto(copied)

	information, statError := os.Stat(link)
	if statError != nil {
		test.Fatal(statError)
	}
	read := rule.FileRead{Path: link, Present: true, Size: information.Size(),
		ModifiedNanoseconds: information.ModTime().UnixNano()}
	key, made := designSystemKeyFromReads([]rule.FileRead{read}, NewPathAnchor(original))
	if !made {
		test.Fatal("a key over an unmoved link was not made")
	}
	if !key.stillHolds(NewPathAnchor(copied)) {
		test.Error("a key recorded through a link outside the project does not hold in a copy at another depth")
	}
}
