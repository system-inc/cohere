//go:build unix

// The recorded file names its paths with slashes, which filepath.Join writes otherwise on Windows, so the file builds
// on Unix.

package main

import "testing"

// recordedSafeDirectoryConfiguration is a configuration file that `git config --file <file> --get-all
// safe.directory` read back whole, as the two lines `/sources/odd name "with" ;semicolon #hash \back` and the same
// path with `/.git` after it. Recorded Nov 29 2026 on a Mac with git 2.54.0 (Apple Git-157), with no global or system
// configuration.
const recordedSafeDirectoryConfiguration = "[safe]\n" +
	"\tdirectory = \"/sources/odd name \\\"with\\\" ;semicolon #hash \\\\back\"\n" +
	"\tdirectory = \"/sources/odd name \\\"with\\\" ;semicolon #hash \\\\back/.git\"\n"

// The file copySource hands git names the repository and its .git as git reads each back whole: a path with a space,
// a quote, a semicolon, a hash and a backslash in it is written as the file git read back exactly.
func TestTheSafeDirectoryFileIsOneGitReadsBackWhole(test *testing.T) {
	test.Parallel()
	written := safeDirectoryConfiguration(`/sources/odd name "with" ;semicolon #hash \back`)
	if written != recordedSafeDirectoryConfiguration {
		test.Errorf("the configuration is\n%s\nwant the one git read back whole\n%s", written,
			recordedSafeDirectoryConfiguration)
	}
}
