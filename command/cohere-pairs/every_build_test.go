//go:build unix

// Each stand-in Go child is a symbolic link to this test binary, which Windows makes only with a privilege the tests
// are not given, so the file builds on Unix.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// standInGoChildVariable tells this test binary, run as the cohere standInGoChild links, to play that cohere's Go
// child, holding its part as JSON.
const standInGoChildVariable = "COHERE_PAIRS_STAND_IN_GO_CHILD"

// goChildAnswer is how a stand-in Go child answers the probe: what it writes to stdout, then to stderr, and the code
// it exits with.
type goChildAnswer struct {
	Output   string
	Errors   string
	ExitCode int
}

// standInGoChildPart is a stand-in Go child's part: the root whose probe it answers, its answer, and the file it writes
// any other command line's arguments to.
type standInGoChildPart struct {
	Root   string
	Answer goChildAnswer
	Asked  string
}

// init plays a stand-in Go child when standInGoChildVariable asks. The Go child is run with its own arguments, which
// name no test, so the part is played here, before the test binary reads its flags, and the test starts no process
// but its own.
func init() {
	encoded := os.Getenv(standInGoChildVariable)
	if encoded == "" {
		return
	}
	answer := goChildAnswer{ExitCode: 2}
	part := standInGoChildPart{}
	if decodeError := json.Unmarshal([]byte(encoded), &part); decodeError != nil {
		answer.Errors = decodeError.Error() + "\n"
	} else {
		answer = playGoChild(part, os.Args[1:])
	}
	// Ignored: what never arrived is an answer the probe reads as missing, which fails the test.
	_, _ = os.Stdout.WriteString(answer.Output)
	_, _ = os.Stderr.WriteString(answer.Errors) // Ignored: as the line above.
	os.Exit(answer.ExitCode)
}

// playGoChild is a stand-in Go child given arguments, returning how it answers: the part's answer when asked the
// probe's exact command line at the part's root, and otherwise nothing and exit 0, once it has written the arguments,
// one to a line, to the part's asked file, as a run of the Go child does.
func playGoChild(part standInGoChildPart, arguments []string) goChildAnswer {
	if strings.Join(arguments, " ") == "go-language --contract 4 --root "+part.Root+" --version --host-build-only" {
		return part.Answer
	}
	asked := ""
	for _, argument := range arguments {
		asked += argument + "\n"
	}
	if writeError := os.WriteFile(part.Asked, []byte(asked), 0o644); writeError != nil {
		return goChildAnswer{Errors: writeError.Error() + "\n", ExitCode: 1}
	}
	return goChildAnswer{}
}

// standInGoChild links a cohere, at a directory of its own, to this test binary, and returns it with the environment
// that makes it a Go child answering the probe at root with answer and writing any other command line to asked, beside
// it.
func standInGoChild(test *testing.T, root string, answer goChildAnswer) (string, []string) {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	directory := test.TempDir()
	binary := filepath.Join(directory, "cohere")
	if linkError := os.Symlink(executable, binary); linkError != nil {
		test.Fatal(linkError)
	}
	encoded, encodeError := json.Marshal(standInGoChildPart{
		Root:   root,
		Answer: answer,
		Asked:  filepath.Join(directory, "asked"),
	})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	return binary, append(os.Environ(), standInGoChildVariable+"="+string(encoded))
}

// Each side's Go child is asked once whether it takes `--host-build-only` (#qqyq61s): one that answers is from after
// every build became the default and is given nothing, one that refuses the switch by name, as a cohere from before
// the flip does, is given `--other-builds`, and one that does anything else refuses the pair, naming the binary.
func TestEachSideIsAskedForEveryBuildInItsOwnWords(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for _, side := range []struct {
		name   string
		answer goChildAnswer
		want   []string
	}{
		{"a cohere after the flip", goChildAnswer{Output: "{\"kind\":\"provenance\"}\n"}, nil},
		{"a cohere before the flip", goChildAnswer{Errors: hostBuildOnlyUnknown + ".\n", ExitCode: 2},
			[]string{"--other-builds"}},
	} {
		binary, environment := standInGoChild(test, root, side.answer)
		given, probeError := everyBuildArguments(binary, root, environment)
		if probeError != nil || !slices.Equal(given, side.want) {
			test.Errorf("%s is given %q (%v), want %q", side.name, given, probeError, side.want)
		}
	}
	for name, answer := range map[string]goChildAnswer{
		"refused for another reason": {Errors: "No --root was given.\n", ExitCode: 2},
		"crashed":                    {ExitCode: 1},
	} {
		binary, environment := standInGoChild(test, root, answer)
		if given, probeError := everyBuildArguments(binary, root, environment); probeError == nil ||
			!strings.Contains(probeError.Error(), binary) {
			test.Errorf("a cohere that %s is given %q, want the pair refused naming %s: %v", name, given, binary,
				probeError)
		}
	}
}

// A run of a side's Go child is given what the probe found that side needs to check every build, after the run's own
// arguments, so a base from before the flip checks every build as the branch does (#qqyq61s).
func TestARunGivesTheSideItsEveryBuildArguments(test *testing.T) {
	test.Parallel()
	corpus := test.TempDir()
	binary, environment := standInGoChild(test, corpus, goChildAnswer{})
	planned := plannedRun{corpus: "root", round: 1, side: sideBase, mode: modeNoCache}
	runGoChild(builtBinary{side: sideBase, path: binary, everyBuildArguments: []string{"--other-builds"}}, corpus,
		planned, test.TempDir(), environment, test.TempDir())
	asked, readError := os.ReadFile(filepath.Join(filepath.Dir(binary), "asked"))
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{"go-language", "--contract", "4", "--root", corpus, "--no-fix", "--other-builds", "--no-cache"}
	if got := strings.Fields(string(asked)); !slices.Equal(got, want) {
		test.Errorf("the Go child was asked %q, want %q", got, want)
	}
}
