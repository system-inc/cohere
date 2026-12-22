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
//	--bare                   adds the road of a bare run, which fixes and formats, held to a cold bare run, each file
//	                         it rewrites compared by what it holds
//	--repository <path>      a checkout holding the commits and its submodules' commits, read and never written
//	--commits <n>            how many of its commits to walk, 20 by default, merges left out, and those that change no
//	                         file cohere reads (readFiles)
//	--until <commit>         the last commit walked, HEAD by default
//	--after <commit>         walk from the commit after this one, the oldest --commits of them, and say how many are
//	                         left: a run that goes on where the last one ended
//	--list                   with --repository and --after, print the commits a walk would lay, each with its time in
//	                         seconds, and walk none
//	--bring <path>[=<place>] an ignored path to copy into the tree, such as node_modules, repeated for another, and
//	                         laid at place when the commits name it elsewhere
//	--prepare <command>      a shell command run in the tree at each commit, for generated files a run needs, such as
//	                         "node_modules/.bin/next typegen"; what it writes over a file of the commit is put back
//	--planted                run the planted cases instead of a repository's commits
//	--case <name>            only this planted case, repeated for another
//	--jobs <n>               how many planted cases run at once, 2 by default
//	--work <folder>          new or empty; the tree, the caches, steps.jsonl and each difference go here
//
// It exits 0 when every step agrees or is explained, 1 on a difference, and 2 when it proved nothing: a run that
// couldn't be made or read, or a walk by some road whose cached runs never reached lint with a file replayed.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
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
	list       bool
	brought    []string
	prepare    string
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
	if given.list {
		if listError := listCommits(given, output); listError != nil {
			// Ignored: as above.
			_, _ = fmt.Fprintf(errorOutput, "cohere-cache-proof: %v\n", listError)
			return 2
		}
		return 0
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
	return conclude(steps, given.planted, output)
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
	flags.BoolVar(&given.list, "list", false, "print the commits a walk from --after would lay, and walk none")
	flags.Func("bring", "an ignored path to copy into the tree, <path>=<place> to lay it elsewhere", func(
		path string,
	) error {
		given.brought = append(given.brought, path)
		return nil
	})
	flags.StringVar(&given.prepare, "prepare", "", "a shell command run in the tree at each commit")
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
	isRunning := given.cohere != "" && given.work != ""
	if given.planted == (given.repository != "") || !isRunning && !given.list || given.list && given.planted {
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
	tree.prepare = given.prepare
	commits, commitsError := commitsToWalk(tree.source, given, output)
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
	walkError := taken.overCommits(tree, commits)
	return taken.steps, errors.Join(walkError, record.Close())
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
// isn't here, or that can't be prepared, is passed over by name, and the next is held to the cache of the last one
// laid.
func (taken *walk) overCommits(tree laidTree, commits []string) error {
	settled := false
	for index, commit := range commits {
		layError := tree.layPrepared(commit)
		if errors.Is(layError, errorSubmoduleMissing) || errors.Is(layError, errorNotPrepared) {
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

// conclude says what the steps came to and returns the exit code. Over real commits, a road none of whose cached runs
// reached lint with something replayed proved nothing, however often it agreed: a tree with type errors stops every run
// before lint, and nothing is kept of it. A planted case answers for itself, by an edit that must move the cold answer
// (judge), and most of them end in a type error, so there one replay anywhere is enough.
func conclude(steps []step, planted bool, output io.Writer) int {
	proving := map[string]int{}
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
		proved := 0
		if each.Account.FilesReplayed > 0 || each.Account.TypesReused {
			replaying++
			if each.Account.LintReached {
				proved = 1
			}
		}
		proving[each.Road] += proved
		if each.Account.LintReached {
			linting++
		}
		if each.ColdMoved {
			moved++
		}
	}
	idle := []string{}
	for _, road := range slices.Sorted(maps.Keys(proving)) {
		if proving[road] == 0 {
			idle = append(idle, road)
		}
	}
	verdict, exitCode := "every cached run agrees with its cold run", 0
	switch {
	case differing > 0:
		verdict, exitCode = fmt.Sprintf("%d cached runs differ from their cold runs", differing), 1
	case replaying == 0:
		verdict, exitCode = "no cached run replayed anything, so nothing was proved", 2
	case !planted && len(idle) > 0:
		verdict, exitCode = fmt.Sprintf("no cached run of the road %s reached lint with anything replayed, so nothing "+
			"was proved of it", strings.Join(idle, ", nor of ")), 2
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
