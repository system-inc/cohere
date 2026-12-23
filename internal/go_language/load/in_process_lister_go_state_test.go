package load

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// chattySaying is the line chattyCacheProgram says on its standard error each time go starts it.
const chattySaying = "chatty cache: serving"

// chattyCacheProgram is a Go cache program that says chattySaying on its standard error as it starts, as Loom's
// runner's verdict cache says a line on every go command, and then serves go as a cache that holds nothing: it knows
// get and close alone, so go never asks it to put (cmd/go's ProgCache.Put), and it misses every get. It reads each
// request's ID from the start of its line, where go encodes it first, since `ActionID` ends in the same letters, and
// skips the empty line go writes after each request. A working program, since one that only says its line and exits
// fails every go command that opens the cache, which is no run the lister could have answered.
const chattyCacheProgram = "#!/bin/sh\n" +
	"echo '" + chattySaying + "' >&2\n" +
	"echo '{\"ID\":0,\"KnownCommands\":[\"get\",\"close\"]}'\n" +
	"while IFS= read -r line; do\n" +
	"\tidentifier=$(printf '%s\\n' \"$line\" | sed -n 's/^{\"ID\":\\([0-9]*\\).*/\\1/p')\n" +
	"\t[ -n \"$identifier\" ] || continue\n" +
	"\tcase \"$line\" in\n" +
	"\t*'\"Command\":\"close\"'*) echo \"{\\\"ID\\\":$identifier}\"; exit 0 ;;\n" +
	"\t*) echo \"{\\\"ID\\\":$identifier,\\\"Miss\\\":true}\" ;;\n" +
	"\tesac\n" +
	"done\n"

// chattyCacheEnvironment writes chattyCacheProgram to a directory of the test's own and is environment with
// `GOCACHEPROG` naming it.
func chattyCacheEnvironment(test *testing.T, environment []string) []string {
	test.Helper()
	program := filepath.Join(test.TempDir(), "chatty-cache")
	if writeError := executable_testing.WriteFile(program, []byte(chattyCacheProgram), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return append(slices.Clone(environment), "GOCACHEPROG="+program)
}

// rawListerCommand is what listerCommands[index] prints in goEnvironment's workspace under its whole environment,
// beside its guard's copy of the go.work as goOutput runs it, but with the Go cache the environment names: the
// command as the lister ran it before it had a cache of its own.
func rawListerCommand(test *testing.T, goEnvironment *GoEnvironment, index int) ([]byte, []byte) {
	test.Helper()
	command := exec.Command("go", listerCommands[index]...)
	// The workspace is the test's own, outside this module, so Go's test cache has nothing of ours the command reads
	// to miss.
	command.Dir = build_inputs.OutsideModule(test, goEnvironment.workspace)
	command.Env = append(slices.Clone(goEnvironment.fullEnvironment), "PWD="+goEnvironment.workspace)
	output, standardError, runError := goEnvironment.guard.output(command)
	if runError != nil {
		test.Fatalf("go %s: %v: %s", strings.Join(listerCommands[index], " "), runError, standardError)
	}
	return output, standardError
}

// A Go cache program that says a line on go's standard error, as Loom's runner's verdict cache does on every go
// command, leaves the in-process lister answering: its two go commands run with a cache of their own and no program,
// so the program's line never reads as go list's doubt (#any8xxx). The program is proven to run under go, and to say
// its line there, in the same environment, so the lister's answer is the fix's and not a quiet fixture's.
func TestAChattyCacheProgramLeavesTheListerOn(test *testing.T) {
	test.Parallel()
	workspace, environment := writeSharedBuildList(test, sharedBuildListFiles)
	goEnvironment := goEnvironmentOf(test, workspace, chattyCacheEnvironment(test, environment))
	if _, said := rawListerCommand(test, goEnvironment, buildContext); !strings.Contains(string(said), chattySaying) {
		test.Fatalf("go list under the cache program said %q, without the program's line, so the fixture proves "+
			"nothing", said)
	}
	// The go.work's root holds no module, so the patterns are its modules', as a run there names them.
	listed, doubt := listInProcess(goEnvironment, []string{"example.com/first/...", "example.com/second/..."}, nil,
		nil, nil, nil)
	if doubt != "" {
		test.Fatalf("the in-process lister did not answer under a chatty cache program: %s", doubt)
	}
	if len(listed.roots) == 0 {
		test.Error("the in-process lister listed no roots, so its answer proves nothing")
	}
}

// Both of the lister's go commands print the same bytes with a cache of their own, with the environment's cache and
// no program, and with the environment's cache served through a cache program, so running them with a cache of their
// own changes nothing the lister reads: the build list reads no cache, and the build context reads only go's index of
// the unsafe package's directory, made from its files (#any8xxx).
func TestTheListerStateIsTheSameUnderAnyGoCache(test *testing.T) {
	test.Parallel()
	workspace, environment := writeSharedBuildList(test, sharedBuildListFiles)
	plain := goEnvironmentOf(test, workspace, environment)
	chatty := goEnvironmentOf(test, workspace, chattyCacheEnvironment(test, environment))
	outputs, failures := chatty.listerState.fetch(chatty, nil)
	for index := range listerCommands {
		if failures[index] != nil {
			test.Fatalf("go %s: %v", strings.Join(listerCommands[index], " "), failures[index])
		}
		withoutProgram, _ := rawListerCommand(test, plain, index)
		throughProgram, _ := rawListerCommand(test, chatty, index)
		if len(withoutProgram) == 0 {
			test.Fatalf("go %s printed nothing, so the comparison proves nothing",
				strings.Join(listerCommands[index], " "))
		}
		if !bytes.Equal(outputs[index], withoutProgram) || !bytes.Equal(throughProgram, withoutProgram) {
			test.Errorf("go %s printed\n%s\nwith a cache of its own and\n%s\nthrough the cache program, want "+
				"both as without one\n%s", strings.Join(listerCommands[index], " "), outputs[index], throughProgram,
				withoutProgram)
		}
	}
}

// What go list itself says on standard error while it exits cleanly, as go list -e warns that a pattern matched no
// packages, stays a doubt with its own cache and under a chatty cache program, so the lister still declines for every
// doubt go list raises, and the doubt is go list's words alone.
func TestGoListsOwnWarningStaysADoubt(test *testing.T) {
	test.Parallel()
	workspace, environment := writeSharedBuildList(test, sharedBuildListFiles)
	goEnvironment := goEnvironmentOf(test, workspace, chattyCacheEnvironment(test, environment))
	output, outputError := goOutput(goEnvironment.guard, workspace, goEnvironment.fullEnvironment,
		[]string{"list", "-e", "-f", "{{.ImportPath}}", "example.com/first/nowhere/..."})
	if outputError == nil {
		test.Fatalf("go list's warning was no doubt, and it printed %q", output)
	}
	if said := outputError.Error(); !strings.Contains(said, "matched no packages") ||
		strings.Contains(said, chattySaying) {
		test.Errorf("the doubt is %q, want go list's warning that the pattern matched no packages alone", said)
	}
}

// A run that keeps a Go cache for its lister (Children.ListerGoCache) runs the lister's go commands in it, under a
// chatty cache program too: the folder is made when missing, holds go's cache once the state is fetched, and stays
// for the next run, which reads the same folder. The tests above read no kept folder, so each runs with a temporary
// cache of its own.
func TestTheListersKeptGoCacheIsMadeAndKept(test *testing.T) {
	test.Parallel()
	workspace, environment := writeSharedBuildList(test, sharedBuildListFiles)
	kept := filepath.Join(test.TempDir(), "system", "go", "lister-go-cache")
	chatty := chattyCacheEnvironment(test, environment)
	for run := range 2 {
		goEnvironment, environmentError := ReadGoEnvironment(workspace, chatty, nil, &Children{ListerGoCache: kept})
		if environmentError != nil {
			test.Fatal(environmentError)
		}
		_, failures := goEnvironment.listerState.fetch(goEnvironment, nil)
		if doubt := listerStateDoubt(failures); doubt != "" {
			test.Fatalf("run %d's lister state failed: %s", run+1, doubt)
		}
		// go writes a README into every cache it opens, the one file it makes there whatever it caches.
		if _, statError := os.Stat(filepath.Join(kept, "README")); statError != nil {
			test.Fatalf("after run %d the kept folder holds no Go cache: %v", run+1, statError)
		}
	}
}
