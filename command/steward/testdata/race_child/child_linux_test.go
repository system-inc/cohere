package main

import "testing"

// A test of the race_child fixture only the linux/amd64 build compiles, by its file's name: it reaches relay, so a
// record of relay as reached only by a child is refused on its account.

func TestRelaysOnLinux(test *testing.T) { relay() }
