package release

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/provenance"
)

// givenAnswer is a containsCommit that gives the answer it was made with and keeps the question it was
// asked, so each test below holds one of git's three answers without starting git.
type givenAnswer struct {
	isContained   bool
	containsError error

	askedDirectory string
	askedCommit    string
}

func (answer *givenAnswer) contains(moduleDirectory string, commit string) (bool, error) {
	answer.askedDirectory, answer.askedCommit = moduleDirectory, commit
	return answer.isContained, answer.containsError
}

// git's three answers to `git merge-base --is-ancestor <commit> HEAD`, recorded on 2026-11-25 with git 2.54.0
// (Apple Git-157) on macOS 27.2.1 in a repository of two commits, checked out at the first: asked about the
// first, it printed nothing and exited 0; about the second, on a branch the checkout does not contain, nothing
// and 1; about 0000000000000000000000000000000000000000, which it has never seen, this line and 128.
const gitUnknownCommitOutput = "fatal: Not a valid commit name 0000000000000000000000000000000000000000\n"

// errorGitCannotTell is what judgeAncestry makes of git's exit 128 above, which is what a shallow clone looks
// like: exec's words for the exit, then what git printed.
var errorGitCannotTell = errors.New("exit status 128\n" + strings.TrimSpace(gitUnknownCommitOutput))

// exitCodeVariable asks a run of this test binary to exit with its value, from inside
// TestGitsAncestryAnswersAreJudged, so the test holds a real *exec.ExitError for each of git's exit codes
// without starting git.
const exitCodeVariable = "COHERE_TEST_ANCESTRY_EXIT_CODE"

// exitedWith runs this test binary to exit with code and returns the error exec gave for it.
func exitedWith(test *testing.T, code int) error {
	test.Helper()

	command := exec.Command(os.Args[0], "-test.run=^TestGitsAncestryAnswersAreJudged$")
	command.Env = append(os.Environ(), exitCodeVariable+"="+strconv.Itoa(code))
	runError := command.Run()
	var exitError *exec.ExitError
	if !errors.As(runError, &exitError) || exitError.ExitCode() != code {
		test.Fatalf("the test binary, asked to exit with %d, returned %v", code, runError)
	}
	return runError
}

// TestGitsAncestryAnswersAreJudged holds the mapping from git's answer to a verdict: exit 0 contains, 1 does
// not, and anything else, or a git that never ran, cannot tell and says what git printed. The exits are this
// test binary's own, run to exit with each code, so each is the *exec.ExitError a real git would give.
func TestGitsAncestryAnswersAreJudged(test *testing.T) {
	test.Parallel()

	// The run exitedWith asks for: it exits here, before judging anything.
	if code := os.Getenv(exitCodeVariable); code != "" {
		exitCode, parseError := strconv.Atoi(code)
		if parseError != nil {
			test.Fatal(parseError)
		}
		os.Exit(exitCode)
	}

	if isContained, judgeError := judgeAncestry(nil, nil); judgeError != nil || !isContained {
		test.Errorf("git's exit 0 was judged contained %v (%v), want contained", isContained, judgeError)
	}
	if isContained, judgeError := judgeAncestry(exitedWith(test, 1), nil); judgeError != nil || isContained {
		test.Errorf("git's exit 1 was judged contained %v (%v), want not contained", isContained, judgeError)
	}

	for _, outputError := range []error{
		exitedWith(test, 128),
		errors.New("exec: \"git\": executable file not found"),
	} {
		isContained, judgeError := judgeAncestry(outputError, []byte(gitUnknownCommitOutput))
		if judgeError == nil || isContained {
			test.Errorf(
				"%v was judged contained %v with no error, so git's silence could pass",
				outputError,
				isContained,
			)
			continue
		}
		if !errors.Is(judgeError, outputError) ||
			!strings.Contains(judgeError.Error(), strings.TrimSpace(gitUnknownCommitOutput)) {
			test.Errorf("the cannot-tell error drops git's exit or what it printed: %v", judgeError)
		}
	}
	if _, judgeError := judgeAncestry(exitedWith(test, 128), []byte(gitUnknownCommitOutput)); judgeError == nil ||
		judgeError.Error() != errorGitCannotTell.Error() {
		test.Errorf("git's exit 128 was judged %v, and the refusal tests hand in %v", judgeError, errorGitCannotTell)
	}
}

// TestTheAncestryQuestionIsAskedOfHead holds the arguments gitContainsCommit gives git, since no test starts git: the
// question is whether the module's `HEAD` has the commit in its history. What it can't hold is a gitContainsCommit
// that runs something else, or skips git and answers itself.
func TestTheAncestryQuestionIsAskedOfHead(test *testing.T) {
	test.Parallel()

	want := []string{"-C", "the module", "merge-base", "--is-ancestor", MinimumReleaseCommit, "HEAD"}
	if arguments := ancestryArguments("the module", MinimumReleaseCommit); !slices.Equal(arguments, want) {
		test.Errorf("git is asked %q, want %q", arguments, want)
	}
}

// TestReleaseProceedsFromACommitContainingTheMinimum is the positive half. Without it, a check that
// refused everything would pass the controls below. It holds the question too: the minimum, asked of the
// module being released.
func TestReleaseProceedsFromACommitContainingTheMinimum(test *testing.T) {
	test.Parallel()

	answer := &givenAnswer{isContained: true}
	if requireAncestorError := requireAncestor(
		answer.contains,
		"the module",
		MinimumReleaseCommit,
		"the reason",
	); requireAncestorError != nil {
		test.Fatalf("a checkout containing the minimum was refused: %v", requireAncestorError)
	}
	if answer.askedDirectory != "the module" || answer.askedCommit != MinimumReleaseCommit {
		test.Fatalf(
			"asked whether %q contains %s, and the question is whether \"the module\" contains %s",
			answer.askedDirectory,
			answer.askedCommit,
			MinimumReleaseCommit,
		)
	}
}

// TestReleaseRefusesACommitMissingTheMinimum is the known-dirty control: the minimum exists in the
// repository but not in the history being released, and the refusal says why.
func TestReleaseRefusesACommitMissingTheMinimum(test *testing.T) {
	test.Parallel()

	answer := &givenAnswer{isContained: false}
	requireAncestorError := requireAncestor(
		answer.contains,
		"the module",
		MinimumReleaseCommit,
		"the reason it matters",
	)
	if requireAncestorError == nil {
		test.Fatal("a checkout missing the minimum was allowed to release")
	}
	if !strings.Contains(requireAncestorError.Error(), "the reason it matters") {
		test.Fatalf("the refusal does not carry the reason: %v", requireAncestorError)
	}
}

// TestReleaseRefusesWhenGitCannotTell holds the third exit code. A minimum git has never seen must not
// read as a pass, and the refusal carries what git printed.
func TestReleaseRefusesWhenGitCannotTell(test *testing.T) {
	test.Parallel()

	answer := &givenAnswer{containsError: errorGitCannotTell}
	requireAncestorError := requireAncestor(answer.contains, "the module", strings.Repeat("0", 40), "the reason")
	if requireAncestorError == nil {
		test.Fatal("a minimum git could not find was treated as present")
	}
	if !strings.Contains(requireAncestorError.Error(), "cannot tell") {
		test.Fatalf("an undecidable check was reported as a plain refusal: %v", requireAncestorError)
	}
	if !errors.Is(requireAncestorError, errorGitCannotTell) {
		test.Fatalf("the refusal drops what git printed: %v", requireAncestorError)
	}
}

// TestBuildRefusesBeforeTheMinimum proves build asks, which the tests above cannot: they drive
// requireAncestor directly and would pass with the call deleted from build. The module is an empty
// directory, so a refusal for anything build reads after the minimum would name something else.
func TestBuildRefusesBeforeTheMinimum(test *testing.T) {
	test.Parallel()

	module := test.TempDir()
	answer := &givenAnswer{isContained: false}
	_, buildError := build(
		Options{Version: "1.0.0", ModuleDirectory: module, OutputDirectory: test.TempDir()},
		answer.contains,
	)
	if buildError == nil {
		test.Fatal("Build released from a repository that never contained the minimum commit")
	}
	// Refused for the minimum, by name. Any earlier refusal also returns an error, and passed this test
	// unnoticed when the copyright check first stopped the fixture on a missing license.
	if !strings.Contains(buildError.Error(), provenance.ShortCommit(MinimumReleaseCommit)) {
		test.Fatalf("Build refused, but not for the minimum commit: %v", buildError)
	}
	if answer.askedDirectory != module || answer.askedCommit != MinimumReleaseCommit {
		test.Fatalf(
			"build asked whether %q contains %s, and the question is whether %s contains %s",
			answer.askedDirectory,
			answer.askedCommit,
			module,
			MinimumReleaseCommit,
		)
	}
}
