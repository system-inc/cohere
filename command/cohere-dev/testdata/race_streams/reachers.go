package reachers

import (
	"strings"

	"github.com/system-inc/cohere/command/cohere-dev/testdata/race_streams/streams"
)

// A fixture for the guard that no parallel test reaches the package-wide streams (race_streams_test.go): the functions
// of a file that is no test file, through which a test reaches them, and a variable of the package's own that only
// shares their name.

// Output is the package's own, so writing it reaches no stream.
var Output strings.Builder

func say(line string) { streams.Output.WriteString(line) }

type reporter struct{}

func (reporter) report(line string) { streams.Errors.WriteString(line) }

// each calls write on every line, so a test handing it say reaches the streams only through the value it hands.
func each(lines []string, write func(string)) {
	for _, line := range lines {
		write(line)
	}
}

func finish() int { return streams.Finish(0) }

func writeOwn(line string) { Output.WriteString(line) }

func plain() int { return 1 }
