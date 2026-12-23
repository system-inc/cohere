package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/release/dispatch"
)

// The integrate job's last check runs cohere on the tree it lands (#06g3f7x, integrate_job_run.go). Main at 80ac82fd
// read 8 findings on a bare `cohere --no-fix` at cohere's own root, and both landings that brought them had gated
// green: the gate ran go vet, the rule CPU budget, the tests and the documentation check, and never cohere on cohere.
// Now a landing is refused unless every language's run reads 0 findings, 0 type errors and no gap, so main can't go red
// under our own rules.
//
// The run checks every build cohere's Go files name beside the host's, as every run does without `--host-build-only`
// (#72n9mq0, #qqyq61s). A run of the host's build alone names each file only another platform or tag builds as a gap,
// which is true of it, and the gate would refuse every landing over those; checking every build, each such file is
// checked by a build that compiles it, and only a file no build compiles stays a gap the gate refuses.

// cohereSource is cohere's own command, relative to the repository. A repository without it has no cohere to
// run on itself, and the step says so.
const cohereSource = "./command/cohere"

// gateCohereVariable names a cohere to run in place of one built from the tree, so a test can stand in for it
// without building cohere's whole module. It also stands in for the source's presence.
const gateCohereVariable = "COHERE_DEV_GATE_COHERE"

// cohereRecord is one line of `cohere --json`: a finding, a summary, or a kind the step doesn't read.
type cohereRecord struct {
	Kind       string                     `json:"kind"`
	Path       string                     `json:"path"`
	Line       int                        `json:"line"`
	Column     int                        `json:"column"`
	Rule       string                     `json:"rule"`
	Message    string                     `json:"message"`
	Label      string                     `json:"label"`
	Verdict    string                     `json:"verdict"`
	Findings   int                        `json:"findings"`
	TypeErrors int                        `json:"typeErrors"`
	Error      string                     `json:"error"`
	Gaps       map[string]json.RawMessage `json:"gaps"`
	// Language, Seconds, Checked, Cached, Cache and PackageCache are a summary's account of its run, which the
	// self-check says per project (#gert6s0): what it checked, its wall, its files, what the run cache did, and what
	// cohere-go's package cache did. A summary that names its language, `TypeScript`, `Go`, `Swift` or `Format`,
	// splits its files between checked fresh and cached, a Go or Swift child's replayed files among the cached
	// (#q5bqgkx). One from a cohere older than that names none, and its Go or Swift run's checked is every file it
	// walked, those its child restored among them, its cached 0 unless it was replayed whole.
	Language     string              `json:"language"`
	Seconds      float64             `json:"seconds"`
	Checked      int                 `json:"checked"`
	Cached       int                 `json:"cached"`
	Cache        cohereCacheRecord   `json:"cache"`
	PackageCache *coherePackageCache `json:"packageCache"`
	// StoreSweep is a Go summary's account of the sweep of its findings store, absent when it did nothing and from
	// every other summary (#6vbh4x0).
	StoreSweep *cohereStoreSweep `json:"storeSweep"`
}

// coherePackageCache is a Go summary's `packageCache`, absent from every other: the packages cohere-go restored from
// its per-package findings cache and those it analyzed from source. It counts no files, since cohere-go keeps no count
// of the files a restored package stands for.
type coherePackageCache struct {
	Hit    int `json:"hit"`
	Missed int `json:"missed"`
}

// cohereStoreSweep is a Go summary's `storeSweep`: the files of other executables' entries the run removed from the
// project's findings store and how long that took, how many executables' sets are still there to remove and whether an
// older cohere's layout is, and how many paths it left since no store writes them.
type cohereStoreSweep struct {
	RemovedFiles   int   `json:"removedFiles"`
	Milliseconds   int64 `json:"milliseconds"`
	IdentitiesLeft int   `json:"identitiesLeft"`
	FlatLayoutLeft bool  `json:"flatLayoutLeft"`
	Unrecognized   int   `json:"unrecognized"`
}

// account is the sweep as the self-check's line says it, `, swept 26,800 files of other executables in 1.4s, 12 sets
// left`, and empty for a run that says none.
func (sweep *cohereStoreSweep) account() string {
	if sweep == nil {
		return ""
	}
	account := fmt.Sprintf(", swept %s files of other executables in %.1fs", groupedThousands(sweep.RemovedFiles),
		(time.Duration(sweep.Milliseconds) * time.Millisecond).Seconds())
	if sweep.IdentitiesLeft > 0 {
		account += fmt.Sprintf(", %s sets left", groupedThousands(sweep.IdentitiesLeft))
	}
	if sweep.FlatLayoutLeft {
		account += ", an older cohere's files left"
	}
	if sweep.Unrecognized > 0 {
		account += fmt.Sprintf(", %s paths no store writes left", groupedThousands(sweep.Unrecognized))
	}
	return account
}

// groupedThousands is count, never negative, with its thousands grouped, as 26,800.
func groupedThousands(count int) string {
	if count < 1000 {
		return strconv.Itoa(count)
	}
	return fmt.Sprintf("%s,%03d", groupedThousands(count/1000), count%1000)
}

// cohereCacheRecord is a summary's `cache`: whether the run was replayed whole, how many files' findings came from the
// cache, whether it was off, and why it was not replayed whole or its findings were not, empty when there is nothing
// to explain.
type cohereCacheRecord struct {
	Replayed           bool   `json:"replayed"`
	FilesReplayed      int    `json:"filesReplayed"`
	Off                bool   `json:"off"`
	MissReason         string `json:"missReason"`
	FindingsMissReason string `json:"findingsMissReason"`
}

// cohereMissMost is the most of a miss reason the account says: a reason names an input that changed or a key part
// that moved, and a run's account stays a line a reader takes in at once.
const cohereMissMost = 300

// gateCohereArguments are the gate's run of cohere: write nothing, check every build, as a run without
// `--host-build-only` does, and print the records.
var gateCohereArguments = []string{"--no-fix", "--json"}

// cohereRan is what the self-check's cohere left for the integrate job's report (verifySelfCheck): the records it
// printed, and how long cohere's build and its own run took, each nil when that never happened here, a stand-in cohere
// building nothing.
type cohereRan struct {
	records []byte
	build   *time.Duration
	wall    *time.Duration
}

// withCohereSource is environment with dispatch.SourceVariable naming worktree, the tree a cohere built outside it runs
// on. A development cohere finds cohere's own sources, which its Swift run builds cohere-swift from, only beside its
// binary or where that variable names them, never in the directory it runs in (#9hhrwed), and the gate's cohere is
// built into a temporary folder. Any value the environment held is replaced, so the run builds from the tree it judges.
func withCohereSource(environment []string, worktree string) []string {
	// Ignored: Abs fails only when the working directory can't be read, and then the relative tree is named as
	// given, which the lookup refuses by name rather than taking another tree.
	root, _ := filepath.Abs(worktree)
	kept := slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, dispatch.SourceVariable+"=")
	})
	return append(kept, dispatch.SourceVariable+"="+root)
}

// checkCohere builds cohere at the worktree's tree and runs it with arguments at its root, `--no-fix --json` and what a
// run narrows to, and refuses the landing unless every summary passes with 0 findings, 0 type errors and no gap. The
// boolean reports whether the check ran, and cohereRan what the report reads of it, its build and its run timed apart,
// since the run's projects run side by side and their seconds say nothing of the build. build and run are the
// environments for the build and the run, each asked when it starts, so either widens once the pool goes idle. What the
// build printed and what the run said on its errors are kept in kept as well, when it is not nil, so a red
// self-check's report says them.
func checkCohere(
	worktree string,
	arguments []string,
	build func() []string,
	run func() []string,
	kept *checkOutput,
) (int, bool, cohereRan) {
	ran := cohereRan{}
	binary := os.Getenv(gateCohereVariable)
	if binary == "" {
		if _, statError := os.Stat(filepath.Join(worktree, cohereSource)); statError != nil {
			fmt.Fprintf(streams.Errors, "steward: no %s here, so no cohere to run on the tree\n", cohereSource)
			return 0, false, ran
		}
		directory, temporaryDirectoryError := os.MkdirTemp("", "steward-gate-")
		if temporaryDirectoryError != nil {
			fmt.Fprintf(streams.Errors, "steward: making a place to build cohere: %v\n", temporaryDirectoryError)
			return 1, true, ran
		}
		// Ignored: a temporary directory left behind costs a binary's worth of disk, and the gate's verdict
		// is already decided.
		defer os.RemoveAll(directory)
		binary = filepath.Join(directory, "cohere")
		buildStarted := time.Now()
		buildEnvironment := build()
		building := exec.Command("go", goShareArguments(buildEnvironment,
			[]string{"build", "-o", binary, cohereSource})...)
		building.Dir, building.Env = worktree, buildEnvironment
		streams.Show(streams.Output)
		streams.Show(streams.Errors)
		building.Stdout, building.Stderr = checkStreams(kept)
		building.WaitDelay = checkOutputDelay(kept)
		buildError := kept.run(building, "selfCheck", streams.Errors)
		built := time.Since(buildStarted)
		ran.build = &built
		if buildError != nil {
			fmt.Fprintln(streams.Errors, "steward: cohere did not build at the tree being landed, so nothing landed")
			return exitCodeOf(buildError), true, ran
		}
		fmt.Fprintf(streams.Errors, "steward: cohere built for the self-check in %s\n",
			built.Round(100*time.Millisecond))
	}
	started := time.Now()
	checking := exec.Command(binary, arguments...)
	var output bytes.Buffer
	checking.Dir, checking.Env = worktree, withCohereSource(run(), worktree)
	// Its records go to output alone, which the report reads apart (verifySelfCheck), and its errors to kept as well.
	_, checking.Stderr = checkStreams(kept)
	checking.Stdout, checking.WaitDelay = &output, checkOutputDelay(kept)
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	// Its exit is read from the records, which say why, and a run that wrote none is refused below.
	runError := kept.run(checking, "selfCheck", streams.Errors)
	wall := time.Since(started)
	ran.records, ran.wall = output.Bytes(), &wall
	for _, line := range cohereAccount(output.Bytes()) {
		fmt.Fprintf(streams.Errors, "steward: self-check %s\n", line)
	}
	problems := cohereProblems(output.Bytes())
	if runError != nil && len(problems) == 0 {
		problems = append(problems, fmt.Sprintf("cohere exited with %v and its records name no reason", runError))
	}
	if len(problems) > 0 {
		fmt.Fprintf(streams.Errors, "steward: cohere on the tree being landed did not read 0, so nothing landed:\n")
		for _, problem := range problems {
			fmt.Fprintf(streams.Errors, "  %s\n", problem)
		}
		return 1, true, ran
	}
	fmt.Fprintf(streams.Errors, "steward: cohere on the tree reads 0, every language, no gaps (%s)\n",
		wall.Round(time.Second))
	return 0, true, ran
}

// cohereProblems is every reason a run's records refuse a landing: each finding, by its place and rule, and each
// summary that failed, counted type errors or findings, carried an error, or named a gap. A run with no summary
// at all is one, since every run ends on one, and so is output read only in part. A gap is any field of a summary's
// gaps that is not zero, false or empty, so a gap added later is refused without this changing.
func cohereProblems(output []byte) []string {
	return cohereProblemsJudging(output, true)
}

// cohereProblemsJudging is cohereProblems, a summary's gaps among its reasons only when judgeGaps is set: a run
// narrowed to the files a change touches, as submit's (submitCohere), names the run's narrowing among its gaps, which
// says what it left unchecked and never that what it checked failed.
func cohereProblemsJudging(output []byte, judgeGaps bool) []string {
	var problems []string
	summaries := 0
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var record cohereRecord
		if json.Unmarshal(scanner.Bytes(), &record) != nil {
			problems = append(problems, "a line cohere printed is not a JSON record: "+scanner.Text())
			continue
		}
		switch record.Kind {
		case "finding":
			problems = append(problems, fmt.Sprintf("%s:%d:%d %s %s", record.Path, record.Line, record.Column,
				record.Rule, record.Message))
		case "summary":
			summaries++
			label := record.Label
			if label == "" {
				label = "."
			}
			var why []string
			if record.Verdict != "pass" {
				why = append(why, "verdict "+record.Verdict)
			}
			if record.Findings > 0 {
				why = append(why, fmt.Sprintf("%d findings", record.Findings))
			}
			if record.TypeErrors > 0 {
				why = append(why, fmt.Sprintf("%d type errors", record.TypeErrors))
			}
			if record.Error != "" {
				why = append(why, record.Error)
			}
			if gaps := namedGaps(record.Gaps); judgeGaps && len(gaps) > 0 {
				why = append(why, "gaps: "+strings.Join(gaps, ", "))
			}
			if len(why) > 0 {
				problems = append(problems, fmt.Sprintf("%s: %s", label, strings.Join(why, "; ")))
			}
		}
	}
	// A record past the line that stopped the read is unread, so a run read in part is never read as one that passed.
	if scanError := scanner.Err(); scanError != nil {
		problems = append(problems, "cohere's output couldn't be read whole: "+scanError.Error())
	}
	if summaries == 0 {
		problems = append(problems, "cohere printed no summary, so nothing says what it checked")
	}
	return problems
}

// cohereAccount is what each summary of a run says of its own run, a line each, so a slow self-check says which project
// spent the time and why its cache didn't answer (#gert6s0): `<label> replayed whole, <n> files`, or `<label> <n>
// checked, <m> cached` with, for Go, `, <h> packages restored, <a> analyzed`; then its findings, its type errors when
// it has any, and its seconds, then what a Go run's sweep of its findings store did (cohereStoreSweep), then that the
// cache was off, or its reasons when it gave any, each cut to cohereMissMost.
//
// A summary that names its language says its real counts whatever it replayed, 0 cached among them (#q5bqgkx). One
// that names none is from a cohere older than that, whose Go or Swift summary kept its cached at 0 however many files
// its child replayed, so there a cached of 0 reads `<n> files, replay not reported`, and `file replay not reported`
// after a Go one's packages, rather than as nothing replayed: its TypeScript or format-only run that replayed nothing
// reads the same, which says less than it could but never calls a replay a fresh check.
func cohereAccount(output []byte) []string {
	lines := []string{}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var record cohereRecord
		if json.Unmarshal(scanner.Bytes(), &record) != nil || record.Kind != "summary" {
			continue
		}
		label := record.Label
		if label == "" {
			label = "."
		}
		files := fmt.Sprintf("%d checked, %d cached", record.Checked, record.Cached)
		switch {
		case record.Cache.Replayed:
			files = fmt.Sprintf("replayed whole, %d files", record.Cache.FilesReplayed)
		case record.Language == "" && record.PackageCache != nil:
			files = fmt.Sprintf("%d files, %d packages restored, %d analyzed, file replay not reported", record.Checked,
				record.PackageCache.Hit, record.PackageCache.Missed)
		case record.Language == "" && record.Cached == 0:
			files = fmt.Sprintf("%d files, replay not reported", record.Checked)
		case record.PackageCache != nil:
			files += fmt.Sprintf(", %d packages restored, %d analyzed", record.PackageCache.Hit,
				record.PackageCache.Missed)
		}
		line := fmt.Sprintf("%s %s, %d findings", label, files, record.Findings)
		if record.TypeErrors > 0 {
			line += fmt.Sprintf(", %d type errors", record.TypeErrors)
		}
		line += fmt.Sprintf(", %.1fs", record.Seconds) + record.StoreSweep.account()
		if record.Cache.Off {
			line += "; the cache was off"
		}
		for _, reason := range []struct{ said, why string }{
			{"not replayed whole", record.Cache.MissReason},
			{"findings", record.Cache.FindingsMissReason},
		} {
			if reason.why != "" {
				line += "; " + reason.said + ": " + cutTo(strings.Join(strings.Fields(reason.why), " "), cohereMissMost)
			}
		}
		lines = append(lines, line)
	}
	// Its account says the records past a line it couldn't read are unread, and cohereProblems refuses the run.
	if scanError := scanner.Err(); scanError != nil {
		lines = append(lines, "records unread past a line: "+scanError.Error())
	}
	return lines
}

// cutTo is text cut to at most most bytes at a rune's start, three dots marking a cut.
func cutTo(text string, most int) string {
	if len(text) <= most {
		return text
	}
	cut := most - 3
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "..."
}

// namedGaps are the gaps a summary names, as `name=value`, sorted. A value is no gap when it is JSON's zero,
// false, empty string, empty list, empty object or null, so a gap of any kind is named.
func namedGaps(gaps map[string]json.RawMessage) []string {
	named := []string{}
	for name, value := range gaps {
		switch strings.TrimSpace(string(value)) {
		case "0", "false", `""`, "[]", "{}", "null":
			continue
		}
		named = append(named, name+"="+strings.TrimSpace(string(value)))
	}
	sort.Strings(named)
	return named
}
