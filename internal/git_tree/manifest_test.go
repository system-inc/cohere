package git_tree_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/git_tree"
)

// The golden record is a small project written for these tests: a README, a guide under documents/, an
// executable check.sh, a link to the README, and a library at vendor/library, itself a repository holding a
// README and source/answer.ts. Both are committed by t <t@example.invalid> at a pinned date, so their ids are
// the same everywhere. The gitlink is recorded by update-index rather than `submodule add`, whose .gitmodules
// would hold the fixture's temporary path. TestTheGoldenRecordIsGitsOwnOutput requires these be the bytes git
// printed for it, recorded under testdata/golden.
const (
	goldenHead   = "612c1058dc022abdaf740b159bbbe5a8e7a9fa67"
	goldenCommit = "tree 8283c4109c07b86c7cdcc6efd4abc03b7c0dd854\n" +
		"author t <t@example.invalid> 1700000000 +0000\n" +
		"committer t <t@example.invalid> 1700000000 +0000\n" +
		"\n" +
		"a project\n"
	goldenFiles = "100644 blob 0a32ee6f8b4a0645ef041701a3c2bee25a82e77e\tREADME.md\x00" +
		"100755 blob df77405256db978e4ea1e786bb97ed364ef1e76e\tcheck.sh\x00" +
		"100644 blob 758a16d8104b02652cbedd7753fa015557789465\tdocuments/guide.md\x00" +
		"120000 blob 42061c01a1c70097d1e4579f29a5adf40abdec95\treadme\x00" +
		"160000 commit 621044985749b117963d856653783e21930b05db\tvendor/library\x00"
	goldenSubmoduleHead   = "621044985749b117963d856653783e21930b05db"
	goldenSubmoduleCommit = "tree a03fda418a0915b35cbc616da4b07b8794bdb589\n" +
		"author t <t@example.invalid> 1700000000 +0000\n" +
		"committer t <t@example.invalid> 1700000000 +0000\n" +
		"\n" +
		"a library\n"
	goldenSubmoduleFiles = "100644 blob 4aed12305086f1d7dd30007b6f4a38a4003d72c8\tREADME.md\x00" +
		"100644 blob eab39ce89ca4e5ad3014211ebd8a6934a857c93e\tsource/answer.ts\x00"
)

// goldenRecord is one repository's record in the golden manifest: its path in the source and its
// three parts.
type goldenRecord struct {
	repository          string
	head, commit, files string
}

var goldenRecords = []goldenRecord{
	{"", goldenHead, goldenCommit, goldenFiles},
	{"vendor/library", goldenSubmoduleHead, goldenSubmoduleCommit, goldenSubmoduleFiles},
}

// The golden record reads back bound, and Record writes it under the manifest's names and in its order: the
// head, the commit and the files under .tracked, then the library's under .tracked/vendor/library, the head
// with rev-parse's newline.
func TestTheGoldenRecordReadsAndWritesByteForByte(test *testing.T) {
	test.Parallel()
	var written []git_tree.ManifestFile
	for _, record := range goldenRecords {
		manifest, entries, parseError := git_tree.ParseManifest(
			[]byte(record.head+"\n"),
			[]byte(record.commit),
			[]byte(record.files),
		)
		if parseError != nil {
			test.Fatalf("%q: %v", record.repository, parseError)
		}
		if manifest.Head != record.head || len(entries) != strings.Count(record.files, "\x00") {
			test.Errorf("%q: read as %s with %d entries", record.repository, manifest.Head, len(entries))
		}
		written = append(written, manifest.Record(record.repository)...)
	}
	want := []git_tree.ManifestFile{
		{Name: ".tracked/HEAD", Content: []byte(goldenHead + "\n")},
		{Name: ".tracked/commit", Content: []byte(goldenCommit)},
		{Name: ".tracked/files", Content: []byte(goldenFiles)},
		{Name: ".tracked/vendor/library/HEAD", Content: []byte(goldenSubmoduleHead + "\n")},
		{Name: ".tracked/vendor/library/commit", Content: []byte(goldenSubmoduleCommit)},
		{Name: ".tracked/vendor/library/files", Content: []byte(goldenSubmoduleFiles)},
	}
	if !slices.EqualFunc(written, want, func(left, right git_tree.ManifestFile) bool {
		return left.Name == right.Name && bytes.Equal(left.Content, right.Content)
	}) {
		test.Errorf("the record written is %q, not %q", written, want)
	}
	entries, parseError := git_tree.ParseTreeListing([]byte(goldenFiles))
	if parseError != nil {
		test.Fatal(parseError)
	}
	if entries[4].Mode != git_tree.ModeGitlink || entries[4].Object != goldenSubmoduleHead ||
		entries[4].Path != "vendor/library" {
		test.Errorf("the gitlink reads as %+v", entries[4])
	}
}

// The golden record is git's own output: the bytes git printed for rev-parse, cat-file commit and
// ls-tree -r -z --full-tree in the project's two repositories, recorded once under testdata/golden.
func TestTheGoldenRecordIsGitsOwnOutput(test *testing.T) {
	test.Parallel()
	for index, repository := range []string{"project", "library"} {
		for _, answer := range []struct {
			command, name, want string
		}{
			{"rev-parse HEAD", "rev-parse-head", goldenRecords[index].head + "\n"},
			{"cat-file commit HEAD", "cat-file-commit-head", goldenRecords[index].commit},
			{"ls-tree -r -z --full-tree HEAD", "ls-tree-r-z-full-tree-head", goldenRecords[index].files},
		} {
			if got := string(recorded(test, "golden/"+repository+"/"+answer.name)); got != answer.want {
				test.Errorf("git %s in %s printed %q, and the golden record holds %q",
					answer.command, repository, got, answer.want)
			}
		}
	}
}

// A record whose parts aren't one commit's is refused: the head without its newline or with more, a
// commit object edited, a listing of another commit, a listing cut short.
func TestARecordThatIsntOneCommitsIsRefused(test *testing.T) {
	test.Parallel()
	for name, record := range map[string]goldenRecord{
		"the head without its newline": {"", goldenHead, goldenCommit, goldenFiles},
		"the head with a second line":  {"", goldenHead + "\n\n", goldenCommit, goldenFiles},
		"a commit object edited": {
			"",
			goldenHead + "\n",
			strings.Replace(goldenCommit, "a project\n", "a projects\n", 1),
			goldenFiles,
		},
		"another commit's listing": {"", goldenHead + "\n", goldenCommit, goldenSubmoduleFiles},
		"a listing cut short":      {"", goldenHead + "\n", goldenCommit, strings.TrimSuffix(goldenFiles, "\x00")},
	} {
		if _, _, parseError := git_tree.ParseManifest(
			[]byte(record.head),
			[]byte(record.commit),
			[]byte(record.files),
		); parseError == nil {
			test.Errorf("%s: read", name)
		}
	}
	_, _, parseError := git_tree.ParseManifest(
		[]byte(goldenHead+"\n"),
		[]byte(goldenCommit),
		[]byte(goldenSubmoduleFiles),
	)
	if !errors.Is(parseError, git_tree.ErrorTreeNotListed) {
		test.Errorf("another commit's listing: %v", parseError)
	}
}

// A submodule can't have a record at a path through one of a record's file names, in any case.
func TestManifestCollisionFoldsCase(test *testing.T) {
	test.Parallel()
	for _, repository := range []string{"files", "deep/HEAD", "Commit", "head/x"} {
		if _, _, collides := git_tree.ManifestCollision(repository); !collides {
			test.Errorf("a submodule at %s has a record", repository)
		}
	}
	if part, taken, collides := git_tree.ManifestCollision("cohere/TypeScript"); collides {
		test.Errorf("cohere/TypeScript collides with %s at %s", taken, part)
	}
}
