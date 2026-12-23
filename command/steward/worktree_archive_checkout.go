package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// One checkout in an archive (worktree_archive.go): how a worktree, or its own copy of a submodule, is read, written
// as a bundle, a patch and a tar, proven to restore, and restored. Nothing here writes in the checkout it reads.

// The files an archive holds of one checkout, each there only when the checkout has something for it. A submodule's
// are prefixed with its folder's name (archivedPrefix).
const (
	// archivedCommits is a git bundle of the checkout's commits past the one it left main at.
	archivedCommits = "commits.bundle"
	// archivedChanges is a binary patch of its tracked files' changes that aren't committed.
	archivedChanges = "changes.patch"
	// archivedUntracked is a tar of its files git doesn't track and doesn't ignore.
	archivedUntracked = "untracked.tar"
)

// archivedFile is one of an archive's files, with what it must hold to be restored from.
type archivedFile struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Sha256 string `json:"sha256"`
}

// archivedCheckout is what an archive says of one checkout: its path in the worktree, empty for the worktree itself,
// its head, the commit of main it left at, which the bundle needs and doesn't hold, and its files.
type archivedCheckout struct {
	Path  string         `json:"path,omitempty"`
	Head  string         `json:"head"`
	Left  string         `json:"left"`
	Files []archivedFile `json:"files"`
}

// checkoutReading is a checkout as it stands: its head, every tracked and untracked file on disk by its slash path as
// fileReading reads it, the untracked ones' paths, and the patch of its tracked files' changes.
type checkoutReading struct {
	head      string
	files     map[string]string
	untracked []string
	patch     []byte
}

// quietGit runs git in directory and returns its whole output, untrimmed, since a file's name may begin or end in a
// space. No git run here may write the checkout it reads: a rewritten index would make the worktree read as touched at
// every look. `GIT_OPTIONAL_LOCKS=0` keeps `git status` from it. It doesn't keep `git diff` from it, so the changes
// are read with `git diff-index`, which never writes.
func quietGit(directory string, arguments ...string) ([]byte, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, outputError := command.Output()
	if outputError != nil {
		return nil, fmt.Errorf("git %s in %s: %w: %s", strings.Join(arguments, " "), directory, outputError,
			strings.TrimSpace(standardError.String()))
	}
	return output, nil
}

// quietPaths is the paths a git command with -z listed.
func quietPaths(directory string, arguments ...string) ([]string, error) {
	output, gitError := quietGit(directory, arguments...)
	if gitError != nil {
		return nil, gitError
	}
	return strings.FieldsFunc(string(output), func(character rune) bool { return character == 0 }), nil
}

// readCheckout reads the checkout at directory as it stands. Its submodules' places are left out: each is a link, an
// empty folder or a checkout read on its own. A repository standing inside it as an untracked folder is refused, since
// git lists the folder and nothing in it.
func readCheckout(directory string) (checkoutReading, error) {
	reading := checkoutReading{files: map[string]string{}}
	head, headError := gitOutput(directory, "rev-parse", "HEAD")
	if headError != nil {
		return reading, headError
	}
	reading.head = head
	links, linksError := project.GitlinksOf(directory)
	if linksError != nil {
		return reading, linksError
	}
	submodules := map[string]bool{}
	for _, link := range links {
		submodules[link.Path] = true
	}
	tracked, trackedError := quietPaths(directory, "ls-files", "-z")
	if trackedError != nil {
		return reading, trackedError
	}
	untracked, untrackedError := untrackedFiles(directory)
	if untrackedError != nil {
		return reading, untrackedError
	}
	reading.untracked = untracked
	for _, file := range slices.Concat(tracked, untracked) {
		if submodules[file] {
			continue
		}
		read, readError := fileReading(filepath.Join(directory, filepath.FromSlash(file)))
		if readError != nil {
			return reading, readError
		}
		if read != "" {
			reading.files[file] = read
		}
	}
	patch, patchError := checkoutPatch(directory, links)
	reading.patch = patch
	return reading, patchError
}

// untrackedFiles is the paths of the files in directory git neither tracks nor ignores, refusing a repository of its
// own among them.
func untrackedFiles(directory string) ([]string, error) {
	untracked, untrackedError := quietPaths(directory, "ls-files", "--others", "--exclude-standard", "-z")
	if untrackedError != nil {
		return nil, untrackedError
	}
	for _, file := range untracked {
		if strings.HasSuffix(file, "/") {
			return nil, fmt.Errorf("it holds a repository of its own at %s, which no archive of it would hold", file)
		}
	}
	return untracked, nil
}

// checkoutPatch is the changes to directory's tracked files that aren't committed, staged or not, as a patch from its
// head, its submodules' places left out. Every option a person's configuration could turn is given.
func checkoutPatch(directory string, links []project.Gitlink) ([]byte, error) {
	arguments := []string{"diff-index", "-p", "--binary", "--full-index", "--no-renames", "--no-ext-diff",
		"--no-textconv", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "--ignore-submodules=all", "HEAD", "--"}
	if len(links) > 0 {
		arguments = append(arguments, ".")
	}
	for _, link := range links {
		arguments = append(arguments, ":(top,exclude,literal)"+link.Path)
	}
	return quietGit(directory, arguments...)
}

// fileReading is the file at path as an archive must bring it back: a link's target, or its whole mode and the sum of
// its bytes. It is empty when no file stands there, a tracked file deleted or replaced by a folder. Anything else, a
// socket or a pipe, is refused, since no archive holds one.
func fileReading(path string) (string, error) {
	information, statError := os.Lstat(path)
	if errors.Is(statError, fs.ErrNotExist) || errors.Is(statError, syscall.ENOTDIR) {
		return "", nil
	}
	if statError != nil {
		return "", statError
	}
	switch {
	case information.IsDir():
		return "", nil
	case information.Mode()&fs.ModeSymlink != 0:
		target, readLinkError := os.Readlink(path)
		return "link " + target, readLinkError
	case !information.Mode().IsRegular():
		return "", fmt.Errorf("%s is neither a file nor a link, which no archive holds", path)
	}
	sum, _, sumError := fileSum(path)
	return information.Mode().String() + " " + sum, sumError
}

// fileSum is the sha256 of the file at path, in hex, and how many bytes it holds.
func fileSum(path string) (string, int64, error) {
	file, openError := os.Open(path)
	if openError != nil {
		return "", 0, openError
	}
	// Ignored: the file is only read.
	defer file.Close()
	sum := sha256.New()
	count, copyError := io.Copy(sum, file)
	return hex.EncodeToString(sum.Sum(nil)), count, copyError
}

// readingsDiffer is why now isn't what was read before, naming the first files that differ, or nil when they are the
// same in every file's path, mode and bytes, and in their head.
func readingsDiffer(before checkoutReading, now checkoutReading) error {
	if before.head != now.head {
		return fmt.Errorf("its head is %s, not %s", shortCommit(now.head), shortCommit(before.head))
	}
	differ := []string{}
	paths := maps.Clone(before.files)
	maps.Copy(paths, now.files)
	for _, file := range slices.Sorted(maps.Keys(paths)) {
		if before.files[file] != now.files[file] {
			differ = append(differ, file)
		}
	}
	if len(differ) > 0 {
		return fmt.Errorf("%d files differ, first %s", len(differ), strings.Join(differ[:min(len(differ), 5)], ", "))
	}
	return nil
}

// archivedPrefix begins the name of each file an archive holds of the checkout at checkoutPath in the worktree: the
// submodule's folder name and a dot, or nothing for the worktree itself.
func archivedPrefix(checkoutPath string) string {
	if checkoutPath == "" {
		return ""
	}
	return path.Base(checkoutPath) + "."
}

// writeCheckout writes checkout's commits, changes and untracked files into folder, each file only when there is
// something for it, and returns what the archive says of it.
func writeCheckout(folder string, checkout standingCheckout) (archivedCheckout, error) {
	archived := archivedCheckout{Path: checkout.path, Head: checkout.reading.head, Left: checkout.left}
	written := []string{}
	place := func(name string) string {
		written = append(written, archivedPrefix(checkout.path)+name)
		return filepath.Join(folder, archivedPrefix(checkout.path)+name)
	}
	if checkout.reading.head != checkout.left {
		if _, bundleError := quietGit(checkout.directory, "bundle", "create", "--quiet", place(archivedCommits), "HEAD",
			"^"+checkout.left); bundleError != nil {
			return archived, bundleError
		}
	}
	if len(checkout.reading.patch) > 0 {
		if writeError := os.WriteFile(place(archivedChanges), checkout.reading.patch, 0o600); writeError != nil {
			return archived, writeError
		}
	}
	if len(checkout.reading.untracked) > 0 {
		if writeError := writeUntracked(place(archivedUntracked), checkout); writeError != nil {
			return archived, fmt.Errorf("writing its untracked files: %w", writeError)
		}
	}
	for _, name := range written {
		if flushError := flushToDisk(filepath.Join(folder, name)); flushError != nil {
			return archived, flushError
		}
		sum, count, sumError := fileSum(filepath.Join(folder, name))
		if sumError != nil {
			return archived, sumError
		}
		archived.Files = append(archived.Files, archivedFile{Name: name, Bytes: count, Sha256: sum})
	}
	return archived, nil
}

// flushToDisk has the disk hold what was written to path, a file or a folder, so a machine that loses its power after a
// worktree is taken out still holds the archive.
func flushToDisk(path string) error {
	file, openError := os.Open(path)
	if openError != nil {
		return openError
	}
	return errors.Join(file.Sync(), file.Close())
}

// writeUntracked writes a tar at place of the checkout's untracked files, links as links.
func writeUntracked(place string, checkout standingCheckout) error {
	file, createError := os.OpenFile(place, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if createError != nil {
		return createError
	}
	archive := tar.NewWriter(file)
	for _, name := range checkout.reading.untracked {
		if addError := addToTar(archive, filepath.Join(checkout.directory, filepath.FromSlash(name)),
			name); addError != nil {
			return errors.Join(addError, file.Close())
		}
	}
	return errors.Join(archive.Close(), file.Close())
}

// addToTar adds the file or link at path to archive under name.
func addToTar(archive *tar.Writer, path string, name string) error {
	information, statError := os.Lstat(path)
	if statError != nil {
		return statError
	}
	target := ""
	if information.Mode()&fs.ModeSymlink != 0 {
		read, readLinkError := os.Readlink(path)
		if readLinkError != nil {
			return readLinkError
		}
		target = read
	}
	header, headerError := tar.FileInfoHeader(information, target)
	if headerError != nil {
		return headerError
	}
	header.Name = name
	if writeError := archive.WriteHeader(header); writeError != nil || target != "" {
		return writeError
	}
	file, openError := os.Open(path)
	if openError != nil {
		return openError
	}
	_, copyError := io.Copy(archive, file)
	return errors.Join(copyError, file.Close())
}

// checkArchivedFiles is why folder's files aren't what archived says they are, or nil: nothing is restored from a file
// that changed since it was proven.
func checkArchivedFiles(folder string, archived archivedCheckout) error {
	for _, file := range archived.Files {
		sum, count, sumError := fileSum(filepath.Join(folder, file.Name))
		if sumError != nil {
			return sumError
		}
		if sum != file.Sha256 || count != file.Bytes {
			return fmt.Errorf("%s isn't what was archived: its sum is %s, not %s", filepath.Join(folder, file.Name),
				sum, file.Sha256)
		}
	}
	return nil
}

// archivedPlace is where folder holds the file of archived that name, archivedCommits or another, names, and whether
// it holds one.
func archivedPlace(folder string, archived archivedCheckout, name string) (string, bool) {
	whole := archivedPrefix(archived.Path) + name
	return filepath.Join(folder, whole), slices.ContainsFunc(archived.Files, func(file archivedFile) bool {
		return file.Name == whole
	})
}

// scratchGit begins every git command of a proof: no hook of a person's configuration runs in it, and no upkeep starts.
var scratchGit = []string{"-c", "core.hooksPath=/dev/null", "-c", "protocol.version=2", "-c", "gc.auto=0", "-c",
	"maintenance.auto=false"}

// proveCheckout restores archived from folder's files alone into a repository made in scratch, and returns why the
// result isn't checkout as it was read, or nil when every file came back in path, mode and bytes.
//
// The scratch repository is given only the commits the bundle says it needs, each without its history and each one of
// main's, and shares no objects with the repository the checkout belongs to. One that shared them would already hold
// every commit the bundle should, so a bundle missing some would pass, as would one that named a commit of the
// checkout's own among those it needs.
func proveCheckout(folder string, archived archivedCheckout, checkout standingCheckout, scratch string) error {
	if sumError := checkArchivedFiles(folder, archived); sumError != nil {
		return sumError
	}
	restored := filepath.Join(scratch, "restored-"+archivedPrefix(archived.Path))
	if _, initError := quietGit(scratch, append(slices.Clone(scratchGit), "init", "--quiet", "--template=",
		restored)...); initError != nil {
		return initError
	}
	needed := []string{archived.Left}
	bundle, bundled := archivedPlace(folder, archived, archivedCommits)
	if bundled {
		prerequisites, readError := bundlePrerequisites(bundle)
		if readError != nil {
			return readError
		}
		needed = prerequisites
		for _, commit := range needed {
			if _, ancestorError := gitOutput("", "--git-dir="+checkout.repository, "merge-base", "--is-ancestor",
				commit, archived.Left); ancestorError != nil {
				return fmt.Errorf("the bundle leaves out %s, which main doesn't hold: %w", shortCommit(commit),
					ancestorError)
			}
		}
	}
	fetch := append(slices.Clone(scratchGit), "fetch", "--quiet", "--no-tags", "--depth=1", checkout.repository)
	for _, commit := range needed {
		fetch = append(fetch, commit+":refs/needed/"+commit)
	}
	if _, fetchError := quietGit(restored, fetch...); fetchError != nil {
		return fetchError
	}
	if bundled {
		if _, fetchError := quietGit(restored, append(slices.Clone(scratchGit), "fetch", "--quiet", "--no-tags",
			bundle, "HEAD:refs/restored/head")...); fetchError != nil {
			return fetchError
		}
	}
	if _, resetError := quietGit(restored, append(slices.Clone(scratchGit), "reset", "--hard", "--quiet",
		"--no-recurse-submodules", archived.Head)...); resetError != nil {
		return resetError
	}
	if restoreError := restoreFiles(restored, folder, archived); restoreError != nil {
		return restoreError
	}
	now, readError := readCheckout(restored)
	if readError != nil {
		return readError
	}
	return readingsDiffer(checkout.reading, now)
}

// bundlePrerequisites is the commits the bundle at path needs a repository to hold already, the lines of its header
// that begin with a dash (gitformat-bundle).
func bundlePrerequisites(path string) ([]string, error) {
	file, openError := os.Open(path)
	if openError != nil {
		return nil, openError
	}
	// Ignored: the file is only read.
	defer file.Close()
	prerequisites := []string{}
	reader := bufio.NewReader(file)
	for {
		line, readError := reader.ReadString('\n')
		if readError != nil {
			return nil, fmt.Errorf("reading the header of the bundle %s: %w", path, readError)
		}
		if line == "\n" {
			break
		}
		if needed, isNeeded := strings.CutPrefix(line, "-"); isNeeded {
			commit, _, _ := strings.Cut(strings.TrimSpace(needed), " ")
			prerequisites = append(prerequisites, commit)
		}
	}
	if len(prerequisites) == 0 {
		return nil, fmt.Errorf("the bundle %s names no commit of main it stands on", path)
	}
	return prerequisites, nil
}

// restoreFiles puts archived's changes and untracked files from folder into directory, a clean checkout of its head. A
// file the changes add is left as one git knows is new, as it was, not staged.
func restoreFiles(directory string, folder string, archived archivedCheckout) error {
	if patch, changed := archivedPlace(folder, archived, archivedChanges); changed {
		if output, applyError := gitCombined(directory, "apply", "--binary", "--whitespace=nowarn", "--intent-to-add",
			patch); applyError != nil {
			return fmt.Errorf("applying %s in %s: %w\n%s", patch, directory, applyError, output)
		}
	}
	return restoreUntracked(directory, folder, archived, false)
}

// restoreUntracked puts archived's untracked files from folder into directory, each made new. Something already where
// one goes is refused, or, when keeping, left as it is: in a worktree that is put back it is the file itself, never
// deleted, or somebody's newer one. Every path is opened beneath directory, so none
// can write through a link that leads out of it.
func restoreUntracked(directory string, folder string, archived archivedCheckout, keeping bool) error {
	place, held := archivedPlace(folder, archived, archivedUntracked)
	if !held {
		return nil
	}
	file, openError := os.Open(place)
	if openError != nil {
		return openError
	}
	// Ignored: the file is only read.
	defer file.Close()
	root, rootError := os.OpenRoot(directory)
	if rootError != nil {
		return rootError
	}
	// Ignored: closing the folder loses nothing written beneath it.
	defer root.Close()
	reader := tar.NewReader(file)
	for {
		header, nextError := reader.Next()
		if errors.Is(nextError, io.EOF) {
			return nil
		}
		if nextError != nil {
			return fmt.Errorf("reading %s: %w", place, nextError)
		}
		if restoreError := restoreFromTar(root, header, reader, keeping); restoreError != nil {
			return fmt.Errorf("restoring %s from %s: %w", header.Name, place, restoreError)
		}
	}
}

// restoreFromTar puts the file or link header names beneath root, its bytes from contents, or, when keeping, leaves
// what already stands there.
func restoreFromTar(root *os.Root, header *tar.Header, contents io.Reader, keeping bool) error {
	name := filepath.FromSlash(header.Name)
	if folderError := root.MkdirAll(filepath.Dir(name), 0o755); folderError != nil {
		return folderError
	}
	if _, statError := root.Lstat(name); statError == nil {
		if keeping {
			return nil
		}
		return errors.New("something already stands there")
	}
	if header.Typeflag == tar.TypeSymlink {
		return root.Symlink(header.Linkname, name)
	}
	file, createError := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if createError != nil {
		return createError
	}
	_, copyError := io.Copy(file, contents)
	return errors.Join(copyError, file.Chmod(header.FileInfo().Mode().Perm()), file.Close())
}
