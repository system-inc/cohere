package main

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/git_tree"
)

// A landing is one merge commit onto main, `Land #<task>: <what landed>`, whose first parent is main and whose
// second is the branch's head (#4v9pmef). Land used to merge main into the branch and fast-forward main onto
// it, which made the branch's whole history main's first-parent line: 114 of main's last 300 first-parent
// commits were merges like "Merge main into the work being landed", main read backwards, and `--first-parent`
// walked a branch's insides, two commits that never built among them (#ry0vkmq). Now the branch's history,
// its merges of main included, stays one hop off main's line, and the line reads as one landing per unit. The
// integrate job writes the landing's whole message (landingLines), and Loom's finisher makes the commit from it.
//
// A landing's commits are held to the subject we write, `area: what changed (#task)`, up to
// subjectLimit characters, the story in the body, since those subjects are what a reader of the branch sees.

// subjectLimit is the longest subject a landing or any commit it brings may have.
const subjectLimit = 72

// landingOptions are what a landing's subject is made from beyond the commits it brings, as the integrate job is told
// them.
type landingOptions struct {
	// Task is the task the landing finishes, without its #, when the branch's subjects don't name one alone.
	Task string
	// Message says what landed, when the branch holds more than one commit or its one subject won't fit.
	Message string
}

// branchCommit is one commit a landing brings to main.
type branchCommit struct {
	Commit  string
	Subject string
	Merge   bool
}

// broughtRevisions names the commits head holds and main at mainCommit does not, as git log and git rev-list take them,
// reading the repository through git.
//
// `main..head` alone isn't enough. Git walks it by commit date and stops once what is left looks like main's, so when
// main holds a merge dated after the merges above it, one that jumped the merge queue, a head cut from that merge lists
// it and its branch as the head's own (#cnwe6m2: a pull request refused for a merge it didn't hold). So the commits
// where the two histories meet are found first and left out by name, which changes nothing else, since main holds them.
//
// Two shorter ways were tried and each is wrong somewhere: `--topo-order` cures it only where the repository has a
// commit graph, which a job's copied history may not, and `--right-only main...head` lists main's own commits when a
// shallow history is cut where the two no longer meet.
func broughtRevisions(git func(arguments ...string) (string, error), mainCommit string, head string) []string {
	// Ignored: merge-base exits 1 when the histories don't meet, and then there is nothing to leave out. A commit it
	// can't read fails the walk these are for too, which says so in git's words.
	meeting, _ := git("merge-base", "--all", mainCommit, head)
	return append([]string{head, "--not", mainCommit}, strings.Fields(meeting)...)
}

// branchCommits are the commits head holds and main does not, oldest first. Whether each is a merge is read from its
// own object's parent lines (mergeCommits), never from the parents git log prints, which stop at a shallow history's
// edge: a merge there prints fewer parents than it has, and the job history Loom copies is shallow (#tbtmxpd), so a
// merge of main read as an ordinary commit, its subject refused (J-0q4dm0t, #e94a6r4).
func branchCommits(worktree string, mainCommit string, head string) ([]branchCommit, error) {
	// %x00 between fields and %x01 between commits, so a subject is read whole.
	git := func(arguments ...string) (string, error) { return gitOutput(worktree, arguments...) }
	listing, gitOutputError := git(append([]string{"log", "--reverse", "--format=%H%x00%s%x01"},
		broughtRevisions(git, mainCommit, head)...)...)
	if gitOutputError != nil {
		return nil, fmt.Errorf("listing the commits being landed: %w", gitOutputError)
	}
	commits := []branchCommit{}
	for _, record := range strings.Split(listing, "\x01") {
		fields := strings.Split(strings.TrimSpace(record), "\x00")
		if len(fields) != 2 {
			continue
		}
		commits = append(commits, branchCommit{Commit: fields[0], Subject: fields[1]})
	}
	merges, mergesError := mergeCommits(worktree, commits)
	if mergesError != nil {
		return nil, mergesError
	}
	for index := range commits {
		commits[index].Merge = merges[commits[index].Commit]
	}
	return commits, nil
}

// mergeCommits are which of commits are merges, by commit, read from each commit's object through one
// `git cat-file --batch` (readObjects): a commit object names every parent on a `parent` line of its header whether or
// not the history holds the parent, so it says what the commit is even past a shallow edge.
func mergeCommits(worktree string, commits []branchCommit) (map[string]bool, error) {
	names := make([]string, 0, len(commits))
	for _, commit := range commits {
		names = append(names, commit.Commit)
	}
	objects, readError := readObjects(worktree, names)
	if readError != nil {
		return nil, fmt.Errorf("reading the commits being landed: %w", readError)
	}
	merges := map[string]bool{}
	for _, name := range names {
		header, _, _ := strings.Cut(string(objects[name]), "\n\n")
		parents := 0
		for _, line := range strings.Split(header, "\n") {
			if strings.HasPrefix(line, "parent ") {
				parents++
			}
		}
		merges[name] = parents > 1
	}
	return merges, nil
}

// subjectVocabulary is every area a subject may name before its colon, read from a commit's tree: each
// directory's and submodule's name and its path from the root, and each top-level file's name without its
// extension, lowercased, as `contributing` for `CONTRIBUTING.md`. Read from the tree rather than kept as a list,
// so a folder that is added or renamed is an area the moment it lands, and one removed stops being one.
func subjectVocabulary(worktree string, commit string) (map[string]bool, error) {
	listing, gitOutputError := gitOutput(worktree, "ls-tree", "-r", "-t", "-z", commit)
	if gitOutputError != nil {
		return nil, fmt.Errorf("reading the tree to name its areas: %w", gitOutputError)
	}
	entries, parseError := git_tree.ParseTreeListing([]byte(listing))
	if parseError != nil {
		return nil, fmt.Errorf("reading the tree to name its areas: %w", parseError)
	}
	vocabulary := map[string]bool{}
	for _, entry := range entries {
		switch entry.Mode {
		case git_tree.ModeTree, git_tree.ModeGitlink:
			vocabulary[entry.Path] = true
			vocabulary[path.Base(entry.Path)] = true
		default:
			if !strings.Contains(entry.Path, "/") {
				vocabulary[strings.ToLower(strings.TrimSuffix(entry.Path, path.Ext(entry.Path)))] = true
			}
		}
	}
	return vocabulary, nil
}

// knowsArea reports whether a subject's area is in the vocabulary: a name it holds, or a slash path ending a
// directory's path, as `release/dispatch` for internal/release/dispatch.
func knowsArea(vocabulary map[string]bool, area string) bool {
	if vocabulary[area] {
		return true
	}
	if !strings.Contains(area, "/") {
		return false
	}
	for known := range vocabulary {
		if strings.HasSuffix(known, "/"+area) {
			return true
		}
	}
	return false
}

// nearestArea is the likeliest meaning of an area the vocabulary does not hold, or empty when none is: the area with
// its last extension taken off and lowercased, `go.work` for `go.work.sum` and `readme` for `README.md`, since the
// vocabulary holds a top-level file by its name without one, lowercased, and a subject naming a file by its whole name
// was refused with no hint (#r2jp0yq, and `README.md:` on #715); else a folder whose name is the area with its
// separators taken out, `go_language` for `golanguage`.
func nearestArea(vocabulary map[string]bool, area string) string {
	if trimmed := strings.ToLower(strings.TrimSuffix(area, path.Ext(area))); trimmed != area && vocabulary[trimmed] {
		return trimmed
	}
	plain := func(name string) string {
		return strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(name))
	}
	names := []string{}
	for known := range vocabulary {
		if !strings.Contains(known, "/") && known != area && plain(known) == plain(area) {
			names = append(names, known)
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// checkSubjects refuses a landing whose commits break our subject convention: one over subjectLimit characters,
// or, for a commit that is not a merge, one without an area the vocabulary holds before its colon. Every
// commit that breaks it is named, with its subject and why, so one refusal says everything to fix.
func checkSubjects(commits []branchCommit, vocabulary map[string]bool) error {
	var problems []string
	for _, commit := range commits {
		var why []string
		if length := len([]rune(commit.Subject)); length > subjectLimit {
			why = append(why, fmt.Sprintf("%d characters, over %d", length, subjectLimit))
		}
		if !commit.Merge {
			area, _, found := strings.Cut(commit.Subject, ": ")
			switch {
			case !found:
				why = append(why, "no `area: ` before what changed")
			case !knowsArea(vocabulary, area):
				reason := fmt.Sprintf("%q names no folder or top-level file in the tree", area)
				if nearest := nearestArea(vocabulary, area); nearest != "" {
					reason += fmt.Sprintf(" (%q is one)", nearest)
				}
				why = append(why, reason)
			}
		}
		if len(why) > 0 {
			problems = append(problems, fmt.Sprintf("  %s %s\n    %s", shortCommit(commit.Commit), commit.Subject,
				strings.Join(why, "; ")))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("a landing's commits read `area: what changed (#task)`, up to %d characters, with the story in "+
		"the body, and the area a folder or top-level file in the tree. These don't:\n%s\nCommit the same changes "+
		"again on a new branch from main, each with a subject that fits (`git diff main...<branch> | git apply` "+
		"brings them over), and land that branch", subjectLimit, strings.Join(problems, "\n"))
}

// taskReference is a task named in a subject, `#` and its id.
var taskReference = regexp.MustCompile(`#([0-9a-z][0-9a-z_]{1,63})\b`)

// landingTask is the task a landing finishes: the one given, or the one the branch's subjects name, merges
// aside. A branch that names none, or several, is refused unless one is given.
func landingTask(commits []branchCommit, given string) (string, error) {
	if given != "" {
		return given, nil
	}
	named := []string{}
	for _, commit := range commits {
		if commit.Merge {
			continue
		}
		for _, match := range taskReference.FindAllStringSubmatch(commit.Subject, -1) {
			if !slices.Contains(named, match[1]) {
				named = append(named, match[1])
			}
		}
	}
	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return "", fmt.Errorf("no commit being landed names its task in its subject, as `(#task)`: name the task " +
			"this landing finishes with --task <id>")
	default:
		return "", fmt.Errorf("the commits being landed name %d tasks, #%s: name the one this landing finishes "+
			"with --task <id>", len(named), strings.Join(named, ", #"))
	}
}

// landingSubject is `Land #<task>: <what landed>`, what landed being the message given, or the branch's one
// commit's subject without the task it names, which the landing's subject names already. Over subjectLimit,
// or with several commits and no message, it is refused, asking for one.
func landingSubject(commits []branchCommit, task string, message string) (string, error) {
	what := message
	if what == "" {
		var own []branchCommit
		for _, commit := range commits {
			if !commit.Merge {
				own = append(own, commit)
			}
		}
		if len(own) != 1 {
			return "", fmt.Errorf("the branch brings %d commits, so say what landed in one line with --message "+
				"\"<what landed>\", for the subject `Land #%s: <what landed>`", len(own), task)
		}
		what = strings.TrimSpace(strings.ReplaceAll(own[0].Subject, "(#"+task+")", ""))
	}
	subject := "Land #" + task + ": " + what
	if length := len([]rune(subject)); length > subjectLimit {
		return "", fmt.Errorf("the landing's subject would be %q, %d characters, over %d: say what landed in "+
			"fewer words with --message", subject, length, subjectLimit)
	}
	return subject, nil
}

// landingMessage is the landing commit's whole message: its subject, the commits it brings with the branch
// and main it joins, and the gate's account.
func landingMessage(
	subject string,
	branch string,
	head string,
	mainCommit string,
	commits []branchCommit,
	gated string,
	resolution string,
) string {
	var message strings.Builder
	fmt.Fprintf(&message, "%s\n\n", subject)
	where := shortCommit(head)
	if branch != "" {
		where = branch + " at " + where
	}
	fmt.Fprintf(&message, "%s, onto main at %s:\n\n", where, shortCommit(mainCommit))
	merges := 0
	for _, commit := range commits {
		if commit.Merge {
			merges++
			continue
		}
		fmt.Fprintf(&message, "- %s %s\n", shortCommit(commit.Commit), commit.Subject)
	}
	if merges > 0 {
		fmt.Fprintf(&message, "- and %s of the branch's own\n", countedMerges(merges))
	}
	if resolution != "" {
		fmt.Fprintf(&message, "\n%s\n", resolution)
	}
	fmt.Fprintf(&message, "\n%s\n", gated)
	return message.String()
}

func countedMerges(count int) string {
	if count == 1 {
		return "1 merge"
	}
	return fmt.Sprintf("%d merges", count)
}
