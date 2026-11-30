//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repositoryReader is keyedReader declaring that its test reads the repository.
func repositoryReader() wholeTreeReader {
	reader := keyedReader
	reader.readsRepository = "a fixture whose census reads the index and the exclude file"
	return reader
}

// worktreeOf adds a detached worktree of the repository at root, as the integrate job lays its tree, with a git that
// reads no one's settings, and returns the worktree's root.
func worktreeOf(test *testing.T, root string) string {
	test.Helper()
	worktree := filepath.Join(resolvedTemporary(test), "laid")
	command := exec.Command("git", "worktree", "add", "-q", "--detach", worktree)
	command.Dir = root
	command.Env = append(append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"),
		gitWithoutMaintenance...)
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
	gitDirectory := filepath.Join(root, ".git", "worktrees", "laid")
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
		repository, repositoryError := readWholeTreeRepository(layout.root)
		if repositoryError != nil {
			test.Fatalf("%s: %v", layout.name, repositoryError)
		}
		refusals := func(reader wholeTreeReader, outside wholeTreeOutside, read string) []string {
			return wholeTreeReadsOutside(layout.root, layout.listing, reader, outside, []string{testLogHeader, read})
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
// info/exclude (#tbhxvrw): an exclude written moves its key, and so does a config whose extensions.objectFormat turns
// to sha256, while a config that gains a remote and a worktree setting, which gitignore never reads, leaves it where
// it was. A reader that reads none is keyed without them, and one that reads the repository with none read gets no
// key.
func TestAReaderThatReadsTheRepositoryIsKeyedByItsObjectFormatAndExclude(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	key := func(reader wholeTreeReader) string {
		test.Helper()
		repository, repositoryError := readWholeTreeRepository(root)
		if repositoryError != nil {
			test.Fatal(repositoryError)
		}
		key, _, keyError := wholeTreeKey(listing, reader, func(string) string { return "v" }, "b", "r", nil, nil, nil,
			repository, nil)
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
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
	writeFixtureFile(test, filepath.Join(root, ".git", "config"), string(configuration)+
		"[extensions]\n\tobjectFormat = sha256\n")
	if key(repositoryReader()) == excluded {
		test.Error("an object format turned to sha256 left the key of a reader that reads the repository where it was")
	}
	if key(keyedReader) != nothingBase {
		test.Error("the repository moved the key of a reader that reads none")
	}
	if key, _, keyError := wholeTreeKey(listing, repositoryReader(), func(string) string { return "v" }, "b", "r", nil,
		nil, nil, nil, nil); keyError == nil {
		test.Errorf("a reader that reads the repository with none read keyed %s", key)
	}
}
