package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// standInVariable names how the stand-in cohere behaves: this test binary, started as cohere, answers for the tree in
// its working directory by what answer.ts there says, and does no more.
const standInVariable = "CACHE_PROOF_STAND_IN"

// The ways the stand-in behaves.
const (
	// standInHonest replays what it kept, and answers again when answer.ts has changed.
	standInHonest = "Honest"
	// standInStale answers from what it kept whatever has changed since.
	standInStale = "Stale"
	// standInThirdStale is standInStale in the third folder a case is run in, and honest in the others.
	standInThirdStale = "ThirdStale"
	// standInUncached says it replayed nothing.
	standInUncached = "Uncached"
	// standInUnkept says it replayed nothing while answer.ts says waiting, as over an answer cohere never keeps.
	standInUnkept = "Unkept"
	// standInOrdered gives its cached answer in the words a cold run on two checkers gives.
	standInOrdered = "Ordered"
	// standInOrderedVerdict answers clean from its cache whatever answer.ts says, and so does a cold run of it on two
	// checkers.
	standInOrderedVerdict = "OrderedVerdict"
	// standInUnsettled words every answer otherwise, a cold one's too, so no two runs agree.
	standInUnsettled = "Unsettled"
	// standInSecond words its answer otherwise on a cached run over a tree the last one answered for, and no cold run
	// words it so.
	standInSecond = "Second"
	// standInMiswriting answers honestly, and a cached bare run of it writes other bytes than a cold one.
	standInMiswriting = "Miswriting"
	// standInKeptFix answers honestly, and a bare run of it writes other bytes when a run that only checks filled its
	// cache: a wrong fix kept beside a finding.
	standInKeptFix = "KeptFix"
	// standInRecounting says a bare run of it replayed nothing when a run that only checks filled its cache, as cohere
	// counts the files of the text it leaves.
	standInRecounting = "Recounting"
	// standInUncachedCheck says a run of it that only checks replayed nothing.
	standInUncachedCheck = "UncachedCheck"
	// standInNoting says a line on stderr when it is cached, and no cold run does.
	standInNoting = "Noting"
	// standInForgetting says a line on stderr when it is cold, and no cached run does.
	standInForgetting = "Forgetting"
	// standInOrderedSecond words its first cached answer as a cold run on two checkers does, and its second as none
	// does.
	standInOrderedSecond = "OrderedSecond"
	// standInOrderedReplay words its cached answers as standInOrdered does, and replays one whole, no phase run, over a
	// tree the last one answered for.
	standInOrderedReplay = "OrderedReplay"
	// standInCounting names a gap in its summary when it is cached, its lines and exit code a cold run's.
	standInCounting = "Counting"
	// standInThemed answers what theme.txt says, and replays its last answer whole while answer.ts and made.txt are
	// files it has seen, by their times: a run cache that forgot it had read theme.txt.
	standInThemed = "Themed"
	// standInFailing answers until answer.ts says broken, and then ends without a summary.
	standInFailing = "Failing"
	// standInSilent ends without a summary.
	standInSilent = "Silent"
)

// TestMain runs the stand-in in place of the tests when the variable names one, and otherwise seals every git and go
// command a test starts away from the machine's own configuration (sealed_git, own_go_cache).
func TestMain(suite *testing.M) {
	if behavior := os.Getenv(standInVariable); behavior != "" {
		os.Exit(standIn(standInFor(behavior), os.Args[1:]))
	}
	if sealError := errors.Join(sealed_git.Seal(), own_go_cache.Seal()); sealError != nil {
		panic(sealError)
	}
	code := suite.Run()
	fixtureCopiesError := fixture_copy.Remove()
	if fixtureCopiesError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}

	os.Exit(code)
}

// standInFor is how the stand-in named behaves in the folder it runs in, which decides for standInThirdStale alone.
func standInFor(named string) string {
	if named != standInThirdStale {
		return named
	}
	place, placeError := os.Getwd()
	if placeError != nil {
		panic(placeError)
	}
	if strings.Contains(place, "again-3") {
		return standInStale
	}
	return standInHonest
}

// standInSays writes to a stream of the stand-in's, and panics when it can't, since the test would read a short answer.
func standInSays(stream io.Writer, text string) {
	if _, writeError := io.WriteString(stream, text); writeError != nil {
		panic(writeError)
	}
}

// standIn prints one `--json` answer as cohere would and returns its exit code: a finding and exit code 1 when
// answer.ts says anything but clean, and none and 0 when it does.
func standIn(behavior string, arguments []string) int {
	if behavior == standInSilent {
		standInSays(os.Stderr, "the stand-in answers nothing\nand says why on two lines\n")
		return 2
	}
	contents, readError := os.ReadFile("answer.ts")
	if readError != nil {
		panic(readError)
	}
	said, words := strings.TrimSpace(string(contents)), "as made"
	if behavior == standInThemed {
		theme, themeError := os.ReadFile("theme.txt")
		if themeError != nil {
			panic(themeError)
		}
		said = strings.TrimSpace(string(theme))
	}
	isCold := slices.Contains(arguments, "--no-cache")
	if behavior == standInFailing && said == "broken" {
		return standIn(standInSilent, arguments)
	}
	if behavior == standInNoting && !isCold || behavior == standInForgetting && isCold {
		standInSays(os.Stderr, "note: something was not checked here\n")
	}
	if count := os.Getenv(checkersVariable); count != "" {
		standInSays(os.Stderr, "checkers: "+count+", under "+checkersVariable+"\n")
	}
	if slices.Contains([]string{standInOrdered, standInOrderedSecond, standInOrderedReplay}, behavior) &&
		(!isCold || os.Getenv(checkersVariable) == "2") {
		words = "in another order"
	}
	folder := ".cache"
	if index := slices.Index(arguments, "--cache-directory"); index >= 0 {
		folder = arguments[index+1]
	}
	isWriting, isChecked := !slices.Contains(arguments, "--no-fix"), false
	if isWriting {
		if !isCold {
			// Used up, as cohere keeps the findings of the text a writing run leaves in place of the ones it fixed.
			isChecked = os.Remove(filepath.Join(folder, "checked.txt")) == nil
		}
		standInWrites(!isCold && (behavior == standInMiswriting || behavior == standInKeptFix && isChecked))
	}
	replayed, isWhole := 0, false
	if !isCold {
		place := filepath.Join(folder, "kept.txt")
		if behavior == standInThemed {
			place = filepath.Join(folder, "kept-"+standInTimes("answer.ts", "made.txt"))
		}
		if kept, keptError := os.ReadFile(place); keptError == nil {
			replayed = 9
			isWhole = behavior == standInOrderedReplay && string(kept) == said
			if behavior == standInStale || behavior == standInThemed {
				said = string(kept)
				isWhole = behavior == standInThemed
			}
			if (behavior == standInSecond || behavior == standInOrderedSecond) && string(kept) == said {
				words = "as the run cache made it"
			}
		}
		if makeError := os.MkdirAll(folder, 0o755); makeError != nil {
			panic(makeError)
		}
		if writeError := os.WriteFile(place, []byte(said), 0o644); writeError != nil {
			panic(writeError)
		}
		if !isWriting {
			if writeError := os.WriteFile(filepath.Join(folder, "checked.txt"), nil, 0o644); writeError != nil {
				panic(writeError)
			}
		}
	}
	if behavior == standInUncached || behavior == standInUnkept && said == "waiting" ||
		behavior == standInRecounting && isChecked || behavior == standInUncachedCheck && !isWriting {
		replayed = 0
	}
	if behavior == standInOrderedVerdict && (!isCold || os.Getenv(checkersVariable) == "2") {
		said = "clean"
	}
	if behavior == standInUnsettled {
		words = fmt.Sprintf("by process %d", os.Getpid())
	}
	verdict, exitCode := "pass", 0
	if said != "clean" {
		verdict, exitCode = "fail", 1
		const finding = `{"kind":"finding","path":"answer.ts","rule":"stand-in","message":%q}` + "\n"
		standInSays(os.Stdout, fmt.Sprintf(finding, said+" "+words))
	}
	gaps := 0
	if behavior == standInCounting && !isCold {
		gaps = 1
	}
	if isWhole {
		const whole = `{"kind":"summary","verdict":%q,"gaps":0,"filesInScope":10,"checked":0,"cached":10,"phases":[],` +
			`"cache":{"replayed":true,"filesReplayed":10,"off":false}}` + "\n"
		standInSays(os.Stdout, fmt.Sprintf(whole, verdict))
		return exitCode
	}
	const summary = `{"kind":"summary","verdict":%q,"gaps":%d,"seconds":%d,"filesInScope":10,"checked":%d,` +
		`"cached":%d,"cache":{"replayed":false,"filesReplayed":%d,"typesReplayed":%d,"off":%t},` +
		`"phases":[{"name":"types","outcome":"ran","seconds":1},{"name":"lint","outcome":"ran","seconds":1}]}` + "\n"
	standInSays(os.Stdout, fmt.Sprintf(summary, verdict, gaps, os.Getpid(), 10-replayed, replayed, replayed,
		replayed, isCold))
	return exitCode
}

// standInTimes is when each of names last changed, and nothing for one that isn't there.
func standInTimes(names ...string) string {
	times := ""
	for _, name := range names {
		if information, statError := os.Stat(name); statError == nil {
			times += fmt.Sprintf("%s-%d-", name, information.ModTime().UnixNano())
		}
	}
	return times
}

// standInWrites is a bare run's own part: it rewrites answer.ts, which a walk that left it so would answer for in the
// commit's place, says so, and leaves a file beside it to show that a bare run ran.
func standInWrites(wrongly bool) {
	contents := "fixed"
	if wrongly {
		contents = "fixed otherwise"
	}
	for name, text := range map[string]string{"answer.ts": contents, "written.txt": ""} {
		if writeError := os.WriteFile(name, []byte(text), 0o644); writeError != nil {
			panic(writeError)
		}
	}
	standInSays(os.Stdout, `{"kind":"formatted","path":"answer.ts"}`+"\n")
}

// standInCohere is a script that starts this test binary as the stand-in behaving as named. Its variable is set by the
// script, so parallel tests each have their own.
func standInCohere(test *testing.T, behavior string) string {
	test.Helper()
	place := filepath.Join(test.TempDir(), "cohere")
	script := fmt.Sprintf("#!/bin/sh\n%s=%s exec '%s' \"$@\"\n", standInVariable, behavior, os.Args[0])
	if writeError := executable_testing.WriteFile(place, []byte(script), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return place
}

// repositoryOf is a new repository whose commits, one for each of answers, write it to answer.ts, and their own number
// to number.json, so a commit whose answer is the last one's still changes a file cohere reads.
func repositoryOf(test *testing.T, answers ...string) string {
	test.Helper()
	root := test.TempDir()
	git := func(arguments ...string) {
		if _, gitError := gitOutput(root, append([]string{"-c", "user.name=test", "-c", "user.email=test@test.invalid"},
			arguments...)...); gitError != nil {
			test.Fatal(gitError)
		}
	}
	git("init", "--quiet")
	for index, each := range answers {
		for name, text := range map[string]string{"answer.ts": each, "number.json": strconv.Itoa(index)} {
			if writeError := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		git("add", "--all")
		git("commit", "--quiet", "--message", fmt.Sprintf("answer %d", index))
	}
	return root
}
