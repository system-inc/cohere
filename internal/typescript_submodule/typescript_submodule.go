// Package typescript_submodule says where a cohere tree holds its compiler, the TypeScript submodule (System, Inc.'s
// fork of typescript-go). This tree holds it at Path. The submodule is to move under libraries/typescript, and every
// pull request is judged by main's code, so code that lays or reads the compiler at a commit or a checkout other than
// this tree's own reads the path from that commit's or checkout's own `.gitmodules` (PathAt, InDirectory), which names
// the submodule at whichever path it holds it, and never names Path itself.
//
// The compiler's entry is the one whose url names the TypeScript repository, whatever the entry is named and wherever
// its path is. Every `.gitmodules` cohere has committed names it so: microsoft/TypeScript.git, then kirkouimet's fork,
// then system-inc's, over https or ssh.
package typescript_submodule

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Path is where this tree holds the compiler, relative to the repository's root, slash-separated. A tree with no
// `.gitmodules` at all is read at it too (PathAt, InDirectory): such a tree pins no submodule, so it holds no compiler
// there or anywhere, and a reader that looks finds none, as it did before the path was read.
const Path = "TypeScript"

// Repository is the name the compiler's repository goes by, the last element of its url.
const Repository = "TypeScript"

// Submodule is the compiler's entry in a `.gitmodules`: the path a tree holds it at and the url it is cloned from.
type Submodule struct {
	Path string
	Url  string
}

// In finds the compiler's entry in a `.gitmodules`' contents: the one section whose url names Repository, bare or
// ending in `.git`, over any scheme. It refuses contents with no such section, or with two, since a tree read at the
// wrong one builds against a compiler nobody pinned, and a section naming no path.
func In(gitmodules string) (Submodule, error) {
	var found []Submodule
	for _, entry := range parseGitmodules(gitmodules) {
		if namesRepository(entry.Url) {
			found = append(found, entry)
		}
	}
	switch {
	case len(found) == 0:
		return Submodule{}, fmt.Errorf("the .gitmodules names no submodule cloned from a %s repository", Repository)
	case len(found) > 1:
		return Submodule{}, fmt.Errorf("the .gitmodules names %d submodules cloned from a %s repository, at %s and %s",
			len(found), Repository, found[0].Path, found[1].Path)
	case found[0].Path == "":
		return Submodule{}, fmt.Errorf("the .gitmodules names the %s submodule at %s with no path", Repository,
			found[0].Url)
	case !insideTheTree(found[0].Path):
		return Submodule{}, fmt.Errorf("the .gitmodules names the %s submodule at %q, which is no path inside the tree",
			Repository, found[0].Path)
	}
	return found[0], nil
}

// insideTheTree reports whether path, slash-separated as a `.gitmodules` writes it, names a place inside the tree that
// holds it: relative, with no `.` or `..` element and no backslash. The path comes from the commit under judgment, a
// pull request's merge among them, and the integrate job lays, moves and removes the compiler's checkout there, so a
// path that climbed out of the tree would turn the lay into a write or a removal outside it.
func insideTheTree(path string) bool {
	if strings.Contains(path, "\\") || strings.HasPrefix(path, "-") || !filepath.IsLocal(filepath.FromSlash(path)) {
		return false
	}
	for element := range strings.SplitSeq(path, "/") {
		if element == "" || element == "." || element == ".." {
			return false
		}
	}
	return true
}

// InDirectory is the path the checkout or snapshot at directory holds the compiler at, read from its own `.gitmodules`
// file without running git, so a launcher that reads it on every run starts no process for it. A directory with no
// `.gitmodules` holds it at Path, as Path says.
func InDirectory(directory string) (string, error) {
	contents, readError := os.ReadFile(filepath.Join(directory, ".gitmodules"))
	if errors.Is(readError, fs.ErrNotExist) {
		return Path, nil
	}
	if readError != nil {
		return "", fmt.Errorf("reading %s's .gitmodules: %w", directory, readError)
	}
	submodule, inError := In(string(contents))
	if inError != nil {
		return "", fmt.Errorf("%s: %w", directory, inError)
	}
	return submodule.Path, nil
}

// PathAt is the path commit's tree holds the compiler at, read from that commit's own `.gitmodules` in repository
// through git. A commit with no `.gitmodules` holds it at Path, as Path says.
func PathAt(repository string, commit string) (string, error) {
	listing, listError := gitOutput(repository, "ls-tree", commit, "--", ".gitmodules")
	if listError != nil {
		return "", fmt.Errorf("reading whether %s holds a .gitmodules at %s: %w", repository, commit, listError)
	}
	if strings.TrimSpace(string(listing)) == "" {
		return Path, nil
	}
	contents, readError := gitOutput(repository, "cat-file", "blob", commit+":.gitmodules")
	if readError != nil {
		return "", fmt.Errorf("reading %s's .gitmodules at %s: %w", repository, commit, readError)
	}
	submodule, inError := In(string(contents))
	if inError != nil {
		return "", fmt.Errorf("%s at %s: %w", repository, commit, inError)
	}
	return submodule.Path, nil
}

// gitOutput runs git in repository and returns what it printed, git's own words carried into the error.
func gitOutput(repository string, arguments ...string) ([]byte, error) {
	command := exec.Command("git", append([]string{"-C", repository}, arguments...)...)
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, runError := command.Output()
	if runError != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(arguments, " "), runError,
			strings.TrimSpace(standardError.String()))
	}
	return output, nil
}

// namesRepository reports whether a url's last element is Repository, with or without `.git`: an https url, an ssh
// one whose path follows a colon, or a local path.
func namesRepository(url string) bool {
	trimmed := strings.TrimSuffix(strings.TrimRight(url, "/"), ".git")
	last := trimmed[strings.LastIndexAny(trimmed, "/:")+1:]
	return last == Repository
}

// parseGitmodules reads each `[submodule "<name>"]` section's path and url, in the file's order. Keys are matched
// without regard to case and values are decoded as git's config reader decodes them (gitConfigValue).
func parseGitmodules(contents string) []Submodule {
	var entries []Submodule
	inSubmodule := false
	for line := range strings.SplitSeq(contents, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section, _, _ := strings.Cut(strings.TrimPrefix(line, "["), "]")
			name, _, _ := strings.Cut(strings.TrimSpace(section), " ")
			inSubmodule = strings.EqualFold(name, "submodule")
			if inSubmodule {
				entries = append(entries, Submodule{})
			}
			continue
		}
		key, value, isSetting := strings.Cut(line, "=")
		if !inSubmodule || !isSetting {
			continue
		}
		entry := &entries[len(entries)-1]
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "path":
			entry.Path = strings.TrimSuffix(gitConfigValue(value), "/")
		case "url":
			entry.Url = gitConfigValue(value)
		}
	}
	return entries
}

// gitConfigValue decodes a config value as git does: double quotes group and are dropped, a backslash escapes the
// next character, a `#` or `;` outside quotes begins a comment, and whitespace outside quotes at either end is not
// the value's.
func gitConfigValue(raw string) string {
	var value strings.Builder
	quoted := false
	// kept is the value's length up to its last character inside quotes or not whitespace, where trailing
	// whitespace outside quotes is cut.
	kept := 0
	for index := 0; index < len(raw); index++ {
		character := raw[index]
		switch {
		case character == '\\' && index+1 < len(raw):
			index++
			switch raw[index] {
			case 'n':
				value.WriteByte('\n')
			case 't':
				value.WriteByte('\t')
			default:
				value.WriteByte(raw[index])
			}
			kept = value.Len()
		case character == '"':
			quoted = !quoted
		case !quoted && (character == '#' || character == ';'):
			return value.String()[:kept]
		case !quoted && (character == ' ' || character == '\t'):
			if value.Len() > 0 {
				value.WriteByte(character)
			}
		default:
			value.WriteByte(character)
			kept = value.Len()
		}
	}
	return value.String()[:kept]
}
