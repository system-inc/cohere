package reachers

import (
	"testing"

	"github.com/system-inc/cohere/command/steward/testdata/race_streams/streams"
)

// A fixture for the guard that no parallel test reaches the package-wide streams (race_streams_test.go): each way a
// parallel test reaches them, a serial test and a serial subtest that reach them, a parallel subtest of a serial test
// that does, one that reaches nothing, one that writes only the package's own Output, and one that reaches them only
// through the linux/amd64 build's function of a name each platform declares. reachers_linux_test.go holds one only the
// linux/amd64 build compiles.

func TestDirect(test *testing.T) {
	test.Parallel()
	streams.Output.WriteString("a line")
}

func TestThroughAHelper(test *testing.T) {
	test.Parallel()
	say("a line")
}

func TestThroughAMethod(test *testing.T) {
	test.Parallel()
	reporter{}.report("a line")
}

func TestThroughAFunctionValue(test *testing.T) {
	test.Parallel()
	each([]string{"a line"}, say)
}

func TestThroughAMethodValue(test *testing.T) {
	test.Parallel()
	each([]string{"a line"}, reporter{}.report)
}

func TestThroughAPlatformsOwnFunction(test *testing.T) {
	test.Parallel()
	sayOnThisPlatform("a line")
}

func TestThroughAClosure(test *testing.T) {
	test.Parallel()
	finishing := func() int { return finish() }
	if finishing() != 0 {
		test.Fatal("the streams finished with a failure")
	}
}

// TestSerial runs alone, so it reaches the streams with no other test beside it.
func TestSerial(test *testing.T) {
	say("a line")
}

// TestSerialWithASerialSubtest runs alone, and so does its subtest.
func TestSerialWithASerialSubtest(test *testing.T) {
	test.Run("writes", func(test *testing.T) {
		say("a line")
	})
}

// TestSerialWithAParallelSubtest runs alone, and its subtest runs beside the package's other parallel tests.
func TestSerialWithAParallelSubtest(test *testing.T) {
	test.Run("writes", func(test *testing.T) {
		test.Parallel()
		say("a line")
	})
}

func TestReachesNothing(test *testing.T) {
	test.Parallel()
	if plain() != 1 {
		test.Fatal("plain is not 1")
	}
}

func TestWritesItsOwnOutput(test *testing.T) {
	test.Parallel()
	writeOwn("a line")
}
