package reachers

import "github.com/system-inc/cohere/command/steward/testdata/race_streams/streams"

// sayOnThisPlatform is the linux/amd64 build's, which reaches the streams.
func sayOnThisPlatform(line string) { streams.Errors.WriteString(line) }
