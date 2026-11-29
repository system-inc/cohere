package release

import (
	"errors"
	"strings"
	"testing"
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

// errorGitCannotTell is what gitContainsCommit returns for git's exit 128 above, which is what a shallow clone
// looks like.
var _, errorGitCannotTell = judgeContainsCommit(128, []byte(gitUnknownCommitOutput))

// TestGitsAncestryAnswersAreJudged holds the mapping from git's exit code to an answer: 0 contains, 1 does not,
// and anything else cannot tell, saying what git printed.
func TestGitsAncestryAnswersAreJudged(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		exitCode    int
		output      string
		isContained bool
	}{
		{0, "", true},
		{1, "", false},
	} {
		isContained, judgeError := judgeContainsCommit(testCase.exitCode, []byte(testCase.output))
		if judgeError != nil || isContained != testCase.isContained {
			test.Errorf(
				"git's exit %d was judged contained %v (%v), want contained %v",
				testCase.exitCode,
				isContained,
				judgeError,
				testCase.isContained,
			)
		}
	}

	if errorGitCannotTell == nil {
		test.Fatal("git's exit 128 was judged an answer, so a commit git has never seen could pass")
	}
	if !strings.Contains(errorGitCannotTell.Error(), strings.TrimSpace(gitUnknownCommitOutput)) {
		test.Fatalf("the cannot-tell error drops what git printed: %v", errorGitCannotTell)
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
	if !strings.Contains(buildError.Error(), ShortCommit(MinimumReleaseCommit)) {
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
