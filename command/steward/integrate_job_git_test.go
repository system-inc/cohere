//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The integrate job's git (#5wj23dd): on a Mac the git in the developer directory `xcode-select -p` names, and when it
// names none or that holds no executable git, the Command Line Tools' (#h95x8rs: their directory first on the tests'
// path put their clang ahead of Xcode's, and cgo found no SDK on Sun2), each installed under a root of the test's own,
// never /usr/bin/git, the shim whose xcrun can't write its cache in a job's sandbox, even reached through a link; and
// none of them a refusal naming both. Anywhere else it is the git on the path, whatever the developer tools hold.
func TestTheIntegrateJobsGitIsTheDeveloperToolsOwn(test *testing.T) {
	test.Parallel()
	xcode := "/Applications/Xcode.app/Contents/Developer"
	xcodeGit := filepath.Join(xcode, "usr", "bin", "git")
	for _, row := range []struct {
		name string
		// installed is each path installed under the root as a git, executable but those in plain, and linked installs
		// the Command Line Tools' git as a link to the shim.
		installed []string
		plain     []string
		linked    bool
		// developer is what `xcode-select -p` names, and empty, that it names none.
		developer string
		want      string
		refusal   []string
	}{
		{name: "the developer directory's git comes first", installed: []string{commandLineToolsGit, xcodeGit, shimGit},
			developer: xcode, want: xcodeGit},
		{name: "Xcode's git without the Command Line Tools'", installed: []string{xcodeGit, shimGit}, developer: xcode,
			want: xcodeGit},
		{
			name: "the Command Line Tools' git when the developer directory holds none",
			installed: []string{commandLineToolsGit,
				shimGit},
			developer: xcode,
			want:      commandLineToolsGit,
		},
		{name: "an Xcode git that doesn't execute", installed: []string{commandLineToolsGit, xcodeGit},
			plain: []string{xcodeGit}, developer: xcode, want: commandLineToolsGit},
		{
			name: "the Command Line Tools' git when no developer directory is named",
			installed: []string{commandLineToolsGit,
				shimGit},
			want: commandLineToolsGit,
		},
		{name: "a developer directory whose git is the shim", installed: []string{shimGit}, developer: "/",
			refusal: []string{commandLineToolsGit, shimGit}},
		{
			name:      "a Command Line Tools' git linked to the shim",
			installed: []string{shimGit},
			linked:    true,
			developer: xcode,
			refusal:   []string{commandLineToolsGit, xcodeGit},
		},
		{name: "neither, the shim beside them", installed: []string{shimGit}, developer: xcode,
			refusal: []string{commandLineToolsGit, xcodeGit}},
		{name: "no developer directory named", installed: []string{shimGit},
			refusal: []string{commandLineToolsGit, "`xcode-select -p` named no developer directory"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			// Each is only looked at, never run.
			for _, installed := range row.installed {
				writeFixtureFile(test, filepath.Join(root, installed), "#!/bin/sh\n")
				if slices.Contains(row.plain, installed) {
					continue
				}
				if chmodError := os.Chmod(filepath.Join(root, installed), 0o755); chmodError != nil {
					test.Fatal(chmodError)
				}
			}
			if row.linked {
				link := filepath.Join(root, commandLineToolsGit)
				if makeError := os.MkdirAll(filepath.Dir(link), 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				if linkError := os.Symlink(filepath.Join(root, shimGit), link); linkError != nil {
					test.Fatal(linkError)
				}
			}
			developerDirectory := func() (string, error) {
				if row.developer == "" {
					return "", errors.New("xcode-select: error: no developer tools were found")
				}
				return row.developer, nil
			}
			found, realGitError := realGit("darwin", root, developerDirectory, func(string) (string, error) {
				test.Error("a Mac's git was looked for on the path")
				return "", errors.New("not on a Mac's path")
			})
			if row.want != "" {
				if realGitError != nil || found != filepath.Join(root, row.want) {
					test.Errorf("the git found is %q (%v), want %s", found, realGitError, filepath.Join(root, row.want))
				}
				return
			}
			if realGitError == nil {
				test.Fatalf("the git found is %s, want a refusal", found)
			}
			for _, want := range row.refusal {
				// A path is named under the root, and words as they are.
				if strings.HasPrefix(want, "/") {
					want = filepath.Join(root, want)
				}
				if !strings.Contains(realGitError.Error(), want) {
					test.Errorf("the refusal doesn't name %q: %v", want, realGitError)
				}
			}
		})
	}
	test.Run("off a Mac", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		writeFixtureFile(test, filepath.Join(root, commandLineToolsGit), "#!/bin/sh\n")
		if chmodError := os.Chmod(filepath.Join(root, commandLineToolsGit), 0o755); chmodError != nil {
			test.Fatal(chmodError)
		}
		onThePath := filepath.Join(test.TempDir(), "git")
		found, realGitError := realGit("linux", root, func() (string, error) {
			test.Error("xcode-select was asked off a Mac")
			return "", errors.New("no xcode-select")
		}, func(name string) (string, error) { return filepath.Join(filepath.Dir(onThePath), name), nil })
		if realGitError != nil || found != onThePath {
			test.Errorf("off a Mac the git found is %q (%v), want the path's %s", found, realGitError, onThePath)
		}
	})
}
