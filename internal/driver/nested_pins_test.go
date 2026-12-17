package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A submodule whose own Cohere.ts pins a cohere release the running one is not is judged all the same, and the footer
// says so once, as `--json` does, the same on a replay (#r1wsj43, S6). A submodule pinning the running release, and
// one pinning none, are said nothing of.
func TestANestedPinTheRunningReleaseDoesNotMeetIsSaid(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write(".gitmodules", "[submodule \"source/library\"]\n\tpath = source/library\n\turl = ../library\n"+
		"[submodule \"source/current\"]\n\tpath = source/current\n\turl = ../current\n"+
		"[submodule \"source/unpinned\"]\n\tpath = source/unpinned\n\turl = ../unpinned\n")
	for _, submodule := range []string{"library", "current", "unpinned"} {
		fixture.write("source/"+submodule+"/.git", "gitdir: ../../.git/modules/"+submodule+"\n")
		fixture.write("source/"+submodule+"/Thing.ts", "export const thing = 1;\n")
	}
	fixture.write("source/library/Cohere.ts", settings_fixture.CohereTypeScript(`{"cohere":"0.2.1213","rules":{}}`))
	fixture.write("source/current/Cohere.ts", settings_fixture.CohereTypeScript(`{"cohere":"0.2.1224","rules":{}}`))
	fixture.commit()
	run := func(cached bool, arguments ...string) string {
		test.Helper()
		commandLine := verboseArguments(arguments)
		if !cached {
			commandLine = append(commandLine, "--no-cache")
		}
		output, _ := fixture.runAs(inProcessRun{}, fixture.root, []string{"COHERE_TEST_RELEASE_VERSION=0.2.1224"},
			append(commandLine, "--no-format")...)
		return output
	}

	const segment = "• source/library pins cohere 0.2.1213, judged by 0.2.1224"
	const field = `"nestedPins":[{"repository":"source/library","settingsFile":"source/library/Cohere.ts",` +
		`"pin":"0.2.1213","judgedBy":"0.2.1224"}]`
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
