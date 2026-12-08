package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// steward verify: the one command a Loom integrate job runs on Shackler to judge a merge Loom made for main
// (#etpnnw1, Kirk's design; its units #s50bcnr, a warm cache, #6ex523f, measurement first, and the seam with Loom,
// #hnbb5vr). It runs in the job's own tree, main's tip laid with no history, so its code is main's, and Loom runs one
// at a time. It runs one git throughout, the developer tools' own (integrateJobGit), never
// macOS's shim. It reads the merge from the history Loom's runner lays for the job, which integrateJobHistoryVariable
// names, refuses one whose first parent isn't the commit it runs at, and lays the merge's tree under its scratch. Its
// steps are cohere's verify as the house's steward contract declares it (cohereProject,
// integrate_job_run_steward.go), run in order by the steward library, which writes their report, each step's end,
// seconds and outcome in it, and the first refusal stops it:
//
//  1. Preflight: the job's own mirrors laid, borrowing the history, and what no gate needs to run for, refused in
//     seconds (integrateJobPreflight), and the laid resolved set of cohere-swift's packages named for every child
//     after, so Swift is built and checked here offline (nameSwiftResolved).
//  2. Lay: the merge's tree and its TypeScript pin under the scratch, the tree the job before kept moved onto the
//     merge when it proves the merge's, and laid afresh when it doesn't (integrate_job_run_kept_tree.go).
//  3. Build: macBoxScript in its build mode, compiling every package and test variant the tests will run into their
//     Go cache, in their environment, so a run shows its compiling apart from its testing (#kyrtfvq).
//  4. Tests: macBoxScript run here with bash and read by readBoxRun, so coverage, the shards, -race and the verdict
//     are the gate box's, on the Go cache the runner shares or declared, or an empty one.
//  5. Checks: go vet, the rule CPU budget, the unit isolation, the documentation and cohere on the tree, through the
//     gate's own functions, then the Swift package's own tests (integrate_job_run_swift_tests.go), a step whose inputs
//     a passed run keyed replaying it (integrateJobReplay).
//  6. Measure: performanceScript run here with bash, last, once every test and check has passed, handed the
//     baseline's binary's sha256, so a merge that builds main's binary times nothing. A red never needs a performance
//     number, so it pays nothing for one (Kirk's ruling on #1j7qd09, after #519 and #535 each spent about two minutes
//     measuring and then went red in their tests). Its record is printed on the job's last lines, where Loom reads it
//     and keeps it by main's commit, and its baseline is main's last landed record, which Loom hands it in
//     STEWARD_BASELINE or performanceBaselineVariable (#6v8r4nn, performanceBaselineSetting).
//  7. Landing: nothing is committed or pushed. The last lines say what Loom's finisher needs to make the landing on
//     Kirk's Mac (landingLines): the measurement's record, the tested tree's hash, the merge's own, and the landing's
//     whole message.
//
// With --fill it judges no merge but the commit it runs at, main's tip itself (#fnrchck, Loom's ruling): the job Loom's
// runner lets fill the shared Go cache does the same work at main an integration does, so its verdict compares with an
// integration's at the same tree step by step. Its preflight lays the mirrors, waits for the commit to reach them, and
// runs only what reads the tree, the gitlinks and the laid set; what judges a candidate has nothing new to judge
// (fillPreflight). It lays that commit's tree as a merge's is laid and builds it, measures nothing, its report's
// Measure step Skipped saying so, and writes no record, runs the tests and the checks as an integration does, and its
// last line is `filled <tree>`, with no finisher's lines, nothing committed or pushed.
//
// With --preflight-only it judges no merge Loom made, but one it makes itself on the machine it runs on, of a pull
// request's head onto main, or the newest merge group of GitHub's queue fetched, shaped as the queue makes it, and runs
// the preflight alone, plus a type-check of the merge's tree, so whoever queues learns a refusal in seconds rather
// than a queue cycle (#tr0fb8a, integrate_job_preflight_only.go).

// integrateJobCacheVariable is verify's older name for a kept directory of the integrate job's own, which nothing in
// production set, and which verify refuses when it is set at all, naming the runner's shared Go cache
// (readStewardInputs). The integrate job's tests run on the Go cache its runner shares, read and written in place
// (runnerSharedCache, #ntrewm3), or the one it declared (runnerDeclaredCache, #e94a6r4), each with no -count=1, and
// with neither as a gate box's do, on an empty cache with -count=1. What the job keeps between jobs is kept in the
// runner's steward folder, or else its shared Go cache folder (replayDirectory). STEWARD_CACHE names no cache of its
// own: it is held to the folder the runner's verdict-cache program serves (stewardCacheRefusal).
const integrateJobCacheVariable = "COHERE_INTEGRATE_CACHE"

// integrateJobShellVariable names a command run in place of bash for the integrate job's scripts, for a test: it is
// handed bash's arguments and the script on its standard input. Unset, bash runs them.
const integrateJobShellVariable = "COHERE_DEV_INTEGRATE_JOB_SHELL"

// integrateJobGitVariable names a git run in place of the one integrateJobGit finds, for a test. Unset, the integrate
// job finds it.
const integrateJobGitVariable = "COHERE_DEV_INTEGRATE_JOB_GIT"

// integrateJobMachineVariable names a command run in place of each of the integrate job's reads of its machine
// (readReportMachine), for a test: it is handed the command and its arguments. Unset, each command runs itself.
const integrateJobMachineVariable = "COHERE_DEV_INTEGRATE_JOB_MACHINE"

// integrateJobHistoryVariable names the directory Loom's runner lays the job's history in before the job runs, root's
// and read-only to the job (#tbtmxpd, Machines' layout): cohere.git, a bare repository at the merge, shallow at main,
// holding the merge, the commits it brings, its tree and its first parent's commit; and beside it TypeScript.git, only
// when the merge moves the TypeScript pin, holding the moved pin. A pin that didn't move is the one the job's own tree
// laid in its TypeScript (copiedTypeScriptObjects). The history is laid before the job starts, so a merge it lacks is
// refused at once, never waited for. STEWARD_HISTORY names its cohere.git itself, the repository the library reads,
// and TypeScript.git is read beside it.
const integrateJobHistoryVariable = "LOOM_JOB_HISTORY"

// integrateJobHouseMirrors are the house's mirrors, whose objects the integrate job's own borrow after the history's,
// for TypeScript pins root lays there at a job's start (#qt2bbyx, road (ii)). The merge is never read from them, nor is
// the measurement's reference tag, which the runner lays in the history alone (#kc2fw7y).
// integrateJobHouseMirrorsVariable names others in their place, for a test.
const (
	integrateJobHouseMirrors         = macBoxMirrors
	integrateJobHouseMirrorsVariable = "COHERE_DEV_INTEGRATE_JOB_HOUSE_MIRRORS"
)

// integrateJobSwiftResolvedRoot is where Machines lays the resolved sets of cohere-swift's packages on Shackler, each
// `<the sha256 of the Package.resolved it was resolved from>`, root's and read-only (#je1r32a), and
// integrateJobSwiftResolvedVariable names another root in its place, for a test.
const (
	integrateJobSwiftResolvedRoot     = "/opt/loom-tools/swiftpm-cohere"
	integrateJobSwiftResolvedVariable = "COHERE_DEV_INTEGRATE_JOB_SWIFT_RESOLVED"
)

// integrateJobCommitVariable is the commit the Loom job runs at, which Loom's runner sets in every job's environment.
// Unset, as in a plain checkout, the commit is the working directory's `HEAD`.
const integrateJobCommitVariable = "LOOM_JOB_COMMIT"

// integrateJobBox is the box an integrate job runs on, which its lines name: Shackler, who holds numbers of record.
const integrateJobBox = performanceBox

// integrateJobScratch is where the integrate job keeps its mirrors and its tree, under its home, beside the scripts'
// own scratch.
var integrateJobScratch = filepath.Join(strings.TrimPrefix(macBoxScratch, "~/"), "integrate-job")

// integrateJobMarker opens each of the integrate job's lines Loom's finisher reads, the landing's (landingLines) and
// the report line (sayReport), and no other: the job's account takes a word of its own (integrateJobAccount). Its value
// is the finisher's grammar (IntegrateJobMarkers.ts in loom), which reads this word and the old `land-job: `, one of
// them through a whole job's log, never a mix, so every line takes this one constant (#je6yfxt).
const integrateJobMarker = "integrate-job: "

// verifyReportFramed is the library's --report destination that frames the report on standard output, the job's log,
// where Loom reads it beside the job's own lines (#tp6rjn3). verify hands it to the library when --report names no
// other and standard output isn't a terminal (verifyArguments).
const verifyReportFramed = "Log"

// fullCommit is a commit as `--merge` names it, whole.
var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// integrateJobOptions are what verify is told: the merge Loom made, the task it finishes, and what it integrates
// when its commits don't say it in one subject; or, with Fill, that it judges the commit it runs at, filling; or, with
// Proof, the merge it proves, GitHub's test merge of a pull request waiting in the queue, judged as an integration
// judges one and landing nothing (#chcdkq3); or, with
// PreflightOnly, that it makes the merge of PullRequestHead onto Onto, or when Onto is empty onto the newest fetched of
// origin/main and the queue's merge groups (preflightOnlyOntoRefs), its message a merge group's for the pull request
// numbered PullRequest carrying Title, and runs the preflight alone. Event is the run as the steward contract names
// it, read once from STEWARD_EVENT or the run the command line names (takeStewardInputs): a Land for an integration, a
// Fill for a fill, and for a proof the Land or Ask STEWARD_EVENT says, an Ask when it says none. --preflight-only
// reads no event, and its Event is empty.
type integrateJobOptions struct {
	Event   report.RunEvent
	Merge   string
	Task    string
	Message string
	Fill    bool
	// FillCandidate is the STEWARD_CANDIDATE a fill was handed, which names the commit the fill runs at or is
	// refused once that commit is read (startIntegrateJob), since a fill judges no candidate of its own.
	FillCandidate   string
	Proof           string
	PreflightOnly   bool
	PullRequestHead string
	Title           string
	Onto            string
	PullRequest     string
}

// integrateJobValues are the options verify takes a value for, and preflightOnlyValues the ones only
// --preflight-only takes.
var (
	integrateJobValues = []string{"merge", "proof", "task", "message", "pull-request-head", "title", "onto",
		"pull-request"}
	preflightOnlyValues = []string{"pull-request-head", "title", "onto", "pull-request"}
)

// parseIntegrateJobOptions reads `--merge <sha>`, `--task <id>` and `--message <what it integrates>`, each also as
// `--name=value`, the merge, whole, and the task required; or `--fill` and `--task <id>`, a fill taking no merge and no
// message, since it lands nothing; or `--preflight-only` with `--pull-request-head <sha>`, `--task <id>` and `--title
// <the pull request's title>` required and `--onto <sha>` and `--pull-request <number>` free, taking no merge and no
// message, since it makes the merge and reads what landed from the title. Every run but --preflight-only's also reads
// what inputs, the runner's variables, say of it (takeStewardInputs), so `STEWARD_EVENT=Land` with STEWARD_CANDIDATE
// is --merge, a Fill is --fill and STEWARD_TASK is --task. --preflight-only reads none of them: a person runs it on
// their own machine, and it runs no steward library to hand them to.
func parseIntegrateJobOptions(arguments []string, inputs stewardInputs) (integrateJobOptions, error) {
	options := integrateJobOptions{}
	named := map[string]bool{}
	for index := 0; index < len(arguments); index++ {
		if arguments[index] == "--fill" {
			options.Fill = true
			continue
		}
		if arguments[index] == "--preflight-only" {
			options.PreflightOnly = true
			continue
		}
		// --help is the library's, and verify's only as its one argument (integrateJob), so beside another it is
		// refused saying so, rather than as an option verify lacks.
		if arguments[index] == "--help" {
			return integrateJobOptions{}, errors.New("verify takes --help only as its one argument, with nothing " +
				"beside it")
		}
		name, value, joined := strings.Cut(strings.TrimPrefix(arguments[index], "--"), "=")
		if !strings.HasPrefix(arguments[index], "--") || !slices.Contains(integrateJobValues, name) {
			return integrateJobOptions{}, fmt.Errorf(
				"verify takes --merge <sha>, --task <id>, --message <what it integrates>, --fill, --proof <sha>, and "+
					"--preflight-only with --pull-request-head <sha>, --title <the pull request's title>, "+
					"--onto <sha> and --pull-request <number>, and %q is none of them",
				arguments[index],
			)
		}
		named[name] = true
		if !joined {
			if index+1 == len(arguments) {
				return integrateJobOptions{}, fmt.Errorf("--%s needs a value", name)
			}
			index++
			value = arguments[index]
		}
		switch name {
		case "merge":
			options.Merge = strings.TrimSpace(value)
		case "proof":
			options.Proof = strings.TrimSpace(value)
		case "task":
			options.Task = strings.TrimPrefix(strings.TrimSpace(value), "#")
		case "message":
			options.Message = strings.TrimSpace(value)
		case "pull-request-head":
			options.PullRequestHead = strings.TrimSpace(value)
		case "title":
			options.Title = strings.TrimSpace(value)
		case "onto":
			options.Onto = strings.TrimSpace(value)
		case "pull-request":
			options.PullRequest = strings.TrimPrefix(strings.TrimSpace(value), "#")
		}
	}
	if options.PreflightOnly {
		for _, name := range []string{"merge", "message", "proof"} {
			if named[name] {
				return integrateJobOptions{}, fmt.Errorf("verify --preflight-only makes the merge itself and "+
					"reads what landed from --title, so it takes no --%s", name)
			}
		}
		if options.Fill {
			return integrateJobOptions{}, errors.New("verify --preflight-only and --fill are two runs: name one")
		}
		if options.PullRequestHead == "" || options.Task == "" || !named["title"] {
			return integrateJobOptions{}, errors.New("verify --preflight-only needs " +
				"--pull-request-head <sha>, --task <id> and --title <the pull request's title>")
		}
		if options.PullRequest != "" && strings.Trim(options.PullRequest, "0123456789") != "" {
			return integrateJobOptions{}, fmt.Errorf("--pull-request takes the pull request's number, and %q is none",
				options.PullRequest)
		}
		return options, nil
	}
	for _, name := range preflightOnlyValues {
		if named[name] {
			return integrateJobOptions{}, fmt.Errorf("verify takes --%s only with --preflight-only", name)
		}
	}
	options, takeError := takeStewardInputs(options, named, inputs)
	if takeError != nil {
		return integrateJobOptions{}, takeError
	}
	if options.Fill {
		for _, name := range []string{"merge", "message", "proof"} {
			if named[name] {
				return integrateJobOptions{}, fmt.Errorf("verify --fill judges the commit it runs at and lands "+
					"nothing, so it takes no --%s", name)
			}
		}
		if options.Task == "" {
			return integrateJobOptions{}, errors.New("verify --fill needs --task <id> or STEWARD_TASK")
		}
		return options, nil
	}
	if named["proof"] || options.Event == report.RunEventProof {
		for _, name := range []string{"merge", "message"} {
			if named[name] {
				return integrateJobOptions{}, fmt.Errorf("verify --proof judges the merge it is handed and lands "+
					"nothing, so it takes no --%s", name)
			}
		}
		if !fullCommit.MatchString(options.Proof) || options.Task == "" {
			return integrateJobOptions{}, errors.New("verify --proof, or STEWARD_EVENT=Proof, needs the test " +
				"merge's whole sha, as --proof or STEWARD_CANDIDATE, and --task <id> or STEWARD_TASK")
		}
		return options, nil
	}
	if !fullCommit.MatchString(options.Merge) || options.Task == "" {
		return integrateJobOptions{}, errors.New("verify needs --merge <the merge's whole sha> and --task <id>, or " +
			"STEWARD_EVENT=Land with STEWARD_CANDIDATE and STEWARD_TASK")
	}
	return options, nil
}

// integrateJobRun is one integrate job as its steps carry it.
type integrateJobRun struct {
	options integrateJobOptions
	// account is the stream the job's account lines are said on (say), its errorStream when nil. A test hands its run
	// one of its own, since a bufio.Writer is safe from one goroutine alone, and parallel tests that said through the
	// one stream raced on it (#nxycmsy, J-ek1r1wf).
	account *bufio.Writer
	// errorStream is where the job says what a person reads on stderr, its log: streams.Errors, set where integrateJob
	// makes the job, and a stream of a test's own in a test, since parallel tests that reached the package-wide one
	// raced on it (#bnabymg, #fk3108s).
	errorStream *bufio.Writer
	started     time.Time
	// running is the commit the job runs at, main as the merge's first parent must be, and candidate its second. A fill
	// judges running itself, so merge is running and there is no candidate.
	running   string
	candidate string
	merge     string
	// base is the merge's first parent as the preflight read it from the history, empty for a fill, which judges the
	// commit it runs at, and goTestRunner the runner whose go-test verb the tests run through, kept once the work was
	// held to the merge (workHeldToMerge), empty when the job hands no verb and the tests run go themselves.
	base         string
	goTestRunner string
	// goTestEnd is the verb's end steward was handed, kept beside goTestRunner, nil with no verb (goTestHanded).
	goTestEnd *os.File
	// historyRepository is the bare repository of the job's history Loom's runner laid, STEWARD_HISTORY or
	// integrateJobHistoryVariable's cohere.git, with TypeScript.git beside it when the merge moves the pin, directory
	// the job's own working directory, holding the TypeScript its tree laid, and scratch the integrate job's own: its
	// mirrors, borrowing the history, of which repository is cohere's, and tree, the merge's tree laid.
	historyRepository string
	directory         string
	scratch           string
	mirrors           string
	repository        string
	tree              string
	// typeScriptStores are the object stores the job's TypeScript.git was handed to borrow, in order (reachMerge),
	// each named in the gap when none of them holds the merge's pin (typeScriptPinGap).
	typeScriptStores []string
	// commits are what the candidate brings to main, and subject the landing's, both read by the preflight.
	commits []branchCommit
	subject string
	// mergeTree is the merge's tree, the tree tested and integrated: nothing is written into it.
	mergeTree string
	// copied is whether the lay ran, so the job's end keeps the working files it copied for the next job (keepTree).
	copied bool
	// typeScript is where the merge holds its compiler, slash-separated from the tree's root, read by the lay from the
	// merge's own `.gitmodules` (typescript_submodule.PathAt), so main's code lays a merge that moves the compiler
	// where the merge says, never where main holds it.
	typeScript string
	// measured is what the measurement says in the landing's body, and ran what the gate ran, as its account says it.
	measured string
	ran      []string
	// record is the record the measure step made, nil when it made none, printed on the landing's lines only once the
	// checks pass, so a job that refuses hands Loom no record.
	record *performanceFile
	// landing is the landing's lines (landingLines), made by the measure step once it passed, printed once every step
	// has, and empty until then, and for a fill or a proof, which make none.
	landing string
	// notMeasured is why the measure step took no numbers the landing carries, as one line (landUnmeasured): a
	// measurement that failed or a quiet window, which fail nothing, so the landing's lines leave its performance line
	// out. Empty when it measured, or found nothing to measure.
	notMeasured string
	// token is the pool token the checks and the tests run through, or the whole box on a Land or a Fill
	// (boxIsTheRuns), taken by the checks before the tests and given back by the checks after them (releaseToken), nil
	// while none was taken.
	token *steppedToken
	// passedSkips is what the tests step's gate skipped, kept for the next job by keepPassedSkips only once every step
	// has passed, nil when the tests never passed.
	passedSkips *gateSkips
	// steward is the folder runnerStewardCacheVariable names, empty when the runner declares none.
	steward string
	// baseline is the measurement's baseline as base64 of its JSON, STEWARD_BASELINE or performanceBaselineVariable
	// (performanceBaselineSetting), read as the job starts and empty when neither holds one.
	baseline string
	// verdictProgram is the command line of the runner's verdict-cache program the keyed whole tree readers' passes
	// travel through (verdictCacheProgram, #treeshare), empty when `GOCACHEPROG` is no such program and none travel.
	verdictProgram string
	// verdictWaits are the bounds on each session with that program, each 0 for its default, which a test shortens.
	verdictWaits verdictCacheWaits
	// verdictCounts are the tests' test-result cache gets by where they were answered, read after the tests when the
	// verdicts line says them (sayVerdicts), and nil when it says them unread or there was no snapshot to count.
	verdictCounts *gotest.VerdictCounts
	// git is the git every git the job starts runs (integrateJobGit), first on its own path and on its scripts'.
	git string
	// steps is each step that ended, `<step> <seconds>`, for the landing's body, in the order they ran, each check by
	// its own name, and stepSeconds every step's seconds by the report's name for it, one that refused among them and
	// every check's added as the checks', for the report (sayReport).
	steps       []string
	stepSeconds map[string]float64
	// testOutput is what the tests' script printed, its `go test -json` streams among it, nil when it never ran, and
	// measuredAs how the measure step ended, as schema 2's report says it: Measured, MainsBinary or NotQuiet, empty
	// when there was nothing to measure.
	testOutput []byte
	measuredAs string
	// rerunCauses is why each package run that ran rather than replayed ran, as the account's why-line says it
	// (sayWhy), by testRunKey, for schema 6's testRuns, empty when no cause was read.
	rerunCauses map[string]string
	// verify is each part of the checks step the job ran here and timed, as schema 5's report says it, its zero value
	// when it timed none.
	verify reportVerify
	// failedStep is the step that refused, and the check when the checks step did, as schema 7's report says it,
	// recorded where each refuses, nil while none has. checkOutputs is what each check printed and said, by its name
	// in verify, for schema 7's failures (readCheckFailures) and a red's last lines (stepTail), and stepOutputs what
	// each step said outside its checks, by its name. heldCheck is the check a process held the output of past its
	// wait (runHeld), empty when none did. selfCheckRecords are the records the self-check's cohere printed, its
	// `--json` lines, which go to no terminal and so to no kept output, for a red self-check's findings
	// (selfCheckFailure), nil when cohere never ran.
	failedStep       *reportFailedStep
	checkOutputs     map[string][]byte
	stepOutputs      map[string][]byte
	heldCheck        string
	selfCheckRecords []byte
	// leftovers carries, once the tests' leftovers set aside are removed beside the checks, what the account says of
	// them (setAsideLeftovers), nil when none were set aside.
	leftovers chan []string
	// machine is what the job runs on, read at its start (readReportMachine), as schema 3's report says it, nil when
	// nothing of it could be read. machineRead brings it from the read beside the steps until machineOf has taken it.
	machine     *reportMachine
	machineRead <-chan *reportMachine
	// wholeTreeBuiltBinaries is the sha256 of every binary, plain and -race, the build of the whole tree readers said,
	// which the sweep of the verdict store keeps the files of (sweepVerdictStore).
	wholeTreeBuiltBinaries []string
	// wholeTreePasses is each due whole tree reader whose test passed with its log proven, kept in the replay store
	// only once the job has passed (keepWholeTreePasses).
	wholeTreePasses []dueWholeTreeReader
	// wholeTreeReplays is each due whole tree reader whose go test said `(cached)`, read from the tests' output before
	// their logs are proven (wholeTreeGoReplays).
	wholeTreeReplays wholeTreeReplays
	// wholeTreeUnproven is the refusal of each due whole tree reader's run that left no test log and that no kept pass
	// proves (unloggedRefusal), which refuses the job once the tests' verdict is green (wholeTreeUnprovenError).
	wholeTreeUnproven []string
	// wholeTreeGating is what the job holds of its gated whole tree readers (#unexpl1).
	wholeTreeGating wholeTreeGating
	// wholeTreeTaken is each keyed whole tree reader wholeTree took out of the module's go test, by import path, the
	// ones it skipped and the ones it ran apart, which the why record lists beside the module's packages (#24pasb6):
	// without them a reader that ran apart was never in the last job's record, and read as new on every job.
	wholeTreeTaken []string
	// wholeTreeRacesTaken is each race token (racePatterns) whose reader's -race run wholeTree keyed, skipped or due,
	// so the job takes it out of the -race run's tokens, and which the why record lists beside them (#24pasb6).
	wholeTreeRacesTaken []string
	// wholeTreeRanApart is why each keyed whole tree reader wholeTree found due runs apart, by its import path and
	// raceSaid of its run, as the line saying it runs apart puts it: `no pass at key <key>` and what moved since its
	// last pass (wholeTreeMissed). It is the whole of why that run ran (rerunCauseOf), since go never replays a run
	// through the wrapper (wholeTreeTestLogName).
	wholeTreeRanApart map[string]string
	// wholeTreeHost is the system build the readers' build said (boxWholeTreeHostMarker), in every key; empty, none.
	wholeTreeHost string
	// wholeTreeTemporaryShape is the shape of the whole tree readers' binaries folder, which every reader's temporary
	// root lies in, as a key names it beside keyedTemporaryRoot (wholeTreeRootShape), read as the job keys them.
	wholeTreeTemporaryShape string
	// wholeTreeGo is the go the build of the whole tree readers said (readWholeTreeGo), nil when it said none: what a
	// reader that starts go is keyed by, runs, and may read under.
	wholeTreeGo *wholeTreeGo
	// wholeTreeGit is the git the build of the whole tree readers said (readWholeTreeGit), nil when it said none: what
	// a reader that starts git is keyed by and runs.
	wholeTreeGit *wholeTreeGit
	// wholeTreeCc is the cc the build of the whole tree readers said (readWholeTreeCc), nil when it said none: what a
	// reader whose go child runs cc is keyed by and runs.
	wholeTreeCc *wholeTreeCc
}

// integrateJob judges --merge and returns its exit code: 0 when it would integrate, its last lines what Loom's finisher
// needs and the very last `integrated <tree>`, 1 when a step refused, the reason in its last lines, and the quiet
// window's 75 when one held the machine. Its steps run through the steward library, as cohere's verify declares them
// (cohereProject), which frames their report on standard output (verifyReportFramed) unless --report names another
// place or standard output is a terminal (verifyArguments). With --help as its one argument the library says what
// verify takes and nothing runs. Beside any other, --help is read as every argument is: the value of a flag that takes
// one, as in --message --help, and refused otherwise (parseIntegrateJobOptions), so no argument reaches the library's
// help with no job to run its steps on. With --preflight-only it is integrateJobPreflightOnly's, which needs none of a
// job's history, scratch or git.
func integrateJob(arguments []string) int {
	if len(arguments) == 1 && arguments[0] == "--help" {
		return steward.Run(cohereProject(nil), append([]string{"verify"}, arguments...), stewardEnvironment())
	}
	optionArguments, reportNamed := withoutReportFlag(arguments)
	// Read from the process as the library reads it (steward.FromProcess), once, before anything is laid.
	process := steward.FromProcess()
	inputs, inputsError := readStewardInputs(process.Variables, process.WorkingDirectory)
	options, parseError := parseIntegrateJobOptions(optionArguments, inputs)
	if parseError == nil && options.PreflightOnly {
		return integrateJobPreflightOnly(options)
	}
	for _, refusal := range []error{inputsError, parseError} {
		if refusal != nil {
			fmt.Fprintf(streams.Errors, "steward: %v\n", refusal)
			return 2
		}
	}
	job, code := startIntegrateJob(options, inputs)
	if job == nil {
		return code
	}
	code = job.runVerify(verifyArguments(arguments, reportNamed, process.StandardOutputIsTerminal))
	job.keepTree()
	// The job's total Loom's job page reads beside its steps (JobSteps.ts), until it reads the report in their place.
	job.sayMarker("step total %s", integrateJobSeconds(time.Since(job.started)))
	job.sayReport(code)
	job.sayDisk("after")
	if code != 0 {
		fmt.Fprintf(streams.Errors, "steward: verify refused after %s, so nothing %s\n",
			integrateJobSeconds(time.Since(job.started)), job.doing())
		return code
	}
	return 0
}

// verifyArguments are what verify hands the library, `verify` and arguments, with `--report Log` (verifyReportFramed)
// before them when reportNamed says they name no --report and terminal says standard output isn't a terminal, so a
// job's log holds the report framed whatever the library's own rule. At a terminal verify hands none, leaving the
// library its default, so a person running verify by hand never has the frames on their screen.
func verifyArguments(arguments []string, reportNamed bool, terminal bool) []string {
	stewardArguments := []string{"verify"}
	if !reportNamed && !terminal {
		stewardArguments = append(stewardArguments, "--report", verifyReportFramed)
	}
	return append(stewardArguments, arguments...)
}

// withoutReportFlag is arguments without the library's --report and its value, `--report <destination>` or
// `--report=<destination>`, which cohere's own options don't take, and whether they named one.
func withoutReportFlag(arguments []string) ([]string, bool) {
	kept := make([]string, 0, len(arguments))
	named := false
	for index := 0; index < len(arguments); index++ {
		switch {
		case arguments[index] == "--report":
			named = true
			index++
		case strings.HasPrefix(arguments[index], "--report="):
			named = true
		default:
			kept = append(kept, arguments[index])
		}
	}
	return kept, named
}

// startIntegrateJob makes the integrate job of options, before any of its steps runs: its git found and first on its
// path, its history and baseline read from inputs, the runner's variables, and verify's own older names (oneValue),
// STEWARD_CACHE held to the cache its tests read (stewardCacheRefusal), its working directory, commit, home, module
// settings and scratch read and checked, its machine read begun beside the steps, and the disk said before. It returns
// the job, or nil and the exit code of why it can't start, having said why.
func startIntegrateJob(options integrateJobOptions, inputs stewardInputs) (*integrateJobRun, int) {
	// The git is found before anything runs one, and its directory goes first on the job's own path, so every git it
	// starts, its own, its packages' and its children's, is that one, and the account's path is otherwise as it was.
	git, integrateJobGitError := integrateJobGit()
	if integrateJobGitError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", integrateJobGitError)
		return nil, 1
	}
	path := filepath.Dir(git) + string(os.PathListSeparator) + os.Getenv("PATH")
	if setError := os.Setenv("PATH", path); setError != nil {
		fmt.Fprintf(streams.Errors, "steward: putting %s first on the integrate job's path: %v\n", filepath.Dir(git),
			setError)
		return nil, 1
	}
	fmt.Fprintf(streams.Errors, "steward: verify runs the git at %s\n", git)
	job := &integrateJobRun{options: options, started: time.Now(), merge: options.Merge, git: git,
		errorStream:    streams.Errors,
		steward:        strings.TrimSpace(os.Getenv(runnerStewardCacheVariable)),
		verdictProgram: verdictCacheProgram()}
	if job.steward != "" && !filepath.IsAbs(job.steward) {
		fmt.Fprintf(streams.Errors, "steward: %s=%q is no directory's whole path\n", runnerStewardCacheVariable,
			job.steward)
		return nil, 2
	}
	if inputs.cache != nil {
		if refusal := stewardCacheRefusal(*inputs.cache); refusal != nil {
			fmt.Fprintf(streams.Errors, "steward: %v\n", refusal)
			return nil, 2
		}
	}
	baseline, baselineError := performanceBaselineSetting(inputs.baseline)
	if baselineError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", baselineError)
		return nil, 2
	}
	job.baseline = baseline
	if job.steward != "" {
		job.say("kept folders in the runner's steward folder, %s, out of go's cache folder", job.steward)
	}
	// The history is refused before anything is laid: with none, the job has no merge of its runner's to judge, and
	// its mirrors borrow it by its whole path. STEWARD_HISTORY names the repository itself, as the library's
	// FirstParent reads it, and integrateJobHistoryVariable the directory holding it as cohere.git, so the two are
	// one value when the first is the second's cohere.git.
	olderHistory := strings.TrimSpace(os.Getenv(integrateJobHistoryVariable))
	if inputs.history == nil && olderHistory == "" {
		fmt.Fprintf(streams.Errors, "steward: verify reads its merge from the history Loom's runner copies "+
			"for the job, and %s is unset, and %s is unset, so nothing is copied\n", steward.VariableHistory,
			integrateJobHistoryVariable)
		return nil, 1
	}
	olderRepository := ""
	if olderHistory != "" {
		if information, statError := os.Stat(filepath.Join(olderHistory, "cohere.git", "objects")); !filepath.IsAbs(
			olderHistory) || statError != nil || !information.IsDir() {
			fmt.Fprintf(streams.Errors, "steward: %s=%q is no directory's whole path holding cohere.git, so "+
				"verify has no history to read its merge from, and nothing is copied\n", integrateJobHistoryVariable,
				olderHistory)
			return nil, 1
		}
		olderRepository = filepath.Join(olderHistory, "cohere.git")
	}
	repository, historyError := onePath(steward.VariableHistory, inputs.history,
		integrateJobHistoryVariable+"'s cohere.git", olderRepository)
	if historyError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", historyError)
		return nil, 2
	}
	// The job's mirrors borrow the history's objects by their directory, so the repository is a bare one, as Loom's
	// runner lays it, and not a checkout's.
	if information, statError := os.Stat(filepath.Join(repository, "objects")); statError != nil ||
		!information.IsDir() {
		fmt.Fprintf(streams.Errors, "steward: %s names no bare repository holding objects, so verify has no "+
			"history to read its merge from, and nothing is copied\n", steward.VariableHistory)
		return nil, 1
	}
	job.historyRepository = repository
	directory, directoryError := os.Getwd()
	if directoryError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading the integrate job's working directory: %v\n", directoryError)
		return nil, 1
	}
	job.directory = directory
	if refusal := readOutsideCopyRefusal(os.Getenv(copyRecordVariable)); refusal != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", refusal)
		return nil, 1
	}
	job.running = strings.TrimSpace(os.Getenv(integrateJobCommitVariable))
	if job.running == "" {
		// Ignored: a working directory with no history has no `HEAD`, which the refusal below says.
		job.running, _ = gitOutput("", "rev-parse", "--verify", "HEAD^{commit}")
	}
	if job.running == "" {
		fmt.Fprintf(streams.Errors, "steward: verify can't tell the commit it runs at: %s is unset, and the "+
			"working directory has no HEAD\n", integrateJobCommitVariable)
		return nil, 1
	}
	if options.Fill {
		// A runner may name the fill's own commit as its candidate, since the contract's candidate is the commit to
		// judge; any other commit would be judged in place of the one the fill runs at, so it is refused.
		if options.FillCandidate != "" && !strings.EqualFold(options.FillCandidate, job.running) {
			fmt.Fprintf(streams.Errors, "steward: %s is %s, and a fill judges the commit it runs at, %s, so it "+
				"takes no other candidate\n", steward.VariableCandidate, options.FillCandidate, job.running)
			return nil, 2
		}
		job.merge = job.running
	}
	if options.Proof != "" {
		job.merge = options.Proof
	}
	home, homeError := os.UserHomeDir()
	if homeError != nil {
		fmt.Fprintf(streams.Errors, "steward: finding the integrate job's home for its scratch: %v\n", homeError)
		return nil, 1
	}
	// The pool hangs from the account's home in the system's user database, never `HOME` (poolHome), so that a gate
	// with a scratch `HOME` still shares the machine's pool. An integrate job runs alone in an account of its own,
	// whose home in that database is /var/empty in Shackler's sandbox (J-5xseq90: "mkdir /var/empty/Library"), so its
	// pool hangs from the job's own home, unless one is named.
	if os.Getenv(homeVariable) == "" {
		if setError := os.Setenv(homeVariable, home); setError != nil {
			fmt.Fprintf(streams.Errors, "steward: hanging the integrate job's pool from its home %s: %v\n", home,
				setError)
			return nil, 1
		}
	}
	// An integrate job has no network, so when Loom hands it a laid module set in `GOMODCACHE`, its own go commands
	// read that set with the proxy and the checksum database off, as its scripts do: the test listing, go vet, the rule
	// CPU budget, the unit isolation, the documentation, cohere's build and cohere's own go children. Each then fails
	// naming a module the set lacks, never waiting on a network it can't reach (#5wj23dd).
	if strings.TrimSpace(os.Getenv("GOMODCACHE")) != "" {
		for _, setting := range [][2]string{{"GOPROXY", "off"}, {"GOSUMDB", "off"}} {
			if setError := os.Setenv(setting[0], setting[1]); setError != nil {
				fmt.Fprintf(streams.Errors, "steward: setting %s=%s for the integrate job's installed modules: %v\n",
					setting[0], setting[1], setError)
				return nil, 1
			}
		}
	}
	job.scratch = filepath.Join(home, integrateJobScratch)
	job.mirrors = filepath.Join(job.scratch, "mirrors")
	job.repository = filepath.Join(job.mirrors, "cohere.git")
	job.tree = filepath.Join(job.scratch, "tree")
	if makeError := os.MkdirAll(job.scratch, 0o755); makeError != nil {
		fmt.Fprintf(streams.Errors, "steward: making the integrate job's scratch: %v\n", makeError)
		return nil, 1
	}
	// Read beside the steps, so its commands, each bounded, swift's among them, are off the job's critical path
	// (#x9a988v); the report waits for it at the end (machineOf).
	machineRead := make(chan *reportMachine, 1)
	job.machineRead = machineRead
	go func() {
		machineRead <- readReportMachine(runtime.GOOS, integrateJobMachineRunner(), machineSwift(filepath.Dir(git)))
	}()
	job.sayDisk("before")
	return job, 0
}

// integrateJobMachineRunner runs the integrate job's reads of its machine, each bounded by machineReadBound: through
// the stand-in integrateJobMachineVariable names, handed the command and its arguments, or each command itself.
func integrateJobMachineRunner() machineRunner {
	bounded := boundedMachineRunner(machineReadBound)
	standIn := strings.TrimSpace(os.Getenv(integrateJobMachineVariable))
	if standIn == "" {
		return bounded
	}
	return func(name string, environment []string, arguments ...string) ([]byte, error) {
		return bounded(standIn, environment, append([]string{name}, arguments...)...)
	}
}

// settingOr is the setting variable holds, or fallback when it holds none.
func settingOr(variable string, fallback string) string {
	if setting := strings.TrimSpace(os.Getenv(variable)); setting != "" {
		return setting
	}
	return fallback
}

// step runs work, the step named name, saying on the account that it starts and, when it passes, what work said of
// it. Its end, seconds and outcome are the library's report's, and a refusal's reason is what work said on the job's
// log. It returns work's exit code, any refusal 1 but the quiet window's 75, which says try again later.
func (job *integrateJobRun) step(name string, work func() (string, int)) int {
	return job.stepReportedAs(name, name, work)
}

// stepReportedAs is step for a step the report names reported, one of reportSteps, though its lines name it name: each
// check is a step of its own (checkStep), and the report's checks step is all of them, its seconds theirs added, since
// Loom's reader takes those six steps alone and refuses a report naming any other.
func (job *integrateJobRun) stepReportedAs(name string, reported string, work func() (string, int)) int {
	// Said the moment the step begins, so a person reading the log sees where the step's lines begin.
	job.say("start %s", name)
	started := time.Now()
	// What the step says of itself is kept, so a red that names no failure says the step's own last lines (stepTail).
	stepOutput := &checkOutput{}
	said, code := "", 0
	job.keepingJobErrors(stepOutput, func() { said, code = work() })
	if job.stepOutputs == nil {
		job.stepOutputs = map[string][]byte{}
	}
	job.stepOutputs[reported] = stepOutput.Bytes()
	elapsed := time.Since(started)
	spent := integrateJobSeconds(elapsed)
	if job.stepSeconds == nil {
		job.stepSeconds = map[string]float64{}
	}
	// Added, since the report's checks step is every check's, before the tests and after them.
	job.stepSeconds[reported] += elapsed.Round(100 * time.Millisecond).Seconds()
	// The step's line Loom's job page builds its timeline from (JobSteps.ts), until the page reads the report's
	// StepEnded in its place.
	job.sayMarker("step %s %s", name, spent)
	if code != 0 {
		// A check names itself, where it refused, so a step recorded already is kept.
		if job.failedStep == nil {
			job.failedStep = &reportFailedStep{Step: reported}
		}
		// The line the job page marks its step Failed by, kept until it reads the report's StepEnded.
		fmt.Fprintf(job.errorStream, "steward: verify step %s refused in %s\n", name, spent)
		streams.Show(job.errorStream)
		if code == quietRefusedExitCode {
			return code
		}
		return 1
	}
	job.steps = append(job.steps, name+" "+spent)
	job.say("%s %s", name, said)
	return 0
}

// integrateJobSeconds is a step's time as its line says it, in seconds to a tenth.
func integrateJobSeconds(spent time.Duration) string {
	return fmt.Sprintf("%.1fs", spent.Seconds())
}

// preflight reaches the merge in the integrate job's mirrors (reachMerge), reads it, refuses one whose first parent
// isn't the commit the job runs at, and runs integrateJobPreflight on its parents.
func (job *integrateJobRun) preflight() (string, int) {
	if code := job.reachMerge(); code != 0 {
		return "", code
	}
	// The merge's parents are read from the history itself, as reachMerge read the merge.
	parents, parentsError := job.historyGit("rev-list", "--parents", "-n", "1", job.merge)
	fields := strings.Fields(parents)
	if parentsError != nil || len(fields) != 3 {
		fmt.Fprintf(job.errorStream, "steward: %s holds no merge %s of two parents (%v)\n", job.historyRepository,
			job.merge, parentsError)
		return "", 1
	}
	if fields[1] != job.running {
		fmt.Fprintf(job.errorStream, "steward: the merge %s is onto %s, and this job runs at %s, so its code "+
			"wouldn't be the main it judges\n", shortCommit(job.merge), shortCommit(fields[1]),
			shortCommit(job.running))
		return "", 1
	}
	job.base, job.candidate = fields[1], fields[2]
	job.sayHistoryCount()
	message := job.options.Message
	if message == "" {
		// On the PR road no --message is given, and GitHub's merge group commit carries the pull request's title.
		mergeMessage, messageError := gitOutput(job.repository, "log", "-1", "--format=%B", job.merge)
		if messageError != nil {
			fmt.Fprintf(job.errorStream, "steward: reading the merge's message: %v\n", messageError)
			return "", 1
		}
		title, refusal := pullRequestTitle(mergeMessage, job.options.Task)
		if refusal != "" {
			fmt.Fprintf(job.errorStream, "steward: %s\n", refusal)
			return "", 1
		}
		message = title
	}
	commits, subject, refusal, preflightError := integrateJobPreflight(job.repository, job.running, job.candidate,
		job.merge, landingOptions{Task: job.options.Task, Message: message})
	if preflightError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", preflightError)
		return "", 1
	}
	if refusal != "" {
		fmt.Fprintf(job.errorStream, "steward: %s\n", refusal)
		return "", 1
	}
	if code := job.nameSwiftResolved(); code != 0 {
		return "", code
	}
	job.commits, job.subject = commits, subject
	return subject + ", " + shortCommit(job.candidate) + " merged onto main at " + shortCommit(job.running) + " as " +
		shortCommit(job.merge), 0
}

// fillPreflight is a fill's first step: the commit the job runs at reached in the mirrors as a merge is (reachMerge),
// and of integrateJobPreflight's checks the one that reads only the tree, its submodules recorded as gitlinks
// (checkGitlinks), and the laid set its tests build cohere-swift from (nameSwiftResolved). The rest judge a candidate,
// and a fill has none, main's tip being already landed: the merge's two parents, main holding the candidate
// (heldByMain), the commits' subjects and their task, and the landing's subject and --message.
func (job *integrateJobRun) fillPreflight() (string, int) {
	if code := job.reachMerge(); code != 0 {
		return "", code
	}
	if checkGitlinksError := checkGitlinks(job.repository, job.merge); checkGitlinksError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", checkGitlinksError)
		return "", 1
	}
	if code := job.nameSwiftResolved(); code != 0 {
		return "", code
	}
	return "main at " + shortCommit(job.merge) + ", no candidate to judge", 0
}

// reachMerge lays the integrate job's mirrors, borrowing the history Loom's runner laid for the job first
// (makeIntegrateJobMirrors), carries the history's shallow file, refuses unless the history itself holds what it
// judges, the merge or a fill's commit, keeps it on a ref of the job's own, so the tree laid from it is never left
// dangling, and reads its tree.
func (job *integrateJobRun) reachMerge() int {
	// TypeScript borrows the history's moved pin, laid as TypeScript.git beside the history's repository, and the
	// job's own laid TypeScript, main's pin, and only when the job's own can't be found the house's mirror, for the
	// measurement's reference's pin (integrateJobHouseMirrors).
	house := settingOr(integrateJobHouseMirrorsVariable, integrateJobHouseMirrors)
	typeScriptObjects := []string{filepath.Join(filepath.Dir(job.historyRepository), "TypeScript.git", "objects")}
	ownObjects, ownObjectsError := copiedTypeScriptObjects(job.directory)
	if ownObjectsError != nil {
		fmt.Fprintf(job.errorStream, "steward: reading the job's own copied TypeScript: %v\n", ownObjectsError)
		return 1
	}
	if ownObjects == "" {
		ownObjects = filepath.Join(house, "TypeScript.git", "objects")
	}
	typeScriptObjects = append(typeScriptObjects, ownObjects)
	job.typeScriptStores = typeScriptObjects
	if mirrorsError := makeIntegrateJobMirrors(job.mirrors, []string{filepath.Join(job.historyRepository, "objects"),
		filepath.Join(house, "cohere.git", "objects")}, typeScriptObjects); mirrorsError != nil {
		fmt.Fprintf(job.errorStream, "steward: making the integrate job's mirrors in %s: %v\n", job.mirrors,
			mirrorsError)
		return 1
	}
	if shallowError := carryShallow(job.historyRepository, filepath.Join(job.mirrors,
		"cohere.git")); shallowError != nil {
		fmt.Fprintf(job.errorStream, "steward: carrying the history's shallow file: %v\n", shallowError)
		return 1
	}
	// What it judges is checked in the history itself, never through the job's repository, whose house objects could
	// vouch for a commit the runner never laid. The history is root's, and git refuses another owner's repository
	// unless safe.directory names it, as it is named here, symlinks resolved as git resolves the path.
	if _, lookError := job.historyGit("cat-file", "-e", job.merge+"^{commit}"); lookError != nil {
		judged := "merge " + job.merge + " of two parents"
		if job.options.Fill {
			judged = "commit " + job.merge
		}
		fmt.Fprintf(job.errorStream, "steward: %s holds no %s (%v)\n", job.historyRepository,
			judged, lookError)
		return 1
	}
	if _, updateError := gitOutput(
		job.repository,
		"update-ref",
		"refs/integrate-job/merge",
		job.merge,
	); updateError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", updateError)
		return 1
	}
	mergeTree, treeError := gitOutput(job.repository, "rev-parse", job.merge+"^{tree}")
	if treeError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", treeError)
		return 1
	}
	job.mergeTree = mergeTree
	return 0
}

// historyGit runs git in the job's history, its cohere.git, which is root's (trustedGit).
func (job *integrateJobRun) historyGit(arguments ...string) (string, error) {
	return trustedGit(job.historyRepository, arguments...)
}

// trustedGit runs git in repository, which another account may own, as the history and the house's mirrors are: git
// refuses another owner's repository unless safe.directory names it, so it is named for this one call, symlinks
// resolved as git resolves the path.
func trustedGit(repository string, arguments ...string) (string, error) {
	trusted := repository
	if resolved, resolveError := filepath.EvalSymlinks(repository); resolveError == nil {
		trusted = resolved
	}
	return gitOutput(repository, append([]string{"-c", "safe.directory=" + trusted}, arguments...)...)
}

// integrateJobPreflight is the integrate job's first step, every refusal it can make without a gate, in seconds: what
// head brings to main at mainCommit, merged as merge, and the landing's subject as options make it, or the refusal in
// words a submitter can act on, or the error of a git it couldn't read with.
//
// Its checks: main already holding head (heldByMain, held.go); the subjects of the commits it brings, its task and the
// landing's subject (commit_message.go); and the merge recording each submodule as a gitlink (check_gitlinks.go).
func integrateJobPreflight(
	repository string,
	mainCommit string,
	head string,
	merge string,
	options landingOptions,
) ([]branchCommit, string, string, error) {
	commits, branchCommitsError := branchCommits(repository, mainCommit, head)
	if branchCommitsError != nil {
		return nil, "", "", branchCommitsError
	}
	tree, treeError := gitOutput(repository, "rev-parse", merge+"^{tree}")
	if treeError != nil {
		return nil, "", "", treeError
	}
	held, heldError := heldByMain(repository, mainCommit, head, tree)
	if heldError != nil {
		return nil, "", "", fmt.Errorf("reading whether main holds %s: %w", shortCommit(head), heldError)
	}
	if held != "" {
		return nil, "", "nothing to integrate, and no gate runs: " + held, nil
	}
	vocabulary, subjectVocabularyError := subjectVocabulary(repository, head)
	if subjectVocabularyError != nil {
		return nil, "", "", subjectVocabularyError
	}
	if checkSubjectsError := checkSubjects(commits, vocabulary); checkSubjectsError != nil {
		return nil, "", checkSubjectsError.Error(), nil
	}
	task, landingTaskError := landingTask(commits, options.Task)
	if landingTaskError != nil {
		return nil, "", landingTaskError.Error(), nil
	}
	subject, landingSubjectError := landingSubject(commits, task, options.Message)
	if landingSubjectError != nil {
		return nil, "", landingSubjectError.Error(), nil
	}
	if checkGitlinksError := checkGitlinks(repository, merge); checkGitlinksError != nil {
		return nil, "", checkGitlinksError.Error(), nil
	}
	return commits, subject, "", nil
}

// pullRequestMergeSubject is the first line GitHub writes on a merge group's commit, naming the pull request it merges.
var pullRequestMergeSubject = regexp.MustCompile(`^Merge pull request #([0-9]+) from \S+$`)

// pullRequestTaskSuffix is the task a pull request's title names at its end, `(#<id>)`, as Zach's check holds every
// title to.
var pullRequestTaskSuffix = regexp.MustCompile(`\s*\(#([0-9a-z]+)\)$`)

// pullRequestTitleAllowed is the punctuation a pull request's title may carry into a landing's subject beside letters,
// digits and spaces (Loom's ruling as the trust seat on #hq61wfg).
const pullRequestTitleAllowed = ",.:;()'/_-+"

// pullRequestTitle is what landed, read from message, a merge's whole message, when it is a merge group's commit:
// GitHub's `Merge pull request #<n> from <branch>`, a blank line, then the pull request's title (#hq61wfg, Jobs' road
// as Loom ruled it). The title's trailing `(#<task>)` is dropped once it names task, the one --task says, and the rest
// is held to one line of letters, digits, spaces and pullRequestTitleAllowed, then cut at a word so that `Land
// #<task>: <title>` fits subjectLimit. A message of no merge group is no title, empty and no refusal, and the landing
// says what landed as before. A title that breaks a rule is refused naming the pull request's number and the rule,
// never its words, since a title is anyone's text; and it is only ever read as a value, never through a shell.
func pullRequestTitle(message string, task string) (string, string) {
	lines := strings.Split(strings.TrimRight(message, "\n"), "\n")
	named := pullRequestMergeSubject.FindStringSubmatch(lines[0])
	if named == nil {
		return "", ""
	}
	number := named[1]
	if len(lines) != 3 || lines[1] != "" {
		return "", fmt.Sprintf("pull request #%s's merge carries %d lines, not its subject, a blank line and its "+
			"title, so its title can't be read", number, len(lines))
	}
	title := strings.TrimSpace(lines[2])
	if suffix := pullRequestTaskSuffix.FindStringSubmatch(title); suffix != nil {
		if suffix[1] != task {
			return "", fmt.Sprintf("pull request #%s's title names a task that isn't #%s, the one this job judges",
				number, task)
		}
		title = strings.TrimSpace(strings.TrimSuffix(title, suffix[0]))
	}
	for offset, character := range title {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || character == ' ' ||
			strings.ContainsRune(pullRequestTitleAllowed, character) {
			continue
		}
		return "", fmt.Sprintf("pull request #%s's title holds a character outside letters, digits, spaces and %s at "+
			"byte %d, so it's refused and its words aren't repeated", number, pullRequestTitleAllowed, offset)
	}
	if title == "" {
		return "", fmt.Sprintf("pull request #%s's title says nothing beside its task", number)
	}
	room := subjectLimit - len([]rune("Land #"+task+": "))
	if words := strings.Fields(title); len([]rune(title)) > room {
		cut := ""
		for _, word := range words {
			if len([]rune(cut))+1+len([]rune(word)) > room && cut != "" {
				break
			}
			cut = strings.TrimSpace(cut + " " + word)
		}
		title = cut
	}
	if len([]rune(title)) > room {
		return "", fmt.Sprintf("pull request #%s's title opens with a word too long for the landing's subject's %d "+
			"characters", number, subjectLimit)
	}
	return title, ""
}

// sayHistoryCount says how many commits the history Loom's runner laid holds from main to the candidate, `rev-list
// --count` read in the history itself, beside the pull request the merge group's commit names, so one line of the log
// holds the runner's history to GitHub's own count for that pull request (#tbtmxpd, Machines' read-back of
// adamic-loom 0.8.1565, which lays a pull request that merged main whole). The job has no network, so GitHub's count
// is the reader's to read beside it. A count or a subject that can't be read is said, never a refusal: the line checks
// the runner, and the job's verdict doesn't rest on it.
func (job *integrateJobRun) sayHistoryCount() {
	pullRequest := "its merge names no pull request"
	subject, subjectError := gitOutput(job.repository, "log", "-1", "--format=%s", job.merge)
	if subjectError != nil {
		pullRequest = fmt.Sprintf("its merge's subject unread: %v", subjectError)
	} else if found := pullRequestMergeSubject.FindStringSubmatch(subject); found != nil {
		pullRequest = "for pull request #" + found[1]
	}
	count, countError := job.historyGit("rev-list", "--count", job.running+".."+job.candidate)
	if countError != nil {
		job.say("history commits unread from main %s to %s in %s: %v, %s", shortCommit(job.running),
			shortCommit(job.candidate), job.historyRepository, countError, pullRequest)
		return
	}
	job.say("history commits %s from main %s to %s, rev-list --count in %s, %s", count, shortCommit(job.running),
		shortCommit(job.candidate), job.historyRepository, pullRequest)
}

// copyTree lays the merge's tree under the integrate job's scratch, a worktree of its own cohere.git, borrowing the
// history, with its TypeScript at the pin it records, every tracked file's time its content's (treestamp.Stamp). The
// working files the job before kept (restoreKeptTree) are given a fresh checkout's `.git`, hashed against the merge,
// only what differs written and stamped, and proven the merge's (moveKeptTree); with none kept, or any doubt of what
// was kept, the tree is laid afresh, the account saying why. Either way one account line says each part's seconds.
func (job *integrateJobRun) copyTree() (string, int) {
	typeScript, pathError := typescript_submodule.PathAt(job.repository, job.merge)
	if pathError != nil {
		fmt.Fprintf(job.errorStream, "steward: reading where the merge holds TypeScript: %v\n", pathError)
		return "", 1
	}
	// Checked in the merge's tree before anything is laid, or kept at the job's end (laid): the path must name a
	// gitlink through real directories, none beside a name it collides with in case (compilerPin).
	pin, placeError := compilerPin(job.repository, job.merge, typeScript)
	if placeError != nil {
		fmt.Fprintf(job.errorStream, "steward: the merge's TypeScript at %s can't be copied: %v\n", typeScript,
			placeError)
		return "", 1
	}
	job.typeScript = typeScript
	// Checked before either road lays anything, the kept tree's or a fresh one, so a pin the runner didn't hand is said
	// as its gap, never as git's refusal of a reference midway through a lay.
	if pin != "" {
		if gap := job.typeScriptPinGap(pin); gap != "" {
			fmt.Fprintf(job.errorStream, "steward: %s\n", gap)
			return "", 1
		}
	}
	job.copied = true
	times := &copyTimes{}
	restored, doubt := job.restoreKeptTree(times)
	if restored {
		said, moveDoubt := job.moveKeptTree(pin, times)
		if moveDoubt == "" {
			job.say("copy parts %s", times)
			return said, 0
		}
		doubt = moveDoubt
	}
	job.say("copy afresh: %s", doubt)
	if discardError := times.timed("discard", job.discardTree); discardError != nil {
		fmt.Fprintf(job.errorStream, "steward: copying the merge's tree at %s: %v\n", job.tree, discardError)
		return "", 1
	}
	if addError := times.timed("worktree", func() error {
		if output, addError := gitCombined(job.repository, "worktree", "add", "--quiet", "--force", "--detach",
			job.tree, job.merge); addError != nil {
			return fmt.Errorf("%w\n%s", addError, output)
		}
		return nil
	}); addError != nil {
		fmt.Fprintf(job.errorStream, "steward: copying the merge's tree at %s: %v\n", job.tree, addError)
		return "", 1
	}
	if pin != "" {
		if copyError := times.timed("TypeScript", func() error {
			return copyTypeScript(filepath.Join(job.mirrors, "TypeScript.git"), job.tree, job.typeScript, pin)
		}); copyError != nil {
			fmt.Fprintf(job.errorStream, "steward: copying TypeScript at %s: %v\n", shortCommit(pin), copyError)
			return "", 1
		}
	}
	if checkSubmodulesError := times.timed("submodules", func() error {
		return checkSubmodules(job.tree)
	}); checkSubmodulesError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", checkSubmodulesError)
		return "", 1
	}
	// Every tracked file's time is its content's (treestamp.Stamp), so a test whose inputs this merge didn't change
	// replays from the Go cache in a job that laid the tree fresh (#e94a6r4).
	left := []string{}
	if stampError := times.timed("stamp", func() (stampError error) {
		left, stampError = job.stampCopiedTrees(pin)
		return stampError
	}); stampError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", stampError)
		return "", 1
	}
	job.say("copy parts %s", times)
	said := shortCommit(job.merge) + " at " + job.tree + ", copied afresh, its times by content"
	if len(left) > 0 {
		said += fmt.Sprintf(" but for %d that differ from its HEAD, left their own: %s", len(left),
			strings.Join(left, ", "))
	}
	return said, 0
}

// typeScriptPinGap is empty when the job's TypeScript.git reaches pin's commit through the stores it borrows
// (reachMerge), git following each store's own alternates on, as a history that borrows the house's mirror is laid. Or
// else it is the gap naming pin and each store with whether it exists: Loom's runner lays the pin in those stores at a
// job's start (#qt2bbyx, road (ii)), so a pin held by none is the road's to fix and never a red of the merge.
func (job *integrateJobRun) typeScriptPinGap(pin string) string {
	_, lookError := gitOutput(filepath.Join(job.mirrors, "TypeScript.git"), "cat-file", "-e", pin+"^{commit}")
	if lookError == nil {
		return ""
	}
	stores := []string{}
	for _, store := range job.typeScriptStores {
		held := "missing"
		if information, statError := os.Stat(store); statError == nil && information.IsDir() {
			held = "present"
		}
		stores = append(stores, store+" ("+held+")")
	}
	return fmt.Sprintf("the merge's TypeScript pin %s is in none of the object stores the job's TypeScript.git "+
		"borrows: %s (cat-file: %v). Loom's runner copies the pin there at the job's start (#qt2bbyx), so this is the "+
		"road's to fix and never a red of this merge", pin, strings.Join(stores, ", "), lookError)
}

// copiedTrees are the trees the lay checks out and stamps: the merge's, and its TypeScript beneath it when the merge
// pins one.
func (job *integrateJobRun) copiedTrees(pin string) []string {
	trees := []string{job.tree}
	if pin != "" {
		trees = append(trees, job.typeScriptPlace())
	}
	return trees
}

// carryShallow copies history's shallow file, where its commits stop (Machines' layout on #tbtmxpd), into repository,
// the job's own cohere.git, which borrows the history's objects: without it a fetch of the merge out of repository
// walks past the history's end into main's parents, which no object here holds. A history with none leaves repository
// with none either, so a shallow file an earlier job left in the kept repository never outlives the history it came
// from.
func carryShallow(history string, repository string) error {
	shallow, readError := os.ReadFile(filepath.Join(history, "shallow"))
	if errors.Is(readError, fs.ErrNotExist) {
		if removeError := os.Remove(filepath.Join(repository, "shallow")); removeError != nil &&
			!errors.Is(removeError, fs.ErrNotExist) {
			return removeError
		}
		return nil
	}
	if readError != nil {
		return readError
	}
	return os.WriteFile(filepath.Join(repository, "shallow"), shallow, 0o644)
}

// makeIntegrateJobMirrors makes the mirrors the integrate job's scripts read in place of the house's (macBoxMirrors),
// in directory: cohere.git, a bare repository borrowing each of cohereObjects that exists, in order, through git's
// alternates, and TypeScript.git, borrowing each of typeScriptObjects that exists. Nothing is copied. Both are kept
// across jobs, and each job writes their borrowing anew. The history is the job's and read-only to it, so the scripts
// fetch and lay from these, which the job owns, and never from the history itself.
func makeIntegrateJobMirrors(directory string, cohereObjects []string, typeScriptObjects []string) error {
	for name, objects := range map[string][]string{"cohere.git": cohereObjects, "TypeScript.git": typeScriptObjects} {
		repository := filepath.Join(directory, name)
		if _, statError := os.Stat(filepath.Join(repository, "HEAD")); statError != nil {
			if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
				return makeError
			}
			if output, initError := gitCombined(directory, "init", "-q", "--bare", repository); initError != nil {
				return fmt.Errorf("git init --bare %s: %w: %s", repository, initError, output)
			}
		}
		existing := []string{}
		for _, borrowedObjects := range objects {
			if information, statError := os.Stat(borrowedObjects); statError == nil && information.IsDir() {
				existing = append(existing, borrowedObjects)
			}
		}
		if name == "cohere.git" && len(existing) == 0 {
			return fmt.Errorf("there are no cohere objects to borrow at %s", strings.Join(cohereObjects, " or "))
		}
		alternates := filepath.Join(repository, "objects", "info", "alternates")
		if makeError := os.MkdirAll(filepath.Dir(alternates), 0o755); makeError != nil {
			return makeError
		}
		contents := ""
		if len(existing) > 0 {
			contents = strings.Join(existing, "\n") + "\n"
		}
		if writeError := os.WriteFile(alternates, []byte(contents), 0o644); writeError != nil {
			return writeError
		}
	}
	return nil
}

// copiedTypeScriptObjects is the objects directory of the TypeScript the runner laid in the job's own tree, directory,
// at main's pin, where the tree's own `.gitmodules` file names it (typescript_submodule.InDirectory), or empty when it
// laid none there. Its `.git` is read as git reads it, a directory or a file naming one (`gitdir: <path>`, relative to
// the checkout), and the common directory a `commondir` names, without running a git there: the checkout may be
// another account's, which git would refuse as dubious.
func copiedTypeScriptObjects(directory string) (string, error) {
	typeScript, pathError := typescript_submodule.InDirectory(directory)
	if pathError != nil {
		return "", pathError
	}
	checkout := filepath.Join(directory, filepath.FromSlash(typeScript))
	dotGit := filepath.Join(checkout, ".git")
	information, statError := os.Stat(dotGit)
	if errors.Is(statError, os.ErrNotExist) {
		return "", nil
	}
	if statError != nil {
		return "", statError
	}
	gitDirectory := dotGit
	if !information.IsDir() {
		contents, readError := os.ReadFile(dotGit)
		if readError != nil {
			return "", readError
		}
		named, found := strings.CutPrefix(strings.TrimSpace(string(contents)), "gitdir: ")
		if !found || named == "" {
			return "", fmt.Errorf("%s names no git directory", dotGit)
		}
		gitDirectory = named
		if !filepath.IsAbs(gitDirectory) {
			gitDirectory = filepath.Join(checkout, gitDirectory)
		}
	}
	common := gitDirectory
	// Ignored: a git directory with no commondir is its own common directory.
	if named, readError := os.ReadFile(filepath.Join(gitDirectory, "commondir")); readError == nil {
		common = strings.TrimSpace(string(named))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitDirectory, common)
		}
	}
	objects := filepath.Clean(filepath.Join(common, "objects"))
	if objectsInformation, objectsError := os.Stat(objects); objectsError != nil || !objectsInformation.IsDir() {
		return "", fmt.Errorf("%s's git directory holds no objects at %s", checkout, objects)
	}
	return objects, nil
}

// measuredSource is the command the measurement builds and times, and measuredAlso what it reads beyond the Go it is
// built from: the TypeScript pin, whose shims it links through the workspace, and the Swift engine, which the cold and
// warm rows can run, each compared whole.
const measuredSource = "command/cohere"

var measuredAlso = []string{typescript_submodule.Path, "swift_language"}

// measure measures the merge here, before any test runs (#6ex523f): performanceScript, handed the reference as
// performanceReferenceIn resolves it and the baseline's binary's sha256 when baselineBinary trusts it, through the
// integrate job's own bash, read as a landing on the gap reads it, and its record kept on job.record for landingLines
// to print once the checks pass. A merge that builds the baseline's binary times nothing, and its record says it
// skipped. A tree with no cohere to measure, which cohere's own never is, has no record.
func (job *integrateJobRun) measure() (string, int) {
	said, measurable, code := cohereToMeasure(gitOutput, job.repository, job.merge)
	if !measurable {
		job.measured = said
		return said, code
	}
	baseline := readPerformanceBaseline(job.baseline)
	// Nothing the measured binary is built from changed since main, so it is main's binary, already measured or skipped
	// on main's own landing, and nothing is built or timed (#0g9pbgt). This reads git alone, so it needs no baseline:
	// the baseline's own same-binary skip below never fired on Shackler, since none was handed and a record vouches for
	// its binary only when taken quiet, which she rarely is (J-ttynkm3 timed 115 s for a test-only change).
	if differs := buildInputsDiffer(job.repository, job.merge+"^1", job.merge, measuredSource, measuredAlso,
		"the measured cohere", true); differs == "" {
		record := performanceFile{
			Schema:     performanceSchema,
			Commit:     job.merge,
			Parent:     job.running,
			MeasuredAt: time.Now().UTC().Format(time.RFC3339),
			Skipped: fmt.Sprintf("nothing the measured cohere is built from changed since %s: the packages "+
				"command/cohere reaches, the module files, %s", shortCommit(job.running), strings.Join(measuredAlso,
				" and ")),
			Machine: performanceMachine{Name: performanceBox},
			Against: baselineAgainst(baseline),
		}
		said := "Not measured: " + record.Skipped + ", so it is main's binary."
		job.record, job.measured, job.measuredAs = &record, said, "MainsBinary"
		return said, 0
	}
	// The reference's tag is read in the history alone, where Loom's runner lays it held to the tag object's sha
	// (#kc2fw7y), and the commit it peels to in the job's own cohere.git, which borrows the history. A history without
	// it is the road's gap.
	reference, refusal := performanceReferenceIn(trustedGit, job.repository, []performanceStore{
		{name: "the job's history", repository: job.historyRepository},
	}, "Loom's runner owes copying it there (#kc2fw7y), which is the road's to fix and never a red of this merge")
	if refusal != "" {
		fmt.Fprintf(job.errorStream, "steward: %s\n", refusal)
		return "", 1
	}
	// A baseline whose binary can't be trusted, missing, unread, skipped, loaded or another box's, hands none, so the
	// script measures, and the note says why it compares with nothing.
	mainBinary := baselineBinary(baseline)
	script, scriptError := withIntegrateJobMirrors(performanceScript, job.mirrors)
	if scriptError == nil {
		// The integrate job's own setting, so the script reads the module set Loom laid for the job offline.
		script, scriptError = replacedOnce(script, integrateJobLine, integrateJobSetting)
	}
	if scriptError == nil {
		script, scriptError = withIntegrateJobGit(script, performancePathLine, job.git)
	}
	if scriptError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", scriptError)
		return "", 1
	}
	started := time.Now()
	output, runError := runIntegrateJobScript(job.scratch, script, performanceArguments(job.merge, job.typeScript,
		reference, mainBinary), os.Environ(), job.errorStream)
	record, measured, measureCode := landMeasurement(job.merge, job.running, baseline,
		performanceTaken{output: output, runError: runError, started: started, mainBinary: mainBinary,
			reference: reference.commit})
	if measureCode != 0 {
		return "", measureCode
	}
	job.record, job.measured = &record, measured
	switch {
	case record.Measured:
		job.measuredAs = "Measured"
	case strings.HasPrefix(record.Skipped, performanceBox+" wasn't quiet"):
		job.measuredAs = "NotQuiet"
	default:
		job.measuredAs = "MainsBinary"
	}
	return measured, 0
}

// gatedPackages are what the integrate job's build and tests each run on the laid tree: the modules it gates, the race
// tokens, and the packages go lists of the modules, by import path, with each race token's.
type gatedPackages struct {
	covered project.Workspace
	races   []string
	listing gateListing
}

// gatePackages reads gatedPackages of the laid tree, go listing them in environment. The build and the tests each read
// them from the one tree the lay laid, so the build compiles the packages the tests run. When it can't, it says why,
// ending on nothing, what its refusal leaves undone, and returns a refusal's exit code.
func (job *integrateJobRun) gatePackages(environment []string, nothing string) (gatedPackages, int) {
	covered, readGatedWorkspaceError := readGatedWorkspace(job.tree)
	if readGatedWorkspaceError != nil {
		fmt.Fprintf(job.errorStream, "steward: reading the modules to gate: %v\n", readGatedWorkspaceError)
		return gatedPackages{}, 1
	}
	races := racePatterns(job.tree)
	listing, listError := listGatePackages(job.tree, covered.Patterns(), races, environment)
	if listError != nil {
		fmt.Fprintf(job.errorStream, "steward: the gate's packages couldn't be listed, %s: %v\n", nothing,
			listError)
		return gatedPackages{}, 1
	}
	if len(listing.packages) == 0 {
		fmt.Fprintf(job.errorStream, "steward: the gate's patterns list no package, %s\n", nothing)
		return gatedPackages{}, 1
	}
	return gatedPackages{covered: covered, races: races, listing: listing}, 0
}

// testWork is the folder each go test of the tests' script keeps its work directory in, its test log among it, emptied
// before and after the tests (gotest.TestReads).
func (job *integrateJobRun) testWork() string {
	return filepath.Join(job.scratch, "test-work")
}

// gateScript is macBoxScript as the integrate job runs it, its build and its tests alike, so the build's compiles are
// keyed in the tests' own environment and the tests find them (#kyrtfvq): the tree the lay stamped, each go test's work
// directory kept in testWork, the integrate job's own setting, the tests' Go cache in the runner's steward folder when
// one is declared, the integrate job's git first on its path, and, when the job hands one, the recorded runs through
// the runner's go-test verb (throughGoTestVerb).
func (job *integrateJobRun) gateScript() (string, error) {
	// The tree the lay stamped by content, so the tests read the times the cache keyed them on (#ntrewm3).
	script, scriptError := replacedOnce(macBoxScript, macBoxCopiedTreeLine, "copiedTree="+shellQuoted(job.tree))
	if scriptError == nil {
		script, scriptError = replacedOnce(script, macBoxTestWorkLine, "testWork="+shellQuoted(job.testWork()))
	}
	if scriptError == nil {
		// The integrate job's own setting, so the gate reads the module set Loom laid for the job offline, and the
		// runner's Go cache.
		script, scriptError = replacedOnce(script, integrateJobLine, integrateJobSetting)
	}
	if scriptError == nil && job.steward != "" {
		// The tests' Go cache in the folder the runner keeps, never the scratch it empties
		// (macBoxTestsGoCacheHomeLine).
		script, scriptError = replacedOnce(script, macBoxTestsGoCacheHomeLine,
			"testsGoCacheHome="+shellQuoted(job.steward))
	}
	if scriptError == nil {
		script, scriptError = withIntegrateJobGit(script, sharedBoxPathLine, job.git)
	}
	if scriptError == nil && job.goTestRunner != "" {
		// The recorded runs through the runner's go-test verb, once the preflight held the work to the merge
		// (workHeldToMerge); with no verb the script is the one every other road runs, byte for byte.
		script, scriptError = throughGoTestVerb(script, job.goTestRunner)
	}
	return script, scriptError
}

// buildScript is the tests' own script (gateScript) in its build mode, which compiles what they will run and tests
// nothing (macBoxBuildOnlySetting).
func (job *integrateJobRun) buildScript() (string, error) {
	script, scriptError := job.gateScript()
	if scriptError != nil {
		return "", scriptError
	}
	return replacedOnce(script, macBoxBuildOnlyLine, macBoxBuildOnlySetting)
}

// typeScriptPin is the TypeScript pin the merge records at the path its `.gitmodules` names (job.typeScript, read by
// the lay), empty for a tree with no TypeScript gitlink.
func (job *integrateJobRun) typeScriptPin() string {
	// Before the lay has read the path there is none to read at, and `<merge>:` alone would name the merge's tree.
	if job.typeScript == "" {
		return ""
	}
	// Ignored: a tree with no TypeScript gitlink needs no pin, and the script skips an empty one.
	pin, _ := gitOutput(job.repository, "rev-parse", "--verify", "--quiet", job.merge+":"+job.typeScript)
	return pin
}

// gateArguments are what the integrate job hands macBoxScript, its build and its tests alike: the merge, its
// TypeScript pin, pin, the race tokens comma-separated, where the merge holds TypeScript (job.typeScript, read and
// checked by the lay, so the script reads no path of its own), and the packages, by import path.
func (job *integrateJobRun) gateArguments(gated gatedPackages, pin string) []string {
	return append([]string{job.merge, pin, strings.Join(gated.races, ","), job.typeScript}, gated.listing.packages...)
}

// build compiles everything the tests will run before any test does (#kyrtfvq, Kirk's ask), so a run's account shows
// its compiling apart from its testing: macBoxScript in its build mode (macBoxBuildOnlySetting), handed what the tests
// are handed, in their environment, with their flags and on their Go cache, runs `go list -export -deps -test` of the
// packages and `go list -race -export -deps -test` of the race tokens' packages, and tests nothing. The tests then
// find every package and test variant compiled, and compile only each test main, which go compiles anew every run,
// before they link and run. It runs outside the pool token, as the measurement after it does: its listing is the
// tests' own of the same tree, and the script reads none of the token's environment. A package that doesn't compile
// refuses the step in go's own words.
func (job *integrateJobRun) build() (string, int) {
	gated, code := job.gatePackages(gateEnvironment(os.Environ()), "so nothing was built")
	if code != 0 {
		return "", code
	}
	script, scriptError := job.buildScript()
	if scriptError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", scriptError)
		return "", 1
	}
	fmt.Fprintf(job.errorStream, "steward: building %s here, %d packages, %s\n", shortCommit(job.merge),
		len(gated.listing.packages), job.cacheSaid())
	streams.Show(job.errorStream)
	// The job's own environment: the build compiles every test binary and runs none, so it reads no toolchain of the
	// tests' (withTestsSwiftToolchain).
	output, runError := runIntegrateJobScript(job.scratch, script, job.gateArguments(gated, job.typeScriptPin()),
		os.Environ(), job.errorStream)
	built, refused := "", ""
	goSaid := []string{}
	for _, line := range strings.Split(strings.TrimRight(string(output), "\n"), "\n") {
		if words, found := strings.CutPrefix(line, boxBuiltMarker); found {
			built = words
			continue
		}
		if words, found := strings.CutPrefix(line, sharedBoxRefusedMarker); found {
			refused = words
			continue
		}
		// The script's own lines open with its marker's word, and every other line is go's.
		if !strings.HasPrefix(line, "steward-gate: ") && strings.TrimSpace(line) != "" {
			goSaid = append(goSaid, line)
		}
	}
	if runError != nil || built == "" {
		if refused == "" {
			refused = "it ended (" + describeEnd(runError) + ") and never said what it built"
		}
		fmt.Fprintf(job.errorStream, "steward: the build of %s refused, so no test ran: %s\n",
			shortCommit(job.merge), refused)
		if len(goSaid) > 0 {
			fmt.Fprintf(job.errorStream, "%s\n", strings.Join(goSaid, "\n"))
		}
		return "", 1
	}
	return built, 0
}

// tests runs the module's tests here as a gate box runs them: macBoxScript, handed the packages the laid tree lists,
// through the integrate job's own bash, its mirrors the integrate job's and its Go cache the one the runner shares or
// declared, its parts beside each other or one after another as forecastTests says, and reads the run as a gate box's
// (readBoxRun, verdictLine). share is a step's environment, a pool token's or the whole box's.
func (job *integrateJobRun) tests(share func(string) []string) (string, int) {
	// Where the step's time goes, said on every way out once the tree is given back (testsPhases, #8p2wqhg).
	phases := newTestsPhases()
	defer phases.say(job)
	phases.enter("listing")
	gated, code := job.gatePackages(gateEnvironment(share("the test listing")), "so no test ran")
	if code != 0 {
		return "", code
	}
	phases.enter(testsRestPhase)
	reportWorkspace(gated.covered, job.errorStream)
	// Each go test's work directory, its test log among it, kept in one folder emptied before and set aside after
	// (gotest.TestReads, setAsideLeftovers), and what a job killed before its end left aside removed first.
	testWork := job.testWork()
	job.removeLeftLeftovers()
	script, scriptError := job.gateScript()
	if scriptError == nil {
		scriptError = errors.Join(os.RemoveAll(testWork), os.MkdirAll(testWork, 0o755))
	}
	if scriptError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", scriptError)
		return "", 1
	}
	pin := job.typeScriptPin()
	// The whole tree readers leave the module's go test (#zwaj870): each keyed one's test binary is built first, by the
	// script in its build mode, so its key holds the binary that will run; each whose key matches a pass is skipped,
	// and each other runs in a go test of its own, its reads held to its key once it ran.
	phases.enter("whole tree keys")
	packages, dueReaders, wholeTreeLine, wholeTreeError := job.wholeTree(wholeTreeReaders, gated.listing.packages,
		gated.races, func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			phases.enter("whole tree build")
			defer phases.enter("whole tree keys")
			return job.buildWholeTreeReaders(script, pin, importPaths, raceImportPaths)
		})
	phases.enter(testsRestPhase)
	if wholeTreeError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test ran\n", wholeTreeError)
		return "", 1
	}
	gated.listing.packages = packages
	// A reader's -race run is keyed apart, so its token leaves the -race run's, skipped or due (job.wholeTree).
	gated.races = racesLeft(gated.races, job.wholeTreeRacesTaken)
	// Under the verb a whole tree reader's tests would run in the recorded runs, on the work's copy and with no gate,
	// so the tests refuse before any runs (#stewverb, M2); and the Swift shard the account's own go keeps is said.
	if job.goTestRunner != "" {
		if named := wholeTreeReadersInRecordedRuns(wholeTreeReaders, gated.listing.packages, gated.races,
			job.wholeTreeGating.keyed); len(named) > 0 {
			fmt.Fprintf(job.errorStream, "steward: under the runner's go-test verb these whole tree readers' tests "+
				"would run in the recorded runs, so no test ran: %s\n", strings.Join(named, "; "))
			return "", 1
		}
		if said := goTestVerbUnrecordedSaid(gated.listing.packages); said != "" {
			job.say("%s", said)
		}
	}
	// Read before the tests, from what the job already holds, so a change that reruns more than a handful still has
	// the whole box for each part (testsForecast, #ca09g8n).
	forecastStarted := phases.enter("forecast")
	forecast := job.forecastTests(gated.listing.packages, gated.races)
	job.say("test parts %s: %s (%s)", forecast.said(), forecast.why, integrateJobSeconds(time.Since(forecastStarted)))
	phases.enter(testsRestPhase)
	// What the forecast says reruns goes first in each go test (first, #1j7qd09), so a red in what the change reached
	// starts, and is said, before anything that replays.
	gated.listing.packages = first(gated.listing.packages, forecast.reruns)
	gated.races = first(gated.races, forecast.raceReruns)
	if len(forecast.reruns)+len(forecast.raceReruns) > 0 {
		job.say("test order: the %d test packages and %d -race runs forecast to rerun go first", len(forecast.reruns),
			len(forecast.raceReruns))
	}
	// The forecast's way for the parts, the tests' alone: the build ends before the parts run.
	script, scriptError = replacedOnce(script, macBoxBesideLine, forecast.setting())
	var testsEnvironment []string
	if scriptError == nil {
		script, testsEnvironment, scriptError = job.testsGated(wholeTreeReaders, gated.listing.packages, script,
			wholeTreeLine, os.Environ())
	}
	if scriptError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", scriptError)
		return "", 1
	}
	arguments := job.gateArguments(gated, pin)
	fmt.Fprintf(job.errorStream, "steward: testing %s here, %d packages, %s\n", shortCommit(job.merge),
		len(gated.listing.packages), job.cacheSaid())
	streams.Show(job.errorStream)
	trees := job.copiedTrees(pin)
	phases.enter("tree walks")
	// A tree off its stamp before any test runs is refused after them in any case, since the walk after the tests names
	// every path off it, so no test runs on it (#1j7qd09): J-wxzwxgr's build wrote module sums its merge lacked into
	// go.work.sum, and its tests ran 16 minutes to be refused for it.
	if off := job.sayTree("before the tests", trees); len(off) > 0 {
		fmt.Fprintf(job.errorStream, "steward: the copied tree was off its stamp before any test ran, so no test "+
			"ran and nothing integrates: %s. A step before the tests wrote it%s\n", strings.Join(off, ", "),
			offBeforeTestsHint(off))
		return "", 1
	}
	// The tests write nothing into the tree they test (holdTreeStill): every directory of it is read-only while they
	// run, and given back its own mode on every way out.
	phases.enter("hold")
	releaseTree, holdError := holdTreeStill(job.tree)
	phases.enter(testsRestPhase)
	if holdError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test ran\n", holdError)
		return "", 1
	}
	defer func() {
		phases.enter("release")
		if releaseError := releaseTree(); releaseError != nil {
			fmt.Fprintf(job.errorStream, "steward: giving the copied tree back its modes: %v\n", releaseError)
		}
	}()
	before, verdictsBefore := job.readCache(), job.verdictCountsBefore()
	swiftBefore, testsStarted := job.swiftEngineLayerBefore(), time.Now()
	// The verb's end handed to the script when the tests run through it (goTestHanded), and nothing else.
	handedEnvironment, handed := job.goTestHanded(withTestsSwiftToolchain(testsEnvironment,
		job.testsSwiftToolchain()))
	phases.enter("script")
	output, runError := runIntegrateJobScriptHanding(job.scratch, script, arguments, handedEnvironment, handed,
		job.errorStream)
	// The run's return, once what the script left in its group was stopped, is read against the script's own end.
	output, afterEnd := afterScriptEnd(output, phases.enter("release"))
	job.say("%s", afterEnd)
	if releaseError := releaseTree(); releaseError != nil {
		fmt.Fprintf(job.errorStream, "steward: giving the copied tree back its modes after the tests: %v, so nothing "+
			"integrates\n", releaseError)
		return "", 1
	}
	phases.enter("reading the run")
	job.testOutput = output
	job.sayCache(before, job.readCache())
	job.saySwiftEngines(swiftBefore, testsStarted)
	phases.enter("tree walks")
	moved := job.sayTree("after the tests", trees)
	phases.enter("reading the run")
	for _, line := range testEnvironment(output) {
		job.say("test environment %s", line)
	}
	for _, line := range strings.Split(string(output), "\n") {
		if dropped, isDropped := strings.CutPrefix(line, boxDroppedMarker); isDropped {
			job.say("test environment dropped %s, the runner's, which move every job and no test reads", dropped)
		}
	}
	ran, ranRead := job.sayPackages(output)
	job.sayVerdicts(verdictsBefore, ran, ranRead)
	job.sayPlainTimeline(output, testsStarted)
	readsStarted := phases.enter("test logs")
	reads, readsError := gotest.TestReads(testWork, wholeTreeTestLogName)
	job.say("disk tests' work directories' test logs read at %s in %s", testWork,
		integrateJobSeconds(time.Since(readsStarted)))
	phases.enter(testsRestPhase)
	// Read now, the work directories and the tests' temporary directory are nothing anyone reads again, so they are
	// measured and removed beside the checks rather than on this step's path (setAsideLeftovers).
	job.setAsideLeftovers([][2]string{{"tests' work directories", testWork},
		{"tests' temporary directory", job.testsTemporary()}})
	if readsError != nil {
		job.say("why tests the test logs at %s are unread: %v", testWork, readsError)
		// A due whole tree reader's log is its proof, so with none read nothing integrates (#zwaj870).
		if len(dueReaders) > 0 {
			fmt.Fprintf(job.errorStream, "steward: the test logs couldn't be read, so the whole tree readers that "+
				"ran can't be proven and nothing integrates: %v\n", readsError)
			return "", 1
		}
	}
	// The verb keeps no test log of a run it records, so under it the account says what isn't read rather than read
	// nothing as passed.
	phases.enter("why")
	if job.goTestRunner != "" {
		for _, said := range goTestVerbLogsUnread {
			job.say("%s", said)
		}
	} else {
		job.sayWhy(output, slices.Concat(gated.listing.packages, job.wholeTreeTaken),
			slices.Concat(gated.races, job.wholeTreeRacesTaken), moved, testEnvironment(output),
			gateEnvironment(share("the test binaries")), reads)
	}
	// A due reader's -race run is a -race part of the run, though its token left gated.races, so a run that says
	// nothing of its -race run is one that ended short whichever tokens ask for one.
	phases.enter("reading the run")
	verdict, unavailable := readBoxRun(output, runError, integrateJobBox, job.merge,
		slices.Concat(gated.races, dueRaceTokens(dueReaders)))
	for _, step := range verdict.steps {
		job.sayMarker("step box %s", step)
	}
	if verdict.race != nil {
		for _, step := range verdict.race.steps {
			job.sayMarker("step box -race %s", step)
		}
	}
	// Each job the stage stopped at its first red, which ran in part or not at all (#1j7qd09, lever 3).
	for _, stopped := range verdict.stopped {
		job.say("stopped %s", stopped)
	}
	if verdict.race != nil {
		for _, stopped := range verdict.race.stopped {
			job.say("stopped -race %s", stopped)
		}
	}
	if unavailable == "" {
		unavailable = verdict.shardRefusal()
	}
	// A run with no verdict ended short of what it was asked, so what it never reached, a due whole tree reader's run
	// among it, left no log that says anything of the change. Its own reason is the refusal, said before the readers
	// are proven, whose refusal would otherwise stand in its place and hide it (J-fpkbs48).
	if unavailable != "" {
		fmt.Fprintf(
			job.errorStream,
			"steward: no verdict from %s's own run, so nothing integrates: %s\n",
			integrateJobBox,
			unavailable,
		)
		return "", 1
	}
	failed := func(importPath string) bool { return slices.Contains(verdict.packagesFailed, importPath) }
	raceFailed := func(importPath string) bool {
		return verdict.race != nil && slices.Contains(verdict.race.packagesFailed, importPath)
	}
	logs, logsError := plainLogs(output, reads)
	raceLogsRead, raceLogsError := raceLogs(output, reads)
	logsError = errors.Join(logsError, raceLogsError)
	if logsError != nil {
		job.say("whole tree logs unread: %v", logsError)
		// As with the test logs unread: a due whole tree reader's log is its proof, so nothing integrates.
		if len(dueReaders) > 0 {
			fmt.Fprintf(job.errorStream, "steward: the tests' output couldn't be read whole, so the whole tree "+
				"readers that ran can't be proven and nothing integrates: %v\n", logsError)
			return "", 1
		}
	}
	// A due reader's go test that replayed from go's cache started no wrapper, so left no log (#kew2qrw).
	job.wholeTreeReplays = wholeTreeGoReplays(output)
	job.readWholeTreeGatedRuns(output, reads)
	phases.enter("proof")
	proveError := errors.Join(job.proveWholeTree(wholeTreeReaders, dueReaders, logs, failed),
		job.proveWholeTreeRaces(dueReaders, raceLogsRead, raceFailed))
	phases.enter(testsRestPhase)
	verdict.skipped = gatedSkipsDropped(verdict.skipped, job.wholeTreeGating.keyed)
	if proveError != nil {
		// A run that refused or failed says so first, each failing test with its output as verdictLine says it on any
		// red, and the readers' refusal after it, so neither hides the other. Run one after another, as the runner's
		// go-test verb runs them, a red in Tests stops the whole-tree job before it starts, and the gated tests it
		// never ran refused the job with eight packages named failed and none of their output said (J-9rpd52j).
		if verdict.refused != "" || verdict.failed() || (verdict.race != nil && verdict.race.failed()) {
			// Ignored: a red verdict's code is 1, which the readers' refusal returns in any case.
			verdictLine(job.tree, gated.covered, verdict, "shared uid, "+job.cacheSaid(), previousSkips{})
		}
		fmt.Fprintf(job.errorStream, "steward: %v\n", proveError)
		return "", 1
	}
	code, where := verdictLine(job.tree, gated.covered, verdict, "shared uid, "+job.cacheSaid(),
		readGateSkips(job.rerunRecordDirectory()))
	if code != 0 {
		return "", code
	}
	// Asked once the verdict is green, so a red test, or a job stopped at one, which leaves a reader no log, is said as
	// itself rather than as the log it left none of.
	if unprovenError := job.wholeTreeUnprovenError(); unprovenError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v\n", unprovenError)
		return "", 1
	}
	// Kept for the next job only once the whole job passes (keepPassedSkips): a job whose checks then refuse never
	// lands, so its skips are no count a later job may read a jump against.
	job.passedSkips = &gateSkips{Skipped: len(testsNamed(verdict.skipped)), Merge: job.merge}
	// A test that wrote into the laid tree saved its key with an input the next job's fresh tree won't have, so every
	// package reading what it moved reruns on every landing after (#d49qcjg): the landing is refused, naming the paths.
	if len(moved) > 0 {
		fmt.Fprintf(job.errorStream, "steward: the tests moved %d path(s) of the copied tree off its stamp, so "+
			"nothing integrates: %s\n", len(moved), strings.Join(moved, ", "))
		return "", 1
	}
	tested := testedNamed(gated.covered) + " " + where
	job.ran = append(job.ran, tested)
	return tested, 0
}

// offBeforeTestsHint is what the refusal of a tree off its stamp before the tests adds when it can say more: a module
// sum file among off, which go writes when the merge's build needs a sum the tree lacks, is the merge's to fix before
// it is queued, as steward submit's sums check says; empty, the refusal ends at its own words.
func offBeforeTestsHint(off []string) string {
	for _, line := range off {
		_, offPath, _ := strings.Cut(line, " ")
		if name := path.Base(offPath); name == "go.sum" || name == "go.work.sum" {
			return ": go wrote module sums the merge lacks, so add them to the merge (`go mod download` then " +
				"`go work sync`), as `steward submit` checks before a pull request opens"
		}
	}
	return ""
}

// keepPassedSkips leaves the tests' skip count in the record directory for the next job, called only once every step
// has passed, so a count the next job reads a jump against is one from a job that passed whole (#fqq150p). A count
// that can't be kept is said.
func (job *integrateJobRun) keepPassedSkips() {
	if job.passedSkips == nil {
		return
	}
	if keepError := keepGateSkips(job.rerunRecordDirectory(), *job.passedSkips); keepError != nil {
		job.say("tests this gate's skip count wasn't kept for the next job: %v", keepError)
	}
}

// landingLines are the integrate job's last lines, all Loom's finisher needs to make the landing on Kirk's Mac, in
// order: `performance <record>`, the measurement's record, measured or skipped, in the house format as padded base64,
// or `performance unchanged` when the job made none, a tree with no cohere to measure, and no such line when its
// measurement took none it carries (notMeasured); the tested tree's hash, the
// merge's own tree; the landing's whole message between its begin and end lines, its subject `Land #<task>: <what>`,
// its body the gate's account, the measurement and every step's seconds; and last `integrated <tree>`. The record
// lives beside main, never in its tree (#6v8r4nn), and travels on the job's log rather than in a kept file, which
// Loom's runner may not collect on Shackler (Loom's Jobs API): Loom reads it from the log, keeps it by main's commit,
// and hands it to the next job as its baseline.
func (job *integrateJobRun) landingLines() (string, error) {
	performance := "unchanged"
	if job.record != nil {
		contents, renderError := renderPerformance(*job.record)
		if renderError != nil {
			return "", fmt.Errorf("rendering the measurement's record: %w", renderError)
		}
		performance = base64.StdEncoding.EncodeToString(contents)
	}
	var lines strings.Builder
	gated := fmt.Sprintf("Gated by steward verify on %s in %s: %s.", integrateJobBox,
		time.Since(job.started).Round(time.Second), strings.Join(job.ran, ", "))
	account := gated + "\n\n" + job.measured + "\n\nSteps: " + strings.Join(job.steps, ", ") + "."
	message := landingMessage(job.subject, "", job.candidate, job.running, job.commits, account, "")
	// A measurement that took no numbers the landing carries says no performance line at all, never `unchanged`, which
	// says there was nothing to measure: Loom keeps no record for a landing whose log has none (#pxdcbdv).
	if job.notMeasured == "" {
		fmt.Fprintf(&lines, "%sperformance %s\n", integrateJobMarker, performance)
	}
	fmt.Fprintf(&lines, "%stree %s\n", integrateJobMarker, job.mergeTree)
	fmt.Fprintf(&lines, "%smessage begin\n%s\n%smessage end\n", integrateJobMarker, strings.TrimRight(message, "\n"),
		integrateJobMarker)
	fmt.Fprintf(&lines, "integrated %s\n", job.mergeTree)
	return lines.String(), nil
}

// withIntegrateJobMirrors is script with its mirror line, macBoxMirrorLine, naming the integrate job's mirrors in place
// of the house's, read once, without waiting: the integrate job lays them itself just before.
func withIntegrateJobMirrors(script string, mirrors string) (string, error) {
	return replacedOnce(script, macBoxMirrorLine, "mirrors="+shellQuoted(mirrors)+"; tries=1; pause=0")
}

// withIntegrateJobGit is script with its path line, line, putting git's directory first, so what the script runs after
// it finds the git the integrate job runs (integrateJobGit) before the system's /usr/bin/git. Before that line the
// script reads the integrate job's own path, which holds the same directory first.
func withIntegrateJobGit(script string, line string, git string) (string, error) {
	rest, found := strings.CutPrefix(line, "export PATH=")
	if !found {
		return "", fmt.Errorf("the integrate job's path line %q sets no PATH", line)
	}
	return replacedOnce(script, line, "export PATH="+shellQuoted(filepath.Dir(git)+string(os.PathListSeparator))+rest)
}

// replacedOnce is script with its one line, line, replaced by replacement, or why it isn't: a script that holds the
// line other than once is not the one the integrate job was written for.
func replacedOnce(script string, line string, replacement string) (string, error) {
	if count := strings.Count(script, "\n"+line+"\n"); count != 1 {
		return "", fmt.Errorf("the integrate job's script holds the line %q %d times, not once", line, count)
	}
	return strings.Replace(script, "\n"+line+"\n", "\n"+replacement+"\n", 1), nil
}

// shellQuoted is value in single quotes, as bash reads it back whole.
func shellQuoted(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// runIntegrateJobScript runs script with bash, or the stand-in integrateJobShellVariable names, handed arguments, in
// directory, in environment, and returns everything it printed and how it ended. environment is the integrate job's
// own, or the tests' (withTestsSwiftToolchain): as a box's gap would, the script sets its own Go and leaves the
// account's unread.
//
// The script runs in a process group of its own, and what it leaves running in that group when it ends is stopped
// before this returns (stopLeftInGroup), saying on errorStream what it couldn't stop: the tests' stage stops waiting
// at its first red and exits, leaving the jobs it stopped still running (#1j7qd09, lever 3), and nothing of them may
// outlive the step, since the tree they read is given back its modes right after.
func runIntegrateJobScript(directory string, script string, arguments []string, environment []string,
	errorStream *bufio.Writer) ([]byte, error) {
	return runIntegrateJobScriptHanding(directory, script, arguments, environment, nil, errorStream)
}

// runIntegrateJobScriptHanding is runIntegrateJobScript handing the script handed after its standard streams, the
// first at descriptor 3: the tests' script is handed the runner's go-test verb's end so (goTestHanded), and every
// other script nothing.
func runIntegrateJobScriptHanding(directory string, script string, arguments []string, environment []string,
	handed []*os.File, errorStream *bufio.Writer) ([]byte, error) {
	shell := "bash"
	if standIn := os.Getenv(integrateJobShellVariable); standIn != "" {
		shell = standIn
	}
	command := exec.Command(shell, append([]string{"-s", "--"}, arguments...)...)
	command.Dir, command.Stdin, command.Env = directory, strings.NewReader(script), environment
	command.ExtraFiles = handed
	command.SysProcAttr = ownGroup()
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if startError := command.Start(); startError != nil {
		return nil, startError
	}
	// A group of its own takes its leader's pid as its id, read from the process Start returned, never from anything
	// a refused start could leave at 0.
	group := command.Process.Pid
	waitError := command.Wait()
	stopLeftInGroup(group, errorStream)
	return output.Bytes(), waitError
}

// integrateJobLeftGrace is how long what a script left in its group has to end once asked, before it is killed.
const integrateJobLeftGrace = 10 * time.Second

// stopLeftInGroup stops what a script left running in its process group, group, once the script itself has ended:
// asked to end, then killed after integrateJobLeftGrace, then waited for until the group is empty or as long again. A
// signal the helpers refuse, for a group they won't signal, is said on errorStream, as is a group still running, and
// the group is left as it is.
func stopLeftInGroup(group int, errorStream *bufio.Writer) {
	if !groupAlive(group, errorStream) {
		return
	}
	stopped := func(signal syscall.Signal) bool {
		if signalError := signalGroup(group, signal); signalError != nil {
			fmt.Fprintf(errorStream, "steward: what the script left in its group wasn't stopped: %v\n",
				signalError)
			return true
		}
		for deadline := time.Now().Add(integrateJobLeftGrace); time.Now().Before(deadline); {
			if !groupAlive(group, errorStream) {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return !groupAlive(group, errorStream)
	}
	if !stopped(syscall.SIGTERM) && !stopped(syscall.SIGKILL) {
		fmt.Fprintf(errorStream, "steward: what the script left in its group was still running %s after it was "+
			"killed\n", integrateJobLeftGrace)
	}
}

// integrateJobTestsPath is the path the integrate job's tests run with, where swift, xcode-select and xcrun are found
// for them: sharedBoxPathLine's, the pinned toolchain's bin, node's and the system's own directories, with the
// directory of git, the integrate job's git, first, as withIntegrateJobGit puts it.
func integrateJobTestsPath(git string) string {
	return strings.Join([]string{filepath.Dir(git), filepath.Join(macBoxGoroot, "bin"),
		filepath.Join(macBoxNode, "bin"), sharedBoxSystemPath}, string(os.PathListSeparator))
}

// withTestsSwiftToolchain is environment with needs.SwiftToolchainVariable naming toolchain, the one the tests' path
// finds, which a test that builds cohere-swift reads (needs.SwiftToolchain): go keys a test on the variables it reads
// and never on what a process it starts prints, so after an Xcode update it replayed passes the old toolchain earned
// (#z31hzmy). The integrate job sets it, never the script, so the value is needs.InstalledSwiftToolchain's own and no
// shell spells it again. One the job's environment held is dropped, and with toolchain empty, where the tools don't
// answer, the tests get none.
func withTestsSwiftToolchain(environment []string, toolchain string) []string {
	tests := release.WithoutVariable(environment, needs.SwiftToolchainVariable)
	if toolchain == "" {
		return tests
	}
	return append(tests, needs.SwiftToolchainVariable+"="+toolchain)
}
