// Command cohere-cache-proof holds cohere's cached runs to its cold ones over real commits, so a cached run that
// prints a stale clean is found by a check and not by a person (#c06p59e).
//
//	cohere-cache-proof --cohere <command> --repository <path> --commits 60 --work <new folder>
//	cohere-cache-proof --cohere <command> --planted --work <new folder>
//
// It lays the repository's last commits, oldest first, in a copy of its own, submodules at the commits each one pins.
// At each it runs cohere warm, on the cache the commit before left, then cold with --no-cache on the same tree, and
// compares all of it: the exit code, every --json line, findings, type errors, crashes and gaps, and stderr. Fields
// that only say how a run went (accountFields) are left out by name, and every other field is compared. Any difference
// fails, naming the commit and the lines, and keeps both answers and the cache that made it under --work.
//
// With --planted it does the same over small projects it carries, one edit each (plantedCases), since real commits
// rarely touch the odd shapes a cache gets wrong.
//
// A difference a cold run makes too isn't the cache's, and is said apart, never hidden (explain).
//
// The flags:
//
//	--cohere <command>       cohere as a person runs it, npm's launcher or the binary, required
//	--binary <path>          the binary itself: adds the road cohere-dispatch takes, which graduates type shapes
//	--dispatcher <path>      cohere-dispatch, run over --binary in place of a verdict pipe opened here
//	--one-checker            adds a road on one checker, cached and cold
//	--bare                   adds the road of a bare run, which fixes and formats, held to a cold bare run, each file it
//	                         rewrites compared by what it holds
//	--repository <path>      a checkout holding the commits and its submodules' commits, read and never written
//	--commits <n>            how many of its commits to walk, 20 by default, merges left out
//	--until <commit>         the last commit walked, HEAD by default
//	--after <commit>         walk from the commit after this one, the oldest --commits of them, and say how many are
//	                         left: a run that goes on where the last one ended
//	--inside <path>          walk the commits of the submodule at this path, in place, its project held at --until
//	--bring <path>           an ignored path to copy into the tree, such as node_modules, repeated for another
//	--planted                run the planted cases instead of a repository's commits
//	--case <name>            only this planted case, repeated for another
//	--jobs <n>               how many planted cases run at once, 2 by default
//	--work <folder>          new or empty; the tree, the caches, steps.jsonl and each difference go here
//
// It exits 0 when every step agrees or is explained, 1 on a difference, and 2 when it proved nothing: a run that
// couldn't be made or read, or a walk in which no cached run replayed a file.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// options are the command line's.
type options struct {
	cohere     string
	binary     string
	dispatcher string
	oneChecker bool
	bare       bool
	repository string
	commits    int
	until      string
	after      string
	inside     string
	brought    []string
	work       string
	planted    bool
	cases      []string
	jobs       int
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command, given its arguments and streams, and returns its exit code.
func run(arguments []string, output io.Writer, errorOutput io.Writer) int {
	given, parseError := parseOptions(arguments, errorOutput)
	if parseError != nil {
		// Ignored: the exit code says the same, and a stderr that can't be written has nowhere else to go.
		_, _ = fmt.Fprintf(errorOutput, "cohere-cache-proof: %v\n", parseError)
		return 2
	}
	walkAll := walkRepository
	if given.planted {
		walkAll = walkPlantedCases
	}
	steps, walkError := walkAll(given, output)
	if walkError != nil {
		// Ignored: as above.
		_, _ = fmt.Fprintf(errorOutput, "cohere-cache-proof: %v\n", walkError)
		return 2
	}
	return conclude(steps, output)
}

// parseOptions reads and checks the command line.
func parseOptions(arguments []string, errorOutput io.Writer) (options, error) {
	given := options{}
	flags := flag.NewFlagSet("cohere-cache-proof", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	flags.StringVar(&given.cohere, "cohere", "", "cohere as a person runs it")
	flags.StringVar(&given.binary, "binary", "", "the cohere binary, for the dispatched road")
	flags.StringVar(&given.dispatcher, "dispatcher", "", "cohere-dispatch, for the dispatched road")
	flags.BoolVar(&given.oneChecker, "one-checker", false, "add a road on one checker")
	flags.BoolVar(&given.bare, "bare", false, "add the road of a bare run, which writes")
	flags.StringVar(&given.repository, "repository", "", "the checkout whose commits are walked")
	flags.IntVar(&given.commits, "commits", 20, "how many commits to walk")
	flags.StringVar(&given.until, "until", "HEAD", "the last commit walked")
	flags.StringVar(&given.after, "after", "", "walk from the commit after this one")
	flags.StringVar(&given.inside, "inside", "", "walk the commits of the submodule at this path, in place")
	flags.Func("bring", "an ignored path to copy into the tree", func(path string) error {
		given.brought = append(given.brought, path)
		return nil
	})
	flags.BoolVar(&given.planted, "planted", false, "run the planted cases instead of a repository's commits")
	flags.Func("case", "only this planted case", func(name string) error {
		given.cases = append(given.cases, name)
		return nil
	})
	flags.IntVar(&given.jobs, "jobs", 2, "how many planted cases run at once")
	flags.StringVar(&given.work, "work", "", "a new or empty folder for everything written")
	if parseError := flags.Parse(arguments); parseError != nil {
		return options{}, parseError
	}
	if given.cohere == "" || given.work == "" || given.planted == (given.repository != "") {
		return options{}, errors.New("--cohere, --work and one of --repository and --planted are needed")
	}
	if given.commits < 1 || given.jobs < 1 {
		return options{}, errors.New("--commits and --jobs are at least 1")
	}
	if given.dispatcher != "" && given.binary == "" {
		return options{}, errors.New("--dispatcher needs --binary, the cohere it runs")
	}
	for _, path := range []*string{&given.cohere, &given.binary, &given.dispatcher, &given.repository, &given.work} {
		if *path == "" {
			continue
		}
		absolute, absoluteError := filepath.Abs(*path)
		if absoluteError != nil {
			return options{}, absoluteError
		}
		*path = absolute
	}
	return given, nil
}

// walkRepository lays the commits in turn and compares a cached run with a cold one at each.
func walkRepository(given options, output io.Writer) ([]step, error) {
	if workError := makeEmptyFolder(given.work); workError != nil {
		return nil, workError
	}
	tree, treeError := newLaidTree(given.repository, filepath.Join(given.work, "tree"), given.brought)
	if treeError != nil {
		return nil, treeError
	}
	walked := tree
	if given.inside != "" {
		host := given.until
		if layError := tree.lay(host); layError != nil {
			return nil, layError
		}
		pinned, pinError := gitOutput(filepath.Join(tree.root, given.inside), "rev-parse", "HEAD")
		if pinError != nil {
			return nil, pinError
		}
		given.until = pinned
		walked = laidTree{source: filepath.Join(tree.source, given.inside),
			root: filepath.Join(tree.root, given.inside), around: func() error { return tree.lay(host) }}
	}
	commits, commitsError := commitsToWalk(walked.source, given, output)
	if commitsError != nil {
		return nil, commitsError
	}
	record, createError := os.Create(filepath.Join(given.work, "steps.jsonl"))
	if createError != nil {
		return nil, createError
	}
	caches := filepath.Join(given.work, "caches")
	kept := filepath.Join(given.work, "differences")
	for _, folder := range []string{caches, kept} {
		if makeError := os.Mkdir(folder, 0o755); makeError != nil {
			return nil, errors.Join(makeError, record.Close())
		}
	}
	taken := &walk{root: tree.root, roads: roads(given, caches), kept: kept, record: record, shown: output,
		lastCold: map[string]answer{}, caches: func() ([]string, error) {
			folders, folderError := tree.cacheFolders()
			return append(folders, caches), folderError
		}}
	walkError := taken.overCommits(walked, commits)
	return taken.steps, errors.Join(walkError, record.Close())
}

// commitsToWalk is the commit whose tree fills the caches and then each one compared, oldest first: the last --commits
// before --until, or, with --after, the first --commits after it, the rest said to be left.
func commitsToWalk(repository string, given options, output io.Writer) ([]string, error) {
	list := []string{"rev-list", "--reverse", "--topo-order", "--no-merges"}
	if given.after == "" {
		listed, listError := gitOutput(repository, append(list, fmt.Sprintf("--max-count=%d", given.commits+1),
			given.until)...)
		if listError != nil {
			return nil, listError
		}
		commits := strings.Fields(listed)
		if len(commits) < 2 {
			return nil, fmt.Errorf("%s holds %d commits at %s, and a walk needs two", repository, len(commits),
				given.until)
		}
		return commits, nil
	}
	listed, listError := gitOutput(repository, append(list, given.after+".."+given.until)...)
	if listError != nil {
		return nil, listError
	}
	commits := strings.Fields(listed)
	if len(commits) == 0 {
		return nil, fmt.Errorf("no commit of %s is after %s", repository, shortCommit(given.after))
	}
	walked := commits[:min(len(commits), given.commits)]
	if _, writeError := fmt.Fprintf(output, "Walking %d commits, to %s, with %d left after it\n", len(walked),
		walked[len(walked)-1], len(commits)-len(walked)); writeError != nil {
		return nil, writeError
	}
	return append([]string{given.after}, walked...), nil
}

// walkPlantedCases runs the planted cases the flags name, every one when they name none.
func walkPlantedCases(given options, output io.Writer) ([]step, error) {
	if workError := makeEmptyFolder(given.work); workError != nil {
		return nil, workError
	}
	cases, readError := readPlantedCases()
	if readError != nil {
		return nil, readError
	}
	if len(given.cases) > 0 {
		named := slices.DeleteFunc(slices.Clone(cases), func(each plantedCase) bool {
			return !slices.Contains(given.cases, each.name)
		})
		if len(named) != len(given.cases) {
			return nil, fmt.Errorf("--case names %v, and %d of them are planted cases", given.cases, len(named))
		}
		cases = named
	}
	record, createError := os.Create(filepath.Join(given.work, "steps.jsonl"))
	if createError != nil {
		return nil, createError
	}
	steps, walkError := walkPlanted(given, cases, record, output)
	return steps, errors.Join(walkError, record.Close())
}

// overCommits lays the first commit to fill the caches, then compares at each one after it. A commit whose submodule
// isn't here is passed over by name, and the next is held to the cache of the last one laid.
func (taken *walk) overCommits(tree laidTree, commits []string) error {
	settled := false
	for index, commit := range commits {
		layError := tree.lay(commit)
		if errors.Is(layError, errorSubmoduleMissing) {
			if _, writeError := fmt.Fprintf(taken.shown, "Not laid  %s: %v\n", shortCommit(commit),
				layError); writeError != nil {
				return writeError
			}
			continue
		}
		if layError != nil {
			return layError
		}
		taken.restore = func() error { return tree.lay(commit) }
		if !settled {
			if settleError := taken.settle(); settleError != nil {
				return settleError
			}
			settled = true
			continue
		}
		if _, writeError := fmt.Fprintf(taken.shown, "%d/%d ", index, len(commits)-1); writeError != nil {
			return writeError
		}
		if compareError := taken.compare(shortCommit(commit)); compareError != nil {
			return fmt.Errorf("at commit %s: %w", shortCommit(commit), compareError)
		}
	}
	return nil
}

// conclude says what the steps came to and returns the exit code.
func conclude(steps []step, output io.Writer) int {
	differing, explained, open, replaying, linting, moved := 0, 0, 0, 0, 0, 0
	for _, each := range steps {
		switch each.Outcome {
		case outcomeDiffers:
			differing++
		case outcomeExplained:
			explained++
		case outcomeOpen:
			open++
		}
		if each.Account.FilesReplayed > 0 || each.Account.TypesReused {
			replaying++
		}
		if each.Account.LintReached {
			linting++
		}
		if each.ColdMoved {
			moved++
		}
	}
	verdict, exitCode := "every cached run agrees with its cold run", 0
	switch {
	case replaying == 0:
		verdict, exitCode = "no cached run replayed anything, so nothing was proved", 2
	case differing > 0:
		verdict, exitCode = fmt.Sprintf("%d cached runs differ from their cold runs", differing), 1
	}
	if _, writeError := fmt.Fprintf(output, "%d steps: %s; %d replayed something, %d reached lint, %d moved the cold "+
		"answer, %d explained, %d open holes\n", len(steps), verdict, replaying, linting, moved, explained,
		open); writeError != nil {
		return 2
	}
	return exitCode
}

// makeEmptyFolder makes folder, refusing one that already holds something, since the command removes and replaces what
// it writes there.
func makeEmptyFolder(folder string) error {
	if makeError := os.MkdirAll(folder, 0o755); makeError != nil {
		return makeError
	}
	entries, readError := os.ReadDir(folder)
	if readError != nil {
		return readError
	}
	if len(entries) > 0 {
		return fmt.Errorf("--work %s holds %s already: name a new folder", folder, entries[0].Name())
	}
	return nil
}
