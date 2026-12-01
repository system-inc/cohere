package front_door

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// A run whose working binary cannot be named keeps no cache (Request.RunningExecutableError): every cache is keyed on
// that binary, and a key on the rest alone could replay what another binary's code computed. So the run takes
// `--no-cache` as given, and says why in both views. The same project's second run replays its first when the binary
// is named, which shows the project is one the cache answers at all, and never replays when it is not.
func TestARunWhoseWorkingBinaryIsUnknownKeepsNoCache(test *testing.T) {
	test.Parallel()
	unknown := inProcessRun{runningExecutableError: errors.New("the executable path is gone")}
	summaryOf := func(run inProcessRun, root string, arguments ...string) runSummary {
		test.Helper()
		output, _, exitCode := runInProcessApartAs(test, run, root, nil, append(arguments, "--no-fix", "--json")...)
		// 1 is the fixture's verdict (two configuration files it would format), and above it a run that failed.
		if exitCode > 1 {
			test.Fatalf("exit %d:\n%s", exitCode, output)
		}
		lines := strings.Split(strings.TrimSpace(output), "\n")
		var summary runSummary
		if decodeError := json.Unmarshal([]byte(lines[len(lines)-1]), &summary); decodeError != nil {
			test.Fatalf("the last line is no summary: %v\n%s", decodeError, output)
		}
		return summary
	}

	known := fixtureProject(test)
	summaryOf(inProcessRun{}, known)
	if again := summaryOf(inProcessRun{}, known); !again.Cache.Replayed || again.Cache.Off {
		test.Fatalf("a named binary's second run did not replay its first, so nothing shows a cache: %+v", again.Cache)
	}

	root := fixtureProject(test)
	for _, round := range []string{"first", "second"} {
		summary := summaryOf(unknown, root)
		if summary.Cache.Replayed || !summary.Cache.Off ||
			summary.Cache.OffReason != "the binary doing its work could not be found (the executable path is gone)" {
			test.Errorf("the %s run with no working binary read the cache as %+v", round, summary.Cache)
		}
	}
	human, _, exitCode := runInProcessApartAs(test, unknown, root, nil, "--no-fix", "--verbose")
	want := "cache: off, by --no-cache, which the run set since the binary doing its work could not be found " +
		"(the executable path is gone) and every cache is keyed on it:"
	if exitCode > 1 || !strings.Contains(human, want) {
		test.Errorf("exit %d, and the account does not say %q:\n%s", exitCode, want, human)
	}

	// Given the flag as well, the run takes it once and still says why it would have set it.
	given := summaryOf(unknown, root, "--no-cache")
	if !given.Cache.Off || given.Cache.OffReason == "" {
		test.Errorf("a run given --no-cache with no working binary read the cache as %+v", given.Cache)
	}
}
