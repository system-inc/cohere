// Package typescript_submodule says where a cohere tree holds its compiler, the TypeScript submodule (System, Inc.'s
// fork of typescript-go). This tree holds it at Path, and older commits hold it at TypeScript. Every pull request is
// judged by main's code, so code that checks out or reads the compiler at a commit or a checkout other than this tree's
// own reads the path from that commit's or checkout's own `.gitmodules` (PathAt, InDirectory), which names the
// submodule at whichever path it holds it, and never names Path itself.
//
// The compiler's entry is the one whose url names the TypeScript repository, whatever the entry is named and wherever
// its path is. Every `.gitmodules` cohere has committed names it so: microsoft/TypeScript.git, then kirkouimet's fork,
// then system-inc's, over https or ssh.
//
// Every `.gitmodules` is read by git's own config reader, never by a parser of ours: the file comes from the commit
// under judgment, a pull request's merge among them, and a reader that disagreed with git on one line (a continued
// line, two sections of one name, the old `[submodule.name]` form) would check out the compiler at a path git, and
// every check that asks git, never saw.
package typescript_submodule

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Path is where this tree holds the compiler, relative to the repository's root, slash-separated. A tree with no
// `.gitmodules` at all is read at it too (PathAt, InDirectory): such a tree pins no submodule, so it holds no compiler
// there or anywhere, and a reader that looks finds none, as it did before the path was read.
const Path = "libraries/typescript_go"

// Repository is the name the compiler's repository goes by, the last element of its url.
const Repository = "TypeScript"

// Submodule is the compiler's entry in a `.gitmodules`: the path a tree holds it at and the url it is cloned from.
type Submodule struct {
	Path string
	Url  string
}

// In finds the compiler's entry in a `.gitmodules`' contents, read by git (`git config --file - --list`): the one
// section whose url names Repository, bare or ending in `.git`, over any scheme. It refuses contents git can't read,
// contents with no such section or with two, since a tree read at the wrong one builds against a compiler nobody
// pinned, a section that says its path or its url twice, and a path that is no plain path inside the tree.
func In(gitmodules string) (Submodule, error) {
	listing, listError := gitOutput(strings.NewReader(gitmodules), "config", "--file", "-", "-z", "--list")
	if listError != nil {
		return Submodule{}, fmt.Errorf("git can't read the .gitmodules: %w", listError)
	}
	return fromListing(listing)
}

// InDirectory is the path the checkout or snapshot at directory holds the compiler at, read from its own `.gitmodules`
// file by git (`git config --file`), which reads that file and no other configuration. A directory with no
// `.gitmodules` holds it at Path, as Path says. One that is no regular file is refused: git follows a link there, so a
// snapshot of a commit could have the path read from a file outside it.
func InDirectory(directory string) (string, error) {
	file := filepath.Join(directory, ".gitmodules")
	information, statError := os.Lstat(file)
	if errors.Is(statError, fs.ErrNotExist) {
		return Path, nil
	}
	if statError != nil {
		return "", fmt.Errorf("reading %s: %w", file, statError)
	}
	if !information.Mode().IsRegular() {
		return "", fmt.Errorf("%s is no regular file (%s), so the path it names isn't read", file,
			information.Mode().Type())
	}
	listing, listError := gitOutput(nil, "config", "--file", file, "-z", "--list")
	if listError != nil {
		return "", fmt.Errorf("git can't read %s: %w", file, listError)
	}
	submodule, readError := fromListing(listing)
	if readError != nil {
		return "", fmt.Errorf("%s: %w", directory, readError)
	}
	return submodule.Path, nil
}

// SubmoduleAt is the compiler's entry in commit's own `.gitmodules` in repository, read by git (`git config --blob`).
// A commit with no `.gitmodules` has none, which it refuses.
func SubmoduleAt(repository string, commit string) (Submodule, error) {
	listing, listError := gitOutput(nil, "-C", repository, "config", "--blob", commit+":.gitmodules", "-z",
		"--list")
	if listError != nil {
		return Submodule{}, fmt.Errorf("git can't read %s's .gitmodules at %s: %w", repository, commit, listError)
	}
	submodule, readError := fromListing(listing)
	if readError != nil {
		return Submodule{}, fmt.Errorf("%s at %s: %w", repository, commit, readError)
	}
	return submodule, nil
}

// PathAt is the path commit's tree holds the compiler at, read from that commit's own `.gitmodules` in repository
// (SubmoduleAt). A commit with no `.gitmodules` holds it at Path, as Path says.
func PathAt(repository string, commit string) (string, error) {
	held, heldError := HoldsGitmodules(repository, commit)
	if heldError != nil {
		return "", heldError
	}
	if !held {
		return Path, nil
	}
	submodule, readError := SubmoduleAt(repository, commit)
	if readError != nil {
		return "", readError
	}
	return submodule.Path, nil
}

// HoldsGitmodules reports whether commit's tree in repository holds a `.gitmodules` at its root, of any kind.
func HoldsGitmodules(repository string, commit string) (bool, error) {
	listing, listError := gitOutput(nil, "-C", repository, "ls-tree", commit, "--", ".gitmodules")
	if listError != nil {
		return false, fmt.Errorf("reading whether %s holds a .gitmodules at %s: %w", repository, commit, listError)
	}
	return strings.TrimSpace(listing) != "", nil
}

// gitOutput runs git with arguments, handed input on its standard input when it isn't nil, and returns what it
// printed, git's own words carried into the error.
func gitOutput(input io.Reader, arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	command.Stdin = input
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, runError := command.Output()
	if runError != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(arguments, " "), runError,
			strings.TrimSpace(standardError.String()))
	}
	return string(output), nil
}

// section is one submodule's settings as git listed them: each path and url it said, in order, so a key said twice
// is seen twice.
type section struct {
	paths []string
	urls  []string
}

// fromListing finds the compiler's entry in what `git config -z --list` printed of a `.gitmodules`: each setting its
// key, a newline and its value, ended by a NUL, the key `submodule.<name>.<variable>` with the name as written and
// the variable in lower case. Sections git merged, two of one name, say their keys twice, which is refused.
func fromListing(listing string) (Submodule, error) {
	sections := map[string]*section{}
	order := []string{}
	for setting := range strings.SplitSeq(listing, "\x00") {
		key, value, _ := strings.Cut(setting, "\n")
		rest, isSubmodule := strings.CutPrefix(key, "submodule.")
		dot := strings.LastIndex(rest, ".")
		if !isSubmodule || dot < 0 {
			continue
		}
		name, variable := rest[:dot], rest[dot+1:]
		if sections[name] == nil {
			sections[name] = &section{}
			order = append(order, name)
		}
		switch variable {
		case "path":
			sections[name].paths = append(sections[name].paths, value)
		case "url":
			sections[name].urls = append(sections[name].urls, value)
		}
	}
	found := []string{}
	for _, name := range order {
		for _, url := range sections[name].urls {
			if namesRepository(url) {
				found = append(found, name)
				break
			}
		}
	}
	switch {
	case len(found) == 0:
		return Submodule{}, fmt.Errorf("the .gitmodules names no submodule cloned from a %s repository", Repository)
	case len(found) > 1:
		return Submodule{}, fmt.Errorf("the .gitmodules names %d submodules cloned from a %s repository, %q and %q",
			len(found), Repository, found[0], found[1])
	}
	compiler := sections[found[0]]
	switch {
	case len(compiler.urls) > 1:
		return Submodule{}, fmt.Errorf("the .gitmodules' %s submodule %q says its url %d times", Repository,
			found[0], len(compiler.urls))
	case len(compiler.paths) > 1:
		return Submodule{}, fmt.Errorf("the .gitmodules' %s submodule %q says its path %d times", Repository,
			found[0], len(compiler.paths))
	case len(compiler.paths) == 0 || compiler.paths[0] == "":
		return Submodule{}, fmt.Errorf("the .gitmodules names the %s submodule %q with no path", Repository,
			found[0])
	}
	path := strings.TrimSuffix(compiler.paths[0], "/")
	if !plainPath(path) {
		return Submodule{}, fmt.Errorf("the .gitmodules names the %s submodule at %q, which is no plain path inside "+
			"the tree", Repository, compiler.paths[0])
	}
	return Submodule{Path: path, Url: compiler.urls[0]}, nil
}

// pathElement is what each element of the compiler's path may be: letters, digits, dots, underscores and dashes, so no
// element is a glob pattern to the clean that spares it, a space, a control character or a separator of any shell.
var pathElement = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// plainPath reports whether path, slash-separated as a `.gitmodules` writes it, names a place inside the tree that
// holds it: relative, each element pathElement's, none `.`, `..` or `.git` in any case, and none opening with a dash.
// The path comes from the commit under judgment, a pull request's merge among them, and the integrate job copies, moves
// and removes the compiler's checkout there, so a path that climbed out of the tree, or into a repository's own
// directory, would turn the copy into a write or a removal where no tree's files are.
func plainPath(path string) bool {
	if strings.HasPrefix(path, "-") || !filepath.IsLocal(filepath.FromSlash(path)) {
		return false
	}
	for element := range strings.SplitSeq(path, "/") {
		if !pathElement.MatchString(element) || element == "." || element == ".." || strings.EqualFold(element,
			".git") || strings.HasPrefix(element, "-") {
			return false
		}
	}
	return true
}

// CheckPlace refuses when the compiler's place, path beneath root, slash-separated, is reached through anything but
// real directories: each ancestor from root down that stands must be a directory and no symbolic link, and the place
// itself, when it stands, no symbolic link. A commit records a link at a path, and on a case-insensitive volume a link
// `evil` stands where a gitlink at `EVIL/X` would, so a path that is plain as text can still resolve outside the tree;
// this reads the disk, where the checkout acts. What doesn't stand yet ends the walk, since nothing beneath it can.
// That holds only while nothing makes the missing element between this check and the act it guards: a check passed
// before a checkout of the tree around the place is no proof after it, so a caller checks again once every checkout
// that could write a link on the way has ended.
func CheckPlace(root string, path string) error {
	elements := strings.Split(path, "/")
	place := root
	for index, element := range elements {
		place = filepath.Join(place, element)
		information, statError := os.Lstat(place)
		if errors.Is(statError, fs.ErrNotExist) {
			return nil
		}
		if statError != nil {
			return fmt.Errorf("reading %s on the way to the compiler at %s: %w", place, path, statError)
		}
		if information.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s, on the way to the compiler at %s, is a symbolic link, so the compiler's place "+
				"could resolve outside %s", place, path, root)
		}
		if index < len(elements)-1 && !information.IsDir() {
			return fmt.Errorf("%s, on the way to the compiler at %s, is no directory", place, path)
		}
	}
	return nil
}

// Gitlink is the commit's tree's entry at the compiler's path: the pin, empty when the tree holds nothing there.
// It refuses an entry there that is no gitlink, an ancestor of the path that is no directory, and an entry beside
// any element of the path that a volume could take for that element: on a case-insensitive volume the two are one
// place, so a link `evil` beside `EVIL/X` would put the compiler wherever the link points. An ASCII name is compared
// by strings.EqualFold, which is ASCII's whole case folding. A name that isn't plain (pathElement) is refused
// outright, whatever it spells: Apple's file system folds more than Go's simple folding does, a ligature `ﬁx`
// (U+FB01) found as `fix` and `straße` as `strasse`, so no comparison short of the volume's own is safe, and the
// tree's other entries at those levels are plain names anyway.
func Gitlink(repository string, commit string, path string) (string, error) {
	elements := strings.Split(path, "/")
	directory := commit + "^{tree}"
	for index, element := range elements {
		listing, listError := gitOutput(nil, "-C", repository, "ls-tree", "-z", directory)
		if listError != nil {
			return "", fmt.Errorf("listing %s on the way to the compiler at %s: %w", directory, path, listError)
		}
		mode, object := "", ""
		for entry := range strings.SplitSeq(listing, "\x00") {
			header, name, isEntry := strings.Cut(entry, "\t")
			fields := strings.Fields(header)
			if !isEntry || len(fields) != 3 {
				continue
			}
			if name == element {
				mode, object = fields[0], fields[2]
				continue
			}
			if !pathElement.MatchString(name) {
				return "", fmt.Errorf("the tree at %s holds %q beside %q, the compiler's path %s, a name that isn't "+
					"plain ASCII, which a volume's folding could make one place with it", strings.Join(elements[:index],
					"/")+"/", name, element, path)
			}
			if strings.EqualFold(name, element) {
				return "", fmt.Errorf("the tree at %s holds %q beside %q, the compiler's path %s, and the two are one "+
					"place on a case-insensitive volume", strings.Join(elements[:index], "/")+"/", name, element,
					path)
			}
		}
		last := index == len(elements)-1
		switch {
		case mode == "":
			return "", nil
		case !last && mode != "040000":
			return "", fmt.Errorf("%s, an ancestor of the compiler's path %s, is no directory in the tree (mode %s)",
				strings.Join(elements[:index+1], "/"), path, mode)
		case last && mode != "160000":
			return "", fmt.Errorf("the tree holds no gitlink at the compiler's path %s, but an entry of mode %s",
				path, mode)
		case last:
			return object, nil
		}
		directory = object
	}
	return "", nil
}

// namesRepository reports whether a url's last element is Repository, with or without `.git`: an https url, an ssh
// one whose path follows a colon, or a local path.
func namesRepository(url string) bool {
	trimmed := strings.TrimSuffix(strings.TrimRight(url, "/"), ".git")
	last := trimmed[strings.LastIndexAny(trimmed, "/:")+1:]
	return last == Repository
}
