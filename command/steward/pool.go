package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// The machine's budget for heavy Go work (#qhg0ntb).
//
// Every go command started through steward, of any size, and every command run with `steward exec`,
// takes one of a few tokens and runs with Go held to a share of the cores. Before, only whole-module test
// runs were held to one at a time and everything else ran unbounded, each go command on all 16 cores, so a
// dozen members meant a dozen times sixteen threads: load sat at 110 to 180 all morning on 2026-10-05, a
// 27s gate took 7 to 10 minutes, a package's CPU inflated about nineteen times, wall-clock deadlines in
// tests failed, and Kirk's typing lagged.
//
// A token is a slot lock (slot-N.lock in the pool directory), taken in arrival order (queueTicket). Go is
// held to the token's share twice over: -p bounds how many packages it compiles and how many test binaries it
// runs at once, and `GOMAXPROCS` bounds the threads each of those processes uses, so a token costs about -p times
// `GOMAXPROCS` threads. `GOMAXPROCS` alone is not a budget: go's -p defaults to it, so 8 meant up to eight test
// binaries at eight threads each, and the measured load stayed at 107 to 140 on sixteen cores (#qhg0ntb).
//
// -p goes on the command line of each go command steward starts (goShareArguments), never in `GOFLAGS`, so no test's
// environment holds the width. Go keys a test's cached result on the value of every variable the test reads, and
// every test that records what it builds reads `GOFLAGS` (build_inputs), so a -p there reran each of them whenever a
// run borrowed tokens or gave them back, its code unchanged (#h99gvfj). `GOMAXPROCS` stays in the environment, since
// no test reads it (the runtime's own read is not one Go keys on), and it is inherited by every go command a test or
// script starts beneath the token, `steward exec`'s among them, which go's default -p then holds to the token's
// threads: at or under its packages (poolShape.widened), so the budget holds, a little narrower when the run is wide.
// A command that already runs under a token, a test that runs go build, say, runs inside its parent's share
// and takes no second token, which would also deadlock a pool its parent has already filled.
//
// A run that finds the pool idle borrows (borrowTokens). With no one in line it takes every other free token
// but one, and runs that much wider, so a lone gate uses the machine instead of a quarter of it: on
// 2026-10-19 a whole-module gate alone on the machine ran 906 CPU-seconds in 4m05s, an average of 3.7 of 16
// cores, with three tokens free the whole time. One token is always left, so a run that arrives next starts
// at once rather than waiting out a borrower, and the threads in use never pass the pool's. Go's -p and
// `GOMAXPROCS` are fixed when a process starts, so a borrower keeps what it took until its command ends: a run of
// several commands, the landing gate's, rebalances between them (tokenRun), widening when the pool went idle
// and giving tokens back to anyone who arrived.
//
// A commit gate, `steward exec --gate`, goes ahead of everyone else in line (queueTicket, #ga69426), since a commit is
// the short loop someone waits on. On 2026-12-13 ahra's commit gate got four cores 71% of the time, eight 24%, and
// waited for a token 4%. The mark is a flag only, never a variable, so nothing a gate starts inherits it: a steward
// started beneath the gate runs inside its share (heldTokenVariable) and never joins the line, and one started outside
// that share, as any other run, waits as one. With commitGateBorrowsAllVariable on, a gate that finds the pool idle
// borrows every free token rather than every one but one (tokensLeftFree), and set to hourly the two rules take turns
// by the hour. Every run that takes a token is recorded, under the rule of its hour (run_record.go).

// trimpathFlag is in every go command steward runs (budgetEnvironment), so a compile is keyed on its
// source and never on the directory it sits in.
const trimpathFlag = "-trimpath"

// untrimmedStewardSaid says that this steward was built without -trimpath, from its build information, or nothing. go
// run builds steward for each checkout before any of its code runs, so budgetEnvironment can't hand that build the
// flag: it comes from the machine's go env, which a `GOFLAGS` in the caller's shell replaces. Without it the packages
// steward is built from are keyed on their checkout, and on 2026-12-22 seven checkouts each held their own 35 of them
// in the Go cache, 0.87 GB apiece, the pinned compiler's syntax tree among them (#7gxem33).
func untrimmedStewardSaid(built *debug.BuildInfo) string {
	if built == nil || slices.ContainsFunc(built.Settings, func(setting debug.BuildSetting) bool {
		return setting.Key == trimpathFlag && setting.Value == "true"
	}) {
		return ""
	}
	return "this steward was built without " + trimpathFlag + ", so this checkout keeps its own 0.9 GB copy of what " +
		"steward is built from in the Go cache; start it as plain `go run ./command/steward`, or with " +
		"-buildvcs=false after `go run` where git status fails, since a `GOFLAGS` in the shell replaces the machine's"
}

// tokensVariable sets how many tokens the machine has.
const tokensVariable = "COHERE_DEV_TOKENS"

// packagesVariable sets how many packages each token's run builds or tests at once: go's -p.
const packagesVariable = "COHERE_DEV_PACKAGES"

// threadsVariable sets how many threads each of those processes may use: `GOMAXPROCS`.
const threadsVariable = "COHERE_DEV_THREADS"

// heldTokenVariable is set, to heldTokenValue, in the environment of everything a token's run starts, so a steward
// started beneath it runs inside its share rather than taking a token of its own.
const heldTokenVariable = "COHERE_DEV_TOKEN"

// heldTokenValue is heldTokenVariable's one value, for every token and for work given the whole box. Its readers ask
// only whether it is set, and a value naming the slot would move the cached result of every test that reads it
// whenever its run held another slot. The slot is said where a person reads it: the holder file and steward status.
const heldTokenValue = "held"

// commitGateBorrowsAllVariable, set to commitGateBorrowsAllOn, lets a commit gate that finds the pool idle borrow
// every free token, rather than every one but one, so a lone gate runs on the whole machine; a run that arrives while
// it runs waits for it to end. Set to commitGateBorrowsAllHourly, the gates borrow every free token in the even hours
// of the local clock and every one but one in the odd ones, so the two rules take turns without anyone switching
// them, and the run record (run_record.go) says which ruled each run. Any other value, or none, keeps every run, gate
// or not, to every one but one. Not COHERE_DEV_GATE_, which names the landing gate's settings.
const (
	commitGateBorrowsAllVariable = "COHERE_DEV_COMMIT_GATE_BORROWS_ALL"
	commitGateBorrowsAllOn       = "on"
	commitGateBorrowsAllHourly   = "hourly"
)

// borrowPolicy is the rule a commit gate borrows by: every free token but one, as every run does (borrowPolicyToday),
// or every free token (borrowPolicyAll).
type borrowPolicy string

const (
	borrowPolicyToday borrowPolicy = "Today"
	borrowPolicyAll   borrowPolicy = "All"
)

// readBorrowPolicy is the borrow policy setting, commitGateBorrowsAllVariable's value, names at now: all for on, and
// for hourly in an even hour of now's clock, and today's rule otherwise.
func readBorrowPolicy(setting string, now time.Time) borrowPolicy {
	switch setting {
	case commitGateBorrowsAllOn:
		return borrowPolicyAll
	case commitGateBorrowsAllHourly:
		if now.Hour()%2 == 0 {
			return borrowPolicyAll
		}
	}
	return borrowPolicyToday
}

// tokensLeftFree is how many free tokens a run's borrowing leaves for whoever arrives next: one, so the next run
// starts at once, or none for a commit gate under borrowPolicyAll.
func tokensLeftFree(commitGate bool, policy borrowPolicy) int {
	if commitGate && policy == borrowPolicyAll {
		return 0
	}
	return 1
}

// stewardPoolTokenHeldVariable and stewardPoolCoresVariable are the steward standard's own names for a held share
// (Nexus's source/steward/contract/Commands.md, The held share), set beside heldTokenVariable and coresVariable in
// everything a token's run starts: the first to stewardPoolTokenHeldValue, its one word, and the second to the cores
// the share is worth, borrowed tokens included. A steward of the standard's own started beneath a token, a library's
// verify run by a project's steward among them, then runs inside this share rather than waiting for a pool it can't
// use and answering `NotNow` (#hznzrag). The spelling is the standard's, so it stays greppable across that boundary.
const (
	stewardPoolTokenHeldVariable = "STEWARD_POOL_TOKEN_HELD"
	stewardPoolTokenHeldValue    = "Held"
	stewardPoolCoresVariable     = "STEWARD_POOL_CORES"
)

// coresVariable is set, in the environment of everything a token's run starts, to the cores the token is
// worth: its packages times its threads. A runner that is not Go (Jest's workers, node's test concurrency)
// sizes itself by it, through `steward exec --`, without knowing Go's split (#wrawfdb). steward reads its packages
// back from it and `GOMAXPROCS` for the -p of each go command it starts (goShareArguments); no test reads it.
const coresVariable = "COHERE_DEV_CORES"

// The pool's shape: four runs at once, each two packages at a time on two threads, sixteen threads on a
// sixteen-core machine. Measured in a quiet window on 2026-10-05 replaying the morning's mix, four gates and
// two builds started at once: this shape finished in 112s at a mean load of 28, against 113s at 119 for
// four tokens bounded by `GOMAXPROCS` alone, 130s at 140 for two of eight, and 125s at 191 with no pool, where
// all four gates failed on a test's deadline (#qhg0ntb).
const (
	defaultTokens   = 4
	defaultPackages = 2
	defaultThreads  = 2
)

// readPoolShape is the pool's shape, from the defaults and whatever the environment changes.
func readPoolShape() (poolShape, error) {
	var shape poolShape
	var positiveVariableError error
	if shape.tokens, positiveVariableError = positiveVariable(
		tokensVariable,
		defaultTokens,
	); positiveVariableError != nil {
		return shape, positiveVariableError
	}
	if shape.packages, positiveVariableError = positiveVariable(
		packagesVariable,
		defaultPackages,
	); positiveVariableError != nil {
		return shape, positiveVariableError
	}
	if shape.threads, positiveVariableError = positiveVariable(
		threadsVariable,
		defaultThreads,
	); positiveVariableError != nil {
		return shape, positiveVariableError
	}
	return shape, nil
}

func positiveVariable(name string, fallback int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, parseError := strconv.Atoi(value)
	if parseError != nil || parsed < 1 {
		return 0, fmt.Errorf("%s is %q, want a whole number of at least 1", name, value)
	}
	return parsed, nil
}

// homeVariable names the home the pool hangs from in place of the account's own, so a test can have a pool of
// its own. Nothing else moves the pool: it never follows `HOME` (poolHome).
const homeVariable = "COHERE_DEV_HOME"

// poolHome is the home the machine's pool hangs from: the account's own, from the system's user database,
// never the `HOME` variable. A gate run with `HOME` set to a scratch directory, and the go cache passed through,
// opened a pool of its own and so ran outside the machine's, and its trim held that empty pool and trimmed the live
// cache under every real gate (2026-10-06 04:44, #d0x1fhp).
func poolHome() (string, error) {
	if home := os.Getenv(homeVariable); home != "" {
		return home, nil
	}
	account, currentError := user.Current()
	if currentError != nil {
		return "", fmt.Errorf("finding this account's home for the machine's pool: %w", currentError)
	}
	return account.HomeDir, nil
}

// userCacheDirectoryIn is the user cache directory under a home, where Go puts its default build cache. On
// Linux it is ~/.cache whatever `XDG_CACHE_HOME` says, which moves Go's cache but not the pool, so a cache
// moved that way is refused by the trim rather than trimmed (poolGuards).
func userCacheDirectoryIn(home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches")
	case "windows":
		return filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(home, ".cache")
}

// poolDirectory is where the tokens, their holders and the line live, one per machine user.
func poolDirectory() (string, error) {
	home, poolHomeError := poolHome()
	if poolHomeError != nil {
		return "", poolHomeError
	}
	// The directory the whole-module slot used, so a checkout still on that wrapper and one on this pool take
	// the same lock for slot 1 and never run at once on it.
	directory := filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots")
	return directory, os.MkdirAll(directory, 0o755)
}

// withToken runs work holding a token, in arrival order, with the environment its commands must run in. verb is the
// steward verb the run record names it by, and what describes the work for the line other waiters read. It returns
// work's exit code.
func withToken(verb string, what string, work func(environment []string) int) int {
	return withSteppedToken(verb, what, false, func(step func(string) []string) int {
		return work(step(""))
	})
}

// withSteppedToken is withToken for work that runs several go commands one after another, the landing
// gate's vet, tests and documentation check. Each asks step for its environment first, and step rebalances the run's
// share with the pool as it is now (tokenRun.step), so a run that started on a busy pool widens once the
// pool goes idle, and one that borrowed gives its tokens back to anyone who has arrived since. commitGate puts the run
// ahead of everyone else in line (queueTicket).
func withSteppedToken(
	verb string,
	what string,
	commitGate bool,
	steps func(step func(name string) []string) int,
) int {
	token, code := takeSteppedToken(verb, what, commitGate)
	if token == nil {
		return code
	}
	code = steps(token.share)
	token.release(code)
	return code
}

// takeSteppedToken takes a token from the pool, in arrival order, for work described by what, the line other waiters
// read, ahead of everyone else in line for a commit gate, and the steward verb verb, which with what names the run in
// the run record its release writes. It returns the token held, or nil and the exit code of why
// none was taken, having said why: 2 for a pool shape that doesn't read, 1 for a pool that couldn't be read or waited
// in, and the quiet window's 75. Inside a parent's share it takes none and returns a token that steps none, gate or
// not: the parent holds the share and its place.
func takeSteppedToken(verb string, what string, commitGate bool) (*steppedToken, int) {
	if held := os.Getenv(heldTokenVariable); held != "" {
		// Inside a parent's share, which the parent rebalances: a nested run never steps.
		return &steppedToken{}, 0
	}
	shape, readPoolShapeError := readPoolShape()
	if readPoolShapeError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", readPoolShapeError)
		return nil, 2
	}
	tokens := shape.tokens
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", poolDirectoryError)
		return nil, 1
	}

	// Ignored: a binary that holds no build information says nothing of how it was built.
	built, _ := debug.ReadBuildInfo()
	if untrimmed := untrimmedStewardSaid(built); untrimmed != "" {
		fmt.Fprintf(streams.Errors, "steward: %s\n", untrimmed)
	}
	if full := cacheFullSaid(directory, commitGate, time.Now()); full != "" {
		fmt.Fprintf(streams.Errors, "steward: %s\n", full)
	}
	started := time.Now()
	held, waitInLineError := waitInLine(directory, tokens, what, "token", commitGate, func() {
		fmt.Fprintf(
			streams.Errors,
			"steward: waiting for a token; the machine runs %d heavy Go runs at once, each %d packages "+
				"at a time on %d threads, and these hold them (steward status shows the line):\n",
			tokens,
			shape.packages,
			shape.threads,
		)
	})
	if waitInLineError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", waitInLineError)
		return nil, 1
	}
	// A window opened while this job waited in line is met again here: waiting is not running (quiet.go).
	// The held token is this job's own now, so only the name it passed lets it through.
	if refusal := quietRefusal(
		directory,
		time.Now(),
		"",
		os.Getenv(quietThroughVariable),
		streams.Errors,
	); refusal != "" {
		held.release()
		fmt.Fprintf(streams.Errors, "steward: %s\n", refusal)
		return nil, quietRefusedExitCode
	}
	// The policy is read once, as the token is taken, so a run that crosses into the next hour keeps the rule it is
	// recorded under.
	took := time.Now()
	return &steppedToken{run: &tokenRun{
		directory:  directory,
		shape:      shape,
		held:       held,
		what:       what,
		commitGate: commitGate,
		verb:       verb,
		started:    started,
		waited:     took.Sub(started),
		policy:     readBorrowPolicy(os.Getenv(commitGateBorrowsAllVariable), took),
		mostTokens: 1,
	}}, 0
}

// takeWholeBox is takeSteppedToken for work whose runner gave it the whole box, an integrate job's Land or Fill: it
// takes no token, joins no line and waits on no one, since nothing else runs on the box the runner gave it, and the
// pool would only cost it a wait and a quarter of the cores (#38xq1ba). Each of its commands runs on the pool's whole
// width, every token's packages and threads (poolShape.widened), in budgetEnvironment, so -trimpath, the Swift
// toolchain and the held token are what a token's run hands its commands, and only the width differs. A quiet window
// still refuses it, with the quiet window's 75, as it refuses a token's run: a window is a person holding the machine,
// which no runner's word outranks. It looks at no cache once the work ends, since the runner keeps the caches it
// hands. It returns the token, or nil and the exit code of why it can't start, having said why, as takeSteppedToken
// does, what naming the work in what it says. Inside a parent's share it takes nothing, as takeSteppedToken does.
func takeWholeBox(what string) (*steppedToken, int) {
	if held := os.Getenv(heldTokenVariable); held != "" {
		return &steppedToken{}, 0
	}
	shape, readPoolShapeError := readPoolShape()
	if readPoolShapeError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", readPoolShapeError)
		return nil, 2
	}
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", poolDirectoryError)
		return nil, 1
	}
	if refusal := quietRefusal(
		directory,
		time.Now(),
		"",
		os.Getenv(quietThroughVariable),
		streams.Errors,
	); refusal != "" {
		fmt.Fprintf(streams.Errors, "steward: %s\n", refusal)
		return nil, quietRefusedExitCode
	}
	whole := shape.widened(shape.tokens)
	fmt.Fprintf(streams.Errors, "steward: %s takes no pool token, its runner having given it the box, and runs %d "+
		"packages at a time on %d threads\n", what, whole.packages, whole.threads)
	return &steppedToken{whole: &whole}, 0
}

// borrowTokens takes, for a run that holds token own, every other free token but leaveFree (tokensLeftFree), when no
// one waits in line and no quiet window is open, and returns them held. Nothing is borrowed while anyone waits: the
// tokens are theirs, in the line's order. A token taken by someone else between the count and the take is simply not
// borrowed, and when the borrowing would leave fewer than leaveFree free, because another run took one meanwhile, the
// last borrowed goes back.
func borrowTokens(directory string, shape poolShape, own int, what string, leaveFree int) []*heldSlot {
	if len(waiters(directory)) > 0 {
		return nil
	}
	// Nothing is borrowed inside a quiet window, so a job running when it opened stays at its width (#1rh8dav).
	if holds, _ := quietHolds(directory, time.Now()); holds {
		return nil
	}
	free := 0
	for token := 1; token <= shape.tokens; token++ {
		if token != own && heldBy(directory, token) == "" {
			free++
		}
	}
	borrowed := []*heldSlot{}
	for len(borrowed) < free-leaveFree {
		token, takeSlotError := takeSlot(
			directory,
			shape.tokens,
			"borrowed by token "+strconv.Itoa(own)+"'s run: "+what,
		)
		if takeSlotError != nil || token == nil {
			break
		}
		borrowed = append(borrowed, token)
	}
	if leaveFree > 0 && len(borrowed) > 0 && !anyFree(directory, shape.tokens) {
		borrowed[len(borrowed)-1].release()
		borrowed = borrowed[:len(borrowed)-1]
	}
	return borrowed
}

// anyFree reports whether any token is free.
func anyFree(directory string, tokens int) bool {
	for token := 1; token <= tokens; token++ {
		if heldBy(directory, token) == "" {
			return true
		}
	}
	return false
}

// tokenNumbers names held tokens as a person says them: "token 2", "tokens 2 and 3", "tokens 2, 3 and 4".
func tokenNumbers(held []*heldSlot) string {
	names := make([]string, len(held))
	for index, token := range held {
		names[index] = strconv.Itoa(token.number)
	}
	if len(names) == 1 {
		return "token " + names[0]
	}
	return "tokens " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// lineLookVariable is how long a waiter waits between its looks at the line and the slots, as Go writes a duration.
// Unset, it is lineLookDefault: a slot freed is taken within a second, which a run of minutes never notices. A test
// that drives a line of runs sets it short, so the handoffs it proves cost no wall time (#5qnyq40).
const (
	lineLookVariable = "COHERE_DEV_LINE_LOOK"
	lineLookDefault  = time.Second
)

// waitInLine takes one of a directory's slots in arrival order, waiting its turn, and returns it held, ahead of every
// run but the commit gates for a commit gate (queueTicket). The slots are the pool's tokens. noun names a slot in what
// a waiting run prints, and explain opens what it prints when it first finds every slot held, before the holders'
// lines. A run a gate goes ahead of says so, naming the gate, so a person reading why it waited sees. While the disk
// is nearly full it takes one only when no run holds any, and says that (pool_free_space.go).
func waitInLine(
	directory string,
	slots int,
	what string,
	noun string,
	commitGate bool,
	explain func(),
) (*heldSlot, error) {
	look, waitSettingError := waitSetting(lineLookVariable, os.Getenv(lineLookVariable), lineLookDefault)
	if waitSettingError != nil {
		return nil, waitSettingError
	}
	floor, floorError := freeFloorBytes()
	if floorError != nil {
		return nil, floorError
	}
	// In line, in arrival order, where a lock holds; see queueTicket.
	var ticket *queueTicket
	var joinQueueError error
	if filesLock {
		if ticket, joinQueueError = joinQueue(directory, what, commitGate); joinQueueError != nil {
			return nil, fmt.Errorf("joining the line for a %s: %w", noun, joinQueueError)
		}
		// Left as soon as a slot is taken, so the next in line moves up while this one runs; this covers
		// every way out before that.
		defer func() {
			if ticket != nil {
				ticket.leave()
			}
		}()
	}

	waitingSince := time.Now()
	announced := false
	lastAhead := -1
	// The holders as last printed, so a change of holder is printed again: a waiter that named only the first
	// holder it saw went on naming it after it exited (lint_rules' land, a dead pid named while another held
	// the lock, 2026-10-06).
	lastHolders := ""
	// The commit gates already said to have gone ahead of this run, by ticket, so each is said once.
	passedBy := map[string]bool{}
	turn := lineTurn{}
	saidHold := false
	for {
		ahead, waiting := 0, 0
		var place linePlace
		if ticket != nil {
			var placeError error
			if place, placeError = ticket.place(); placeError != nil {
				return nil, fmt.Errorf("reading the line for a %s: %w", noun, placeError)
			}
			ahead, waiting = place.ahead, place.waiting
		}
		// Only as many of the first in line as there are free slots may take one, counted after the place was read, so
		// no one later in line passes them (line_turn.go). On a nearly full disk that is the very first alone, and only
		// once every slot is free (pool_free_space.go).
		hold, holdError := freeSpaceHold(directory, floor)
		if holdError != nil {
			return nil, holdError
		}
		if hold != "" && !saidHold {
			fmt.Fprintf(streams.Errors, "steward: %s\n", hold)
			saidHold = true
		}
		mine, passing := hold != "" && ahead == 0 && !anyHeld(directory, slots), false
		if hold == "" {
			mine, passing = turn.mine(ahead, freeTokens(directory, slots), time.Now())
		}
		if mine {
			front := ""
			// Read while this run's own ticket stands behind it, so the first is the run it passes.
			if line := waiters(directory); passing && len(line) > 0 {
				front = line[0]
			}
			held, takeSlotError := takeSlot(directory, slots, what)
			if takeSlotError != nil {
				return nil, fmt.Errorf("taking a %s: %w", noun, takeSlotError)
			}
			if held != nil {
				if passing {
					fmt.Fprintf(streams.Errors, "steward: went ahead of the front of the line, which left a free %s "+
						"untaken: %s\n", noun, front)
				}
				if ticket != nil {
					ticket.leave()
					ticket = nil
				}
				if announced {
					fmt.Fprintf(
						streams.Errors,
						"steward: took %s %d after waiting %s\n",
						noun,
						held.number,
						time.Since(waitingSince).Round(time.Second),
					)
				}
				return held, nil
			}
		}
		current := holders(directory, slots)
		if !announced {
			explain()
			for _, holder := range current {
				fmt.Fprintf(streams.Errors, "  %s\n", holder)
			}
			announced = true
			lastHolders = strings.Join(current, "\n")
		} else if joined := strings.Join(current, "\n"); joined != lastHolders && len(current) > 0 {
			fmt.Fprintf(streams.Errors, "steward: the %s holders changed; now:\n", noun)
			for _, holder := range current {
				fmt.Fprintf(streams.Errors, "  %s\n", holder)
			}
			lastHolders = joined
		}
		// Sorted, so gates that went ahead in one look are said in the line's order.
		for _, gate := range slices.Sorted(maps.Keys(place.passedBy)) {
			if !passedBy[gate] {
				fmt.Fprintf(streams.Errors, "steward: a commit gate arrived after this run and goes ahead of it in "+
					"line, since a commit is the loop someone waits on: %s\n", place.passedBy[gate])
				passedBy[gate] = true
			}
		}
		if ticket != nil && ahead != lastAhead {
			fmt.Fprintf(streams.Errors, "steward: %s in line of %d waiting\n", ordinal(ahead+1), waiting)
			lastAhead = ahead
		}
		// A person waits on this line, so what it said is delivered before the wait, not when the run ends.
		streams.Show(streams.Errors)
		time.Sleep(look)
	}
}

// swiftPathVariable names the path steward asks swift, xcode-select and xcrun on for the Swift toolchain, in place
// of the one their tests run with, for a test: steward's own tests ask stand-ins, or nothing, never the machine's
// toolchain (TestMain). Unset, the pool asks them on `PATH`, the integrate job on its tests' path
// (integrateJobTestsPath), and swift-toolchain on `PATH`.
const swiftPathVariable = "COHERE_DEV_SWIFT_PATH"

// testSwiftToolchain is the Swift toolchain budgetEnvironment hands the tests, asked once per steward process of
// the tools on `PATH`, since every command of a run is started under the same one. A variable so a test can ask
// stand-ins on a path of its own instead.
var testSwiftToolchain = sync.OnceValue(func() string {
	return swiftToolchainOn(settingOr(swiftPathVariable, os.Getenv("PATH")))
})

// swiftToolchainOn is the toolchain the tools on path name, as needs.SwiftToolchainVariable carries it
// (needs.InstalledSwiftToolchain), or empty when they don't answer.
func swiftToolchainOn(path string) string {
	// Ignored: a toolchain that doesn't answer is reported by the test that needs it, which asks it again itself.
	toolchain, _ := needs.InstalledSwiftToolchain(path)
	return toolchain
}

// swiftToolchainVerb prints the Swift toolchain, as needs.SwiftToolchainVariable carries it, for a runner that isn't
// the steward: release.yml, and anyone running a Swift-building test with go test (needs.SwiftToolchainCommand). It
// takes no token, since it starts no go.
const swiftToolchainVerb = "swift-toolchain"

// printSwiftToolchain is swiftToolchainVerb: it writes the toolchain the tools on path name to output, a line, and
// returns 0, or writes nothing and returns 1 when they don't answer, so a runner sets the variable only from an
// answer. Quietly, since off a Mac with no swift that is the usual case, and a Swift-building test that runs anyway
// says why its tools didn't answer (needs.SwiftToolchain).
func printSwiftToolchain(path string, output io.Writer) int {
	toolchain, installedError := needs.InstalledSwiftToolchain(path)
	if installedError != nil {
		return 1
	}
	if _, writeError := fmt.Fprintln(output, toolchain); writeError != nil {
		return 1
	}
	return 0
}

// budgetEnvironment is the environment a token's run starts its commands in: Go held to the token's threads, the
// cores it is worth, which name its packages too (goShareArguments), the caller's `GOFLAGS` kept less any -p,
// -trimpath always, and the token held, so a command started beneath it runs in this share rather than taking another.
// The token and the cores are said twice, in steward's own variables and in the standard's (stewardPoolCoresVariable).
// Nothing in it moves with the share but `GOMAXPROCS` and the two cores variables, which no test reads: the packages go
// on each go command's own line, so a run that borrowed tokens moves no test's cached result (#h99gvfj).
//
// -trimpath because without it Go keys every compile on the source's directory, so each member's worktree,
// and each gate's, compiled cohere from nothing: a fresh worktree's first fast tier took 211s and 1,630s
// of CPU at a commit the gate had just tested, and 52 to 63s with -trimpath, every package from the shared
// cache (2026-11-05). The machine's go env sets it, but setting `GOFLAGS` here overrides that file, so this
// run dropped it until it was written in (#system_cohere_tools).
//
// The Swift toolchain goes in too, as needs.SwiftToolchainVariable, which a test that builds cohere-swift reads
// (needs.SwiftToolchain) so go keys its result on the toolchain: go never sees the `swift --version` it starts, so
// after an Xcode update it replayed passes the old toolchain earned (#z31hzmy). One the caller had is replaced, so a
// value left in a shell never names another toolchain, and with no swift answering there is none, since those tests
// skip there.
//
// One cost, found by @system_cohere_go on 2026-11-05: under -trimpath the cache key for a main-module package
// leaves out its directory, so a cgo translation cached from one worktree comes back in another carrying the
// first one's `//line` paths, which may name files that are gone. cohere has no cgo outside fixtures. A
// package that adds some should be tested with -trimpath=false, as cohere-go's load does.
func budgetEnvironment(base []string, shape poolShape) []string {
	environment := make([]string, 0, len(base)+7)
	flags := []string{}
	for _, variable := range base {
		name, value, _ := strings.Cut(variable, "=")
		switch name {
		case "GOMAXPROCS", heldTokenVariable, coresVariable, stewardPoolTokenHeldVariable, stewardPoolCoresVariable,
			needs.SwiftToolchainVariable:
			continue
		case "GOFLAGS":
			for _, flag := range strings.Fields(value) {
				if flag != "-p" && !strings.HasPrefix(flag, "-p=") {
					flags = append(flags, flag)
				}
			}
			continue
		}
		environment = append(environment, variable)
	}
	if !slices.Contains(flags, trimpathFlag) {
		flags = append(flags, trimpathFlag)
	}
	cores := strconv.Itoa(shape.packages * shape.threads)
	environment = append(environment, "GOFLAGS="+strings.Join(flags, " "), "GOMAXPROCS="+strconv.Itoa(shape.threads),
		heldTokenVariable+"="+heldTokenValue, coresVariable+"="+cores,
		stewardPoolTokenHeldVariable+"="+stewardPoolTokenHeldValue, stewardPoolCoresVariable+"="+cores)
	if toolchain := testSwiftToolchain(); toolchain != "" {
		environment = append(environment, needs.SwiftToolchainVariable+"="+toolchain)
	}
	return environment
}

// goShareArguments is arguments, a go command's from its subcommand on, with the -p of the share environment holds
// after the subcommand: the packages its cores are worth at its threads, coresVariable over `GOMAXPROCS`, which
// budgetEnvironment wrote as packages times threads. A -p of the caller's own, later on the line, stands, as go takes a
// flag's last value. An environment that names no share, a command's outside any token, adds none, and go's default
// holds it to `GOMAXPROCS`.
func goShareArguments(environment []string, arguments []string) []string {
	cores, coresError := strconv.Atoi(environmentValue(environment, coresVariable))
	threads, threadsError := strconv.Atoi(environmentValue(environment, "GOMAXPROCS"))
	if len(arguments) == 0 || coresError != nil || threadsError != nil || threads < 1 || cores < threads {
		return arguments
	}
	return slices.Concat(arguments[:1], []string{"-p=" + strconv.Itoa(cores/threads)}, arguments[1:])
}

// environmentValue is name's value in environment as a child reads it, the last one named, or "".
func environmentValue(environment []string, name string) string {
	value := ""
	for _, variable := range environment {
		if named, isNamed := strings.CutPrefix(variable, name+"="); isNamed {
			value = named
		}
	}
	return value
}

// status prints the pool: its shape, who holds each token, and who waits in line, in the order the line is served.
func status() int {
	shape, readPoolShapeError := readPoolShape()
	if readPoolShapeError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", readPoolShapeError)
		return 2
	}
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", poolDirectoryError)
		return 1
	}
	fmt.Fprintf(
		streams.Output,
		"pool: %d tokens, each %d packages at a time on %d threads, nice %d (%s)\n",
		shape.tokens,
		shape.packages,
		shape.threads,
		testNiceness,
		directory,
	)
	quietNow, _ := quietHolds(directory, time.Now())
	for token := 1; token <= shape.tokens; token++ {
		holder := "free"
		if held := heldBy(directory, token); held != "" {
			holder = held
			if quietNow {
				holder += " (running inside the quiet window)"
			}
		}
		fmt.Fprintf(streams.Output, "  token %d: %s\n", token, holder)
	}
	fmt.Fprintln(streams.Output, cacheStatus(directory))
	fmt.Fprintln(streams.Output, goWorkStatus(directory))
	fmt.Fprintln(streams.Output, freeSpaceStatus(directory))
	fmt.Fprintln(streams.Output, quietStatus(directory, time.Now()))
	waiting := waiters(directory)
	fmt.Fprintf(streams.Output, "line: %d waiting\n", len(waiting))
	for place, waiter := range waiting {
		fmt.Fprintf(streams.Output, "  %s: %s\n", ordinal(place+1), waiter)
	}
	return 0
}

// heldBy says who holds a token, or nothing when it is free: its lock is what says so, not its holder file,
// which a run killed outright leaves behind. It looks with a shared lock, so any number of runs look at once and none
// takes another's look for a holder: a waiter that counted a free token as held, because the waiter beside it was
// looking too, would start its patience with the front of the line again (lineTurn), and with several looking often
// it might never run out (#d2qqhsh).
func heldBy(directory string, token int) string {
	lock, openError := os.OpenFile(lockPath(directory, token), os.O_RDWR, 0)
	if openError != nil {
		return ""
	}
	// Ignored: opened only to test its lock, and never written.
	defer lock.Close()
	// Ignored: a lock that can't be tested reads as held, the side on which no borrower takes it and status
	// never calls it free.
	if free, _ := tryShareLockFile(lock); free {
		unlockFile(lock)
		return ""
	}
	contents, readError := os.ReadFile(holderPath(directory, token))
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		return fmt.Sprintf("held, and its holder could not be read: %v", readError)
	}
	// A holder file not written yet is a run that took the lock and has not named itself.
	if line := strings.TrimSpace(string(contents)); line != "" {
		return line
	}
	return "held, by a run that has not named itself yet"
}

// waiters names every live ticket in line, in the order the line is served, by its pid, when it arrived, and for a
// commit gate that it is one and what it runs (ticketLine).
func waiters(directory string) []string {
	entries, readDirectoryError := os.ReadDir(queueDirectory(directory))
	if readDirectoryError != nil {
		return nil
	}
	lines := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		ticket, openError := os.OpenFile(filepath.Join(queueDirectory(directory), name), os.O_RDWR, 0)
		if openError != nil {
			continue
		}
		// Ignored: a ticket whose lock can't be tested is listed as a live waiter, the side on which no borrower
		// passes over someone in line.
		if taken, _ := tryLockFile(ticket); taken {
			// A waiter that is gone; the next waiter's look at the line removes it.
			unlockFile(ticket)
			_ = ticket.Close() // Ignored: opened only to test its lock, and never written.
			continue
		}
		// Only a commit gate's description is said: every other waiter is listed by its pid and arrival alone, as it
		// always was.
		what := []byte{}
		if commitGate, _, _ := readTicketName(name); commitGate {
			// Ignored: a gate whose description can't be read is still named, by its pid and arrival.
			what, _ = io.ReadAll(ticket)
		}
		_ = ticket.Close() // Ignored: opened only to test its lock and read, and never written.
		lines = append(lines, ticketLine(name, string(what)))
	}
	return lines
}
