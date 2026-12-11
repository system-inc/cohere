//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/steward-go/source/gotest"
)

// repositoryReader is keyedReader declaring that its test reads the repository.
func repositoryReader() whole_tree_readers.Reader {
	reader := keyedReader
	reader.ReadsRepository = "a fixture whose census reads the index and the exclude file"
	return reader
}

// worktreeOf adds a detached worktree of the repository at root, as the integrate job copies its tree, with a git that
// reads no one's settings, and returns the worktree's root.
func worktreeOf(test *testing.T, root string) string {
	test.Helper()
	worktree := filepath.Join(resolvedTemporary(test), "copied")
	command := exec.Command("git", "worktree", "add", "-q", "--detach", worktree)
	command.Dir = root
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if output, addError := command.CombinedOutput(); addError != nil {
		test.Fatalf("git worktree add: %v\n%s", addError, output)
	}
	return worktree
}

// A reader that reads the repository may read exactly what gitignore reads there (#tbhxvrw), in a clone's `.git`
// directory and in a worktree's, whose `.git` is a file naming a git directory outside the tree: the marker by stat,
// a worktree's `gitdir:` file by open and its git directory by stat, commondir, the index, the config and
// info/exclude. Every other read of the repository is refused, `HEAD`, a ref, the objects and a listing of a git
// directory among them, and a reader that doesn't declare the repository may read none of it.
func TestARepositoryIsReadOnlyAsGitignoreReadsIt(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	worktree := worktreeOf(test, root)
	worktreeListing, listError := readTreeListing(worktree, "HEAD")
	if listError != nil {
		test.Fatal(listError)
	}
	gitDirectory := filepath.Join(root, ".git", "worktrees", "copied")
	for _, layout := range []struct {
		name    string
		root    string
		listing *treeListing
		vouched []string
		refused []string
	}{
		{
			name: "a clone", root: root, listing: listing,
			vouched: []string{"stat ../../.git", "open ../../.git/index", "open ../../.git/config",
				"stat ../../.git/info/exclude", "open ../../.git/info/exclude", "open ../../.git/commondir"},
			refused: []string{"open ../../.git/HEAD", "open ../../.git", "stat ../../.git/refs/heads/main",
				"open ../../.git/objects", "open ../../.git/packed-refs"},
		},
		{
			name: "a worktree", root: worktree, listing: worktreeListing,
			vouched: []string{
				"stat ../../.git",
				"open ../../.git",
				"stat " + gitDirectory,
				"open " + filepath.Join(gitDirectory, "commondir"),
				"open " + filepath.Join(gitDirectory, "index"),
				"open " + filepath.Join(root, ".git", "config"),
				"stat " + filepath.Join(root, ".git", "info", "exclude"),
				"open " + filepath.Join(root, ".git", "info", "exclude"),
			},
			refused: []string{"open " + filepath.Join(gitDirectory, "HEAD"), "open " + filepath.Join(root, ".git",
				"HEAD"), "open " + filepath.Join(root, ".git", "refs", "heads", "main"), "open " + gitDirectory,
				"stat " + filepath.Join(root, ".git", "objects")},
		},
	} {
		repository, repositoryError := readWholeTreeRepository(layout.root, layout.listing)
		if repositoryError != nil {
			test.Fatalf("%s: %v", layout.name, repositoryError)
		}
		refusals := func(reader whole_tree_readers.Reader, outside wholeTreeOutside, read string) []string {
			return wholeTreeReadsOutside(layout.root, layout.listing, reader, outside,
				[]string{gotest.LogHeaderLine, read})
		}
		reading := wholeTreeOutside{repository: repository}
		for _, read := range layout.vouched {
			if refused := refusals(repositoryReader(), reading, read); len(refused) > 0 {
				test.Errorf("%s: a reader that reads the repository was refused %q", layout.name, refused)
			}
			// A clone's commondir is an absence, which any reader may find; every file there is the repository's.
			_, value, _ := strings.Cut(read, " ")
			_, statError := os.Lstat(absoluteFrom(filepath.Join(layout.root, "internal", "reader"), value))
			if refused := refusals(keyedReader, wholeTreeOutside{}, read); statError == nil && len(refused) == 0 {
				test.Errorf("%s: a reader that doesn't read the repository was let %s", layout.name, read)
			}
		}
		for _, read := range layout.refused {
			refused := refusals(repositoryReader(), reading, read)
			if len(refused) == 0 || !strings.Contains(refused[0], "gitignore never makes") {
				test.Errorf("%s: %s was read as %q, want it refused as no read gitignore makes", layout.name, read,
					refused)
			}
		}
	}
}

// A reader that reads the repository is keyed by the object format its config names and the content of its
// info/exclude (#tbhxvrw): an exclude written moves its key, and so does an object format of sha256, while a config
// that gains a remote and a worktree setting, which gitignore never reads, leaves it where it was. The sha256 format is
// set on the repository read rather than in its config, since a sha1 index under a sha256 config is one gitignore
// can't read, which gives no repository at all (TestARepositoryWhoseIndexGitignoreCantReadWholeGetsNoKey); reading the
// format from the config is gitignore's own test's. A reader that reads none is keyed without them, and one that
// reads the repository with none read gets no key.
func TestAReaderThatReadsTheRepositoryIsKeyedByItsObjectFormatAndExclude(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	read := func() *wholeTreeRepository {
		test.Helper()
		repository, repositoryError := readWholeTreeRepository(root, listing)
		if repositoryError != nil {
			test.Fatal(repositoryError)
		}
		return repository
	}
	keyWith := func(reader whole_tree_readers.Reader, repository *wholeTreeRepository) string {
		test.Helper()
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r", nil, nil,
			nil, repository, nil, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	key := func(reader whole_tree_readers.Reader) string {
		test.Helper()
		return keyWith(reader, read())
	}
	base, nothingBase := key(repositoryReader()), key(keyedReader)
	writeFixtureFile(test, filepath.Join(root, ".git", "info", "exclude"), "*.local\n")
	excluded := key(repositoryReader())
	if excluded == base {
		test.Error("an exclude written left the key of a reader that reads the repository where it was")
	}
	configuration, readError := os.ReadFile(filepath.Join(root, ".git", "config"))
	if readError != nil {
		test.Fatal(readError)
	}
	writeFixtureFile(test, filepath.Join(root, ".git", "config"), string(configuration)+
		"[remote \"origin\"]\n\turl = /elsewhere/mirror.git\n[extensions]\n\tworktreeConfig = true\n")
	if key(repositoryReader()) != excluded {
		test.Error("a remote and a worktree setting, which gitignore never reads, moved the key of a reader that " +
			"reads the repository")
	}
	turned := *read()
	turned.objectFormat = "sha256"
	if keyWith(repositoryReader(), &turned) == excluded {
		test.Error("an object format turned to sha256 left the key of a reader that reads the repository where it was")
	}
	if key(keyedReader) != nothingBase {
		test.Error("the repository moved the key of a reader that reads none")
	}
	if key, _, keyError := wholeTreeKey(root, listing, repositoryReader(), func(string) string { return "v" }, "b",
		"r", nil, nil, nil, nil, nil, "26B131"); keyError == nil {
		test.Errorf("a reader that reads the repository with none read keyed %s", key)
	}
}

// A repository whose index gitignore can't read whole, or whose index tracks other paths than the tree's `HEAD`,
// gives no repository, saying why, so a reader that reads it gets no key (#tbhxvrw): a split index, which gitignore
// would pass over for the ignore files alone, a path added to the index and not committed, and one taken out of it.
func TestARepositoryWhoseIndexGitignoreCantReadWholeGetsNoKey(test *testing.T) {
	test.Parallel()
	git := func(root string, arguments ...string) {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir = root
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if output, runError := command.CombinedOutput(); runError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, runError, output)
		}
	}
	for _, row := range []struct {
		name   string
		change func(root string)
		want   func(error) bool
	}{
		{"a split index", func(root string) {
			git(root, "-c", "core.splitIndex=true", "update-index", "--split-index")
		}, func(readError error) bool { return errors.Is(readError, gitignore.ErrorSplitIndex) }},
		{"a path added and not committed", func(root string) {
			writeFixtureFile(test, filepath.Join(root, "added.go"), "package top\n")
			git(root, "add", "added.go")
		}, func(readError error) bool {
			return readError != nil && strings.Contains(readError.Error(), "added.go is tracked and not in the tree")
		}},
		{"a path taken out of the index", func(root string) {
			git(root, "rm", "-q", "--cached", "top.go")
		}, func(readError error) bool {
			return readError != nil && strings.Contains(readError.Error(), "top.go is in the tree and not tracked")
		}},
	} {
		root, listing := committedTree(test, keyedTree)
		if _, readError := readWholeTreeRepository(root, listing); readError != nil {
			test.Fatalf("%s: before the change the repository didn't read: %v", row.name, readError)
		}
		row.change(root)
		repository, readError := readWholeTreeRepository(root, listing)
		if repository != nil || !row.want(readError) {
			test.Errorf("%s: the repository read as %+v (%v), want none, saying why", row.name, repository, readError)
		}
	}
}
