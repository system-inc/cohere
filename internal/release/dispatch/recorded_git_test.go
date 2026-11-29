package dispatch

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The launcher asks git four things beside the `HEAD` it reads from files: a commit's tree (`git archive`), the
// compiler commit a commit pins (`git ls-tree`), an object a commit names (`git rev-parse <commit>:<path>`), and
// whether the working tree is modified (`git status`). A test answers them from a recording instead of starting git:
// this test binary, reached through a link named git (recordedGitDirectory), plays git (playRecordedGit) from what
// the test wrote into the repository's `.git` (writeRecordedRepository). Every answer is printed in the shape git
// 2.54.0 printed it on this Mac, recorded on 2026-11-25 by making each fixture once with git, as each fixture's
// comment says.

// recordedGitFile is where a repository's recording sits, inside its `.git`.
const recordedGitFile = "recorded-git.json"

// recordedRepository is what git answers about one repository.
type recordedRepository struct {
	// Commits are the repository's commits by their full object name.
	Commits map[string]recordedCommit `json:"commits"`

	// Status is what `git status --porcelain=v1` prints for the working tree, as the test states it: an empty
	// string is a clean tree.
	Status string `json:"status"`
}

// recordedCommit is one commit's tree.
type recordedCommit struct {
	// Files are the tree's files by slash path, and their contents.
	Files map[string]string `json:"files"`

	// Gitlinks are the submodule commits the tree pins, by path, the way the superproject pins its compiler at
	// TypeScript.
	Gitlinks map[string]string `json:"gitlinks"`

	// Objects are the other object names `rev-parse <commit>:<path>` answers, by path.
	Objects map[string]string `json:"objects"`
}

// writeRecordedRepository records what git answers about repository, whose `.git` directory the test has laid out.
func writeRecordedRepository(test *testing.T, repository string, recorded recordedRepository) {
	test.Helper()
	contents, marshalError := json.Marshal(recorded)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	writeFile(test, filepath.Join(repository, ".git", recordedGitFile), string(contents))
}

// readRecordedRepository reads what git answers about repository.
func readRecordedRepository(repository string) (recordedRepository, error) {
	contents, readError := os.ReadFile(filepath.Join(repository, ".git", recordedGitFile))
	if readError != nil {
		return recordedRepository{}, readError
	}
	recorded := recordedRepository{}
	if unmarshalError := json.Unmarshal(contents, &recorded); unmarshalError != nil {
		return recordedRepository{}, unmarshalError
	}
	return recorded, nil
}

// updateRecordedRepository changes what git answers about repository.
func updateRecordedRepository(test *testing.T, repository string, change func(recorded *recordedRepository)) {
	test.Helper()
	recorded, readError := readRecordedRepository(repository)
	if readError != nil {
		test.Fatal(readError)
	}
	change(&recorded)
	writeRecordedRepository(test, repository, recorded)
}

// recordedGitDirectory is a directory holding one file, git, a link to this test binary, which plays git from the
// recordings when it is run by that name. Put first on a PATH, it is the git every child on that PATH runs.
func recordedGitDirectory(test *testing.T) string {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	directory := test.TempDir()
	if symlinkError := os.Symlink(executable, filepath.Join(directory, "git"+executableSuffix)); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	return directory
}

// useRecordedGit puts the recorded git first on this process's PATH, for a test that asks git in process.
func useRecordedGit(test *testing.T) {
	test.Helper()
	test.Setenv("PATH", recordedGitDirectory(test)+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// playsRecordedGit reports whether this test binary was run as git.
func playsRecordedGit() bool {
	return strings.TrimSuffix(filepath.Base(os.Args[0]), executableSuffix) == "git"
}

// playRecordedGit answers one git command from the recording in the repository `-C` names, returning what git would
// print. What it has no recording for it refuses by name, so a launcher that starts asking git something new fails
// here rather than reading an answer nobody recorded.
func playRecordedGit(arguments []string) (string, error) {
	if len(arguments) < 2 || arguments[0] != "-C" {
		return "", fmt.Errorf("asked %q without -C, so no recording is named", arguments)
	}
	repository := arguments[1]
	asked := slices.DeleteFunc(slices.Clone(arguments[2:]), func(argument string) bool {
		return argument == "--no-optional-locks"
	})
	recorded, readError := readRecordedRepository(repository)
	if readError != nil {
		return "", fmt.Errorf("%s holds no recording: %w", repository, readError)
	}
	if len(asked) == 0 {
		return "", errors.New("asked nothing")
	}

	// commitOf resolves `HEAD` from the layout's files, and takes any other name as a full object name.
	commitOf := func(name string) (recordedCommit, string, bool) {
		resolved := name
		if name == "HEAD" {
			head, readHeadError := readHead(repository)
			if readHeadError != nil {
				return recordedCommit{}, "", false
			}
			resolved = head
		}
		commit, known := recorded.Commits[resolved]
		return commit, resolved, known
	}

	switch command := asked[0]; {
	case command == "ls-tree" && len(asked) == 3:
		commit, _, known := commitOf(asked[1])
		if !known {
			return "", fmt.Errorf("ls-tree of %s, a commit not recorded", asked[1])
		}
		gitlink, pinned := commit.Gitlinks[asked[2]]
		if !pinned {
			return "", fmt.Errorf("ls-tree of %s in %s, a path that is no recorded gitlink", asked[2], asked[1])
		}
		return "160000 commit " + gitlink + "\t" + asked[2] + "\n", nil
	case command == "rev-parse" && len(asked) >= 2:
		answers := ""
		for _, specification := range asked[1:] {
			name, path, isPath := strings.Cut(specification, ":")
			commit, _, known := commitOf(name)
			object, named := commit.Objects[path]
			if gitlink, pinned := commit.Gitlinks[path]; pinned {
				object, named = gitlink, true
			}
			if !isPath || !known || !named {
				return "", fmt.Errorf("rev-parse of %s, an object not recorded", specification)
			}
			answers += object + "\n"
		}
		return answers, nil
	case command == "archive" && (len(asked) == 3 || len(asked) == 4) && asked[1] == "--format=tar":
		commit, name, known := commitOf(asked[2])
		if !known {
			return "", fmt.Errorf("archive of %s, a commit not recorded", asked[2])
		}
		subdirectory := ""
		if len(asked) == 4 {
			subdirectory = asked[3]
		}
		var archive bytes.Buffer
		if archiveError := writeRecordedArchive(&archive, name, commit, subdirectory); archiveError != nil {
			return "", fmt.Errorf("writing the archive of %s: %w", name, archiveError)
		}
		return archive.String(), nil
	case command == "status" && slices.Equal(
		asked[1:min(len(asked), 4)],
		[]string{"--porcelain=v1", "--untracked-files=normal", "--ignore-submodules=all"},
	):
		pathspecs := []string{}
		if len(asked) > 4 {
			if asked[4] != "--" {
				return "", fmt.Errorf("status with %q, which is not a pathspec list", asked[4:])
			}
			pathspecs = asked[5:]
		}
		status := ""
		for line := range strings.SplitSeq(recorded.Status, "\n") {
			// `XY path`, two columns of state, a space, and the path.
			if len(line) > 3 && (len(pathspecs) == 0 || slices.ContainsFunc(pathspecs, func(pathspec string) bool {
				return line[3:] == pathspec || strings.HasPrefix(line[3:], pathspec+"/")
			})) {
				status += line + "\n"
			}
		}
		return status, nil
	}
	return "", fmt.Errorf("no recording answers %q", asked)
}

// writeRecordedArchive writes a commit's tree, or one subdirectory of it, as `git archive --format=tar` does: a pax
// header naming the commit, then each directory before what it holds, in path order, files at mode 0664.
func writeRecordedArchive(stream io.Writer, name string, commit recordedCommit, subdirectory string) error {
	archive := tar.NewWriter(stream)
	modified := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	if headerError := archive.WriteHeader(&tar.Header{
		Typeflag:   tar.TypeXGlobalHeader,
		Name:       "pax_global_header",
		PAXRecords: map[string]string{"comment": name},
	}); headerError != nil {
		return headerError
	}
	entries := map[string]bool{}
	for path := range commit.Files {
		if subdirectory != "" && !strings.HasPrefix(path, subdirectory+"/") {
			continue
		}
		entries[path] = false
		for directory := filepath.ToSlash(filepath.Dir(path)); directory != "."; directory = filepath.ToSlash(
			filepath.Dir(directory),
		) {
			entries[directory+"/"] = true
		}
	}
	// A gitlink is an empty directory in an archive of its superproject.
	for gitlink := range commit.Gitlinks {
		if subdirectory == "" {
			entries[gitlink+"/"] = true
		}
	}
	for _, path := range slices.Sorted(maps.Keys(entries)) {
		header := &tar.Header{Name: path, ModTime: modified, Uname: "root", Gname: "root"}
		if entries[path] {
			header.Typeflag, header.Mode = tar.TypeDir, 0o775
		} else {
			header.Typeflag, header.Mode, header.Size = tar.TypeReg, 0o664, int64(len(commit.Files[path]))
		}
		if headerError := archive.WriteHeader(header); headerError != nil {
			return headerError
		}
		if !entries[path] {
			if _, writeError := io.WriteString(archive, commit.Files[path]); writeError != nil {
				return writeError
			}
		}
	}
	return archive.Close()
}
