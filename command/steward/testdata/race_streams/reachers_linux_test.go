package reachers

import "testing"

// A test of the race_streams fixture only the linux/amd64 build compiles, by its file's name: it runs in parallel and
// reaches the streams, so a guard reading darwin/arm64 alone would never see it.

func TestOnLinux(test *testing.T) {
	test.Parallel()
	say("a line")
}
