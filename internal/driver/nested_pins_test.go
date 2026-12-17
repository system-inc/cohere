//go:build unix

// Built on Unix with the stamped binaries stampedCohere makes (shipped_swift_binary_test.go), since a test binary is a
// local build and no pin judges one.

package driver

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// nestedPinRelease is the release the stamped binary these tests run says it is.
const nestedPinRelease = "0.2.1300"

// runStamped runs the stamped binary in directory, under home, with arguments as a command line would give them, and
// returns its standard output and error apart, and its exit code.
func runStamped(test *testing.T, binary string, directory string, home string, arguments ...string) (
	string,
	string,
	int,
) {
	test.Helper()
	command := exec.Command(binary, verboseArguments(arguments)...)
	command.Dir = directory
	command.Env = append(os.Environ(), "HOME="+home, "COHERE_VERDICT_FD=")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	runError := command.Run()
	code := 0
	if exitError, isExit := runError.(*exec.ExitError); isExit {
		code = childExitCode(test, exitError)
	} else if runError != nil {
		test.Fatalf("running %s: %v", binary, runError)
	}
	return stdout.String(), stderr.String(), code
}

// A submodule whose own Cohere.ts pins a cohere release the running one is not is judged all the same, and the footer
// says so once, as `--json` does, the same on a replay (#r1wsj43, S6). A submodule pinning the running release, and
// one pinning none, are said nothing of. The binary is stamped as a release, as a published one is.
func TestANestedPinTheRunningReleaseDoesNotMeetIsSaid(test *testing.T) {
	test.Parallel()
	binary := stampedCohere(test, nestedPinRelease)
	fixture := newRunCacheFixture(test)
	fixture.write(".gitmodules", "[submodule \"source/library\"]\n\tpath = source/library\n\turl = ../library\n"+
		"[submodule \"source/current\"]\n\tpath = source/current\n\turl = ../current\n"+
		"[submodule \"source/unpinned\"]\n\tpath = source/unpinned\n\turl = ../unpinned\n")
	for _, submodule := range []string{"library", "current", "unpinned"} {
		fixture.write("source/"+submodule+"/.git", "gitdir: ../../.git/modules/"+submodule+"\n")
		fixture.write("source/"+submodule+"/Thing.ts", "export const thing = 1;\n")
	}
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(`{"cohere":"0.2.1213","rules":{}}`))
	fixture.write("source/current/Cohere.ts",
		settings_fixture.CohereTypeScript(`{"cohere":"`+nestedPinRelease+`","rules":{}}`))
	fixture.commit()
	run := func(cached bool, arguments ...string) string {
		test.Helper()
		commandLine := append(append([]string{}, arguments...), "--no-format")
		if !cached {
			commandLine = append(commandLine, "--no-cache")
		}
		stdout, stderr, _ := runStamped(test, binary, fixture.root, fixture.home, commandLine...)
		return stdout + stderr
	}

	const segment = "• source/library pins cohere 0.2.1213, judged by " + nestedPinRelease
	const field = `"nestedPins":[{"repository":"source/library","settingsFile":"source/library/Cohere.ts",` +
		`"pin":"0.2.1213","judgedBy":"` + nestedPinRelease + `"}]`
	cold := run(false, "--no-fix")
	if strings.Count(cold, segment) != 1 || strings.Contains(cold, "source/current pins") ||
		strings.Contains(cold, "source/unpinned pins") {
		test.Errorf("the footer does not carry %q once and alone:\n%s", segment, cold)
	}
	if json := run(false, "--no-fix", "--json"); !strings.Contains(json, field) {
		test.Errorf("--json does not carry %s:\n%s", field, json)
	}
	run(true, "--no-fix")
	run(true, "--no-fix")
	if replay := run(true, "--no-fix"); !isRunCacheReplay(replay) || !strings.Contains(replay, segment) {
		test.Errorf("a replay does not carry %q:\n%s", segment, replay)
	}
}

// A submodule's unmet pin refuses nothing a run started at the root does (#r1wsj43, S6): its lint passes and says the
// pin, and `--print-configuration` for a file in it answers by the submodule's own settings and notes the pin, as the
// run's own unmet pin would refuse. The binary is stamped as a release, so the settings loaders judge the pin.
func TestANestedPinRefusesNeitherTheLintNorThePrintedConfiguration(test *testing.T) {
	test.Parallel()
	binary := stampedCohere(test, nestedPinRelease)
	root := writeLibraryRepository(test, `{"extends":"cohere:typescript"}`,
		`{"extends":"cohere:typescript","cohere":"0.2.1213","rules":{"no-debugger":"off"}}`,
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": "export const thing = 1;\n"})
	const segment = "library pins cohere 0.2.1213, judged by " + nestedPinRelease

	stdout, stderr, code := runStamped(test, binary, root, test.TempDir(), "--no-fix", "--lint", "--no-cache")
	if code != 0 || !strings.Contains(stdout+stderr, "• "+segment) {
		test.Errorf("the lint run: exit %d, want 0 and %q:\n%s%s", code, segment, stdout, stderr)
	}

	stdout, stderr, code = runStamped(test, binary, root, test.TempDir(), "--print-configuration", "library/Thing.ts")
	var printed struct {
		Rules map[string][]json.RawMessage `json:"rules"`
	}
	if code != 0 || !strings.Contains(stderr, "note: "+segment) || json.Unmarshal([]byte(stdout), &printed) != nil {
		test.Fatalf("--print-configuration: exit %d, want 0, the note %q and the view:\n%s%s", code, segment, stdout,
			stderr)
	}
	if got := printed.Rules["no-debugger"]; len(got) == 0 || string(got[0]) != "0" {
		test.Errorf("no-debugger printed as %s, want [0] by the library's own settings", got)
	}
}

// A running release that does not read as a version is named on the pin's words rather than left blank, and never
// skipped as a local build is: a dev build says it is one, and a release stamped unreadable is a broken build whose
// pin would otherwise read as met (#r1wsj43, the review's S2).
func TestANestedPinJudgedByAnUnreadableReleaseSaysSo(test *testing.T) {
	test.Parallel()
	pin, parseError := settings.ParseVersionRange("0.2.1213")
	if parseError != nil {
		test.Fatal(parseError)
	}
	configuration := &settings.Configuration{CohereVersion: &pin}
	if _, unmet := nestedPinOf(configuration, "/project", "/project/library/Cohere.ts", "dev"); unmet {
		test.Error("a dev build was held to the library's pin")
	}
	unreadable, unmet := nestedPinOf(configuration, "/project", "/project/library/Cohere.ts", "")
	want := `library pins cohere 0.2.1213, judged by a release that does not read as a version ("")`
	if !unmet || nestedPinSegment(unreadable) != want {
		test.Errorf("an unreadable release gave %q (unmet %t), want %q", nestedPinSegment(unreadable), unmet, want)
	}
}

// `--print-configuration` for a file in a submodule stands in for a run of this tree, so a pin of the run's own that
// the release does not meet refuses it as it refuses that run, whatever the submodule's own pin says (#r1wsj43).
func TestThePrintedConfigurationOfANestedFileRefusesTheRunsOwnUnmetPin(test *testing.T) {
	test.Parallel()
	binary := stampedCohere(test, nestedPinRelease)
	root := writeLibraryRepository(test, `{"extends":"cohere:typescript","cohere":"0.2.1213"}`,
		`{"extends":"cohere:typescript","rules":{}}`,
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": "export const thing = 1;\n"})
	stdout, stderr, code := runStamped(test, binary, root, test.TempDir(), "--print-configuration", "library/Thing.ts")
	const want = `pins cohere to "0.2.1213", and this binary is cohere ` + nestedPinRelease
	if code != 1 || !strings.Contains(stderr, want) {
		test.Errorf("exit %d, want 1 and %q:\n%s%s", code, want, stdout, stderr)
	}
}
