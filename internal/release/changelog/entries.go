package changelog

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// EntryDirectory is where what changed in cohere is written down, a file for each change, relative to the module root:
// `2026-12/24-9en2kz6.md` is the change task 9en2kz6 made on December 24, 2026. Each is a file of its own so that two
// changes made at once never touch the same one, and so that nothing grows with each change (#9en2kz6, #narmj8r).
const EntryDirectory = "documentation/changelog"

// entryName is an entry's path under EntryDirectory: its month, its day and its task.
var entryName = regexp.MustCompile(`^(\d{4}-\d{2})/(\d{2})-[0-9a-z]{6,8}\.md$`)

// taskNamed is a task as an entry names it, `(#9en2kz6)`.
var taskNamed = regexp.MustCompile(`#([0-9a-z]{6,8})\b`)

// startsLine is a line of Markdown that begins something of its own, so it never joins the one before it.
var startsLine = regexp.MustCompile("^\\s*([-*+] |\\d+[.)] |#+ |>|\\||```)")

// headingLine is a Markdown heading, which ends with its line.
var headingLine = regexp.MustCompile(`^#+ `)

// sectionHeading is a heading that would end the release's section an entry is listed in.
var sectionHeading = regexp.MustCompile(`(?m)^##? `)

// EntryPath is where an entry written on a day goes, relative to the module root, for the first task its text names.
func EntryPath(day time.Time, text string) string {
	task := "<task>"
	if named := taskNamed.FindStringSubmatch(text); named != nil {
		task = named[1]
	}
	return path.Join(EntryDirectory, day.Format("2006-01"), day.Format("02")+"-"+task+".md")
}

// RequireEntries refuses a module whose entries can't all be listed in a release's notes: a file in EntryDirectory
// whose name isn't an entry's, or which holds nothing or a heading of its own, and a module with no entry at all, which
// is another folder read by mistake.
func RequireEntries(moduleDirectory string) error {
	root := filepath.Join(moduleDirectory, filepath.FromSlash(EntryDirectory))
	found := 0
	walkError := filepath.WalkDir(root, func(file string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		relative, relativeError := filepath.Rel(root, file)
		if relativeError != nil {
			return relativeError
		}
		contents, readError := os.ReadFile(file)
		if readError != nil {
			return readError
		}
		found++
		return requireEntry(filepath.ToSlash(relative), contents)
	})
	if walkError != nil {
		return fmt.Errorf("reading the changelog's entries: %w", walkError)
	}
	if found == 0 {
		return fmt.Errorf("%s holds no entry", root)
	}
	return nil
}

// requireEntry refuses a file that isn't an entry, by its name under EntryDirectory and what it holds.
func requireEntry(name string, contents []byte) error {
	match := entryName.FindStringSubmatch(name)
	if match == nil {
		return fmt.Errorf(
			"%s isn't named for its day and its task, as 2026-12/24-9en2kz6.md is",
			path.Join(EntryDirectory, name),
		)
	}
	if _, parseError := time.Parse("2006-01-02", match[1]+"-"+match[2]); parseError != nil {
		return fmt.Errorf("%s names no day: %w", path.Join(EntryDirectory, name), parseError)
	}
	if len(bytes.TrimSpace(contents)) == 0 {
		return fmt.Errorf("%s is empty", path.Join(EntryDirectory, name))
	}
	if sectionHeading.Match(contents) {
		return fmt.Errorf("%s has a heading of its own, which would end the release it is listed in; an entry is "+
			"paragraphs", path.Join(EntryDirectory, name))
	}
	return nil
}

// EntriesBetween is what changed in cohere between two commits of the repository at moduleDirectory: the text of every
// entry the later one holds and the earlier doesn't, in the order of their days. An entry whose words were changed
// since is the earlier release's, and isn't listed again. An earlier commit that holds no entry at all is from before
// they were files, so which are new can't be told from it, and none is given.
func EntriesBetween(moduleDirectory string, from string, to string) ([]string, error) {
	before, beforeError := entriesAt(moduleDirectory, from)
	if beforeError != nil || len(before) == 0 {
		return nil, beforeError
	}
	known := map[string]bool{}
	for _, name := range before {
		known[name] = true
	}
	after, afterError := entriesAt(moduleDirectory, to)
	if afterError != nil {
		return nil, afterError
	}
	entries := []string{}
	for _, name := range after {
		if known[name] {
			continue
		}
		contents, gitError := git(moduleDirectory, "show", to+":"+name)
		if gitError != nil {
			return nil, gitError
		}
		entries = append(entries, joinWrapped(strings.TrimSpace(string(contents))))
	}
	return entries, nil
}

// joinWrapped makes each paragraph and list item of an entry one line. An entry is wrapped for the people who edit it,
// and GitHub breaks a line wherever a release's notes do.
func joinWrapped(entry string) string {
	joined := []string{}
	fenced, continues := false, false
	for _, line := range strings.Split(entry, "\n") {
		fence := strings.HasPrefix(strings.TrimSpace(line), "```")
		if continues && !fenced && strings.TrimSpace(line) != "" && !startsLine.MatchString(line) {
			joined[len(joined)-1] += " " + strings.TrimSpace(line)
			continue
		}
		joined = append(joined, line)
		if fence {
			fenced = !fenced
		}
		continues = strings.TrimSpace(line) != "" && !fence && !headingLine.MatchString(line)
	}
	return strings.Join(joined, "\n")
}

// entriesAt is the path of every entry a commit holds, in git's order, which is that of their days.
func entriesAt(moduleDirectory string, reference string) ([]string, error) {
	listing, gitError := git(moduleDirectory, "ls-tree", "-r", "--name-only", reference, "--", EntryDirectory)
	if gitError != nil {
		return nil, gitError
	}
	return strings.Fields(string(listing)), nil
}
