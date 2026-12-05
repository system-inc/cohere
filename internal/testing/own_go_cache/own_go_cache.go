// Package own_go_cache gives a go command a test starts a Go cache of the test's own, and only that one.
//
// `GOCACHE` alone doesn't do it. When `GOCACHEPROG` names a cache program, go reads and writes every entry through the
// program and only hands it `GOCACHE` as a directory it may use, so a test that builds into its own cache and then
// reads, trims or counts that directory finds nothing there. Loom's runner sets both for an integrate job, its layer
// as `GOCACHE` and its program as `GOCACHEPROG` (#e94a6r4), and every test the job runs inherits them: the first
// integration under it went red on two go_cache tests that trimmed an empty directory. So a test that names a cache
// of its own empties `GOCACHEPROG` beside it, and the guard in internal/testing/guard holds every test to that.
//
// An empty `GOCACHEPROG` is no program: cmd/go reads an empty variable as unset, so only a go env file could still name
// one, and that file is the account's own, which a test that wants it gone sets `GOENV` for.
package own_go_cache

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Environment is environment with its Go cache set to cache alone: any `GOCACHE` and `GOCACHEPROG` it holds dropped,
// then `GOCACHE` naming cache and `GOCACHEPROG` empty. The environment it was handed is left as it was.
func Environment(environment []string, cache string) []string {
	own := make([]string, 0, len(environment)+2)
	for _, entry := range environment {
		if !strings.HasPrefix(entry, "GOCACHE=") && !strings.HasPrefix(entry, "GOCACHEPROG=") {
			own = append(own, entry)
		}
	}
	return append(own, "GOCACHE="+cache, "GOCACHEPROG=")
}

// TestsGoCacheVariable names the directory the tests share as their Go cache when the run that starts them names one,
// an absolute path. Steward's integrate job names its own Go cache wherever that is a plain directory, so a package
// the tests build was mostly compiled by go test already, and a folder it keeps beside it where a program serves its
// cache, which no test may inherit (sharedBoxCacheBlock). A cache of the tests' own under the job's temporary
// directory, emptied at every job's start, compiled every package again in a second copy: about 9.3 GiB beside go's
// 10.5 on an F16, its disk full in the first run and about 50 s more wall after (#m47c5vb). Unset or empty, the tests'
// cache is the one under the temporary directory. A name of cohere's own, never an inherited `GOCACHE`, which is the
// machine's configuration the seal keeps out.
const TestsGoCacheVariable = "COHERE_TESTS_GO_CACHE"

// TestsGoFlags is the `GOFLAGS` every sealed test process hands its go commands, and the integrate job hands its go
// test (sharedBoxGate): one value, so a package a test builds has the action id go test compiled it under and is
// found in their shared cache. They drifted once, the tests' flags unset beside the gate's -trimpath, and every
// package the tests built was compiled a second time with nothing red (#m47c5vb). A test that names flags of its own
// still sets them, after Seal, on its go command.
const TestsGoFlags = "-buildvcs=false -trimpath"

// Seal keeps the machine's Go configuration away from every go command this process starts, for this process and
// every process it starts, which inherit it: `GOCACHE` names the tests' own cache (testsGoCache), `GOCACHEPROG` is
// empty, `GOFLAGS` is the house's own, TestsGoFlags, and `GOENV` is off. Every test package's TestMain calls it
// before its tests run, as the guard in internal/testing/guard holds, since a test never reads the machine's
// configuration: with a runner's cache program inherited, every go command a test starts is served through it,
// writing its own lines on go's stderr, or fails when it can't start (#kapk3mn, #v0ncj77), and a person's flags would
// change what go answers.
func Seal() error {
	cache, cacheError := testsGoCache(os.Getenv(TestsGoCacheVariable))
	if cacheError != nil {
		return cacheError
	}
	if setError := os.Setenv("GOCACHE", cache); setError != nil {
		return fmt.Errorf("pointing `GOCACHE` at the tests' Go cache: %w", setError)
	}
	if setError := os.Setenv("GOCACHEPROG", ""); setError != nil {
		return fmt.Errorf("emptying `GOCACHEPROG` beside the tests' Go cache: %w", setError)
	}
	if setError := os.Setenv("GOFLAGS", TestsGoFlags); setError != nil {
		return fmt.Errorf("setting the tests' `GOFLAGS`: %w", setError)
	}
	// A go env file names `GOFLAGS`, `GOCACHEPROG` and the rest just as the environment does, and steward's runs hand
	// tests one whose `GOFLAGS` is `-trimpath`, so go reads none: a test about the file sets one of its own.
	if setError := os.Setenv("GOENV", "off"); setError != nil {
		return fmt.Errorf("turning off the go env file for the tests: %w", setError)
	}
	return nil
}

// testsGoCache is the Go cache every sealed test process shares, given kept, TestsGoCacheVariable's value: kept when
// it names one, else one directory under the temporary directory, the run's own scratch on a Loom box and the
// account's on a Mac, named for the toolchain this binary was built with. A cache of each process's own compiled
// cohere cold in every package that builds it, and on Golem the run's wall doubled with packages killed at go's
// ten-minute timeout (J-bsf48mt). go's build cache is content-addressed and safe for many go commands at once, so
// sharing it reads nothing of the machine's and serves only what a build would make. The directory is named, never
// made: go makes it the first time it needs it, and trims what goes unused itself. A kept directory that isn't an
// absolute path is refused, since go refuses a `GOCACHE` that isn't, and every test would fail in go's words instead.
func testsGoCache(kept string) (string, error) {
	if kept == "" {
		return filepath.Join(os.TempDir(), "cohere-test-go-cache", runtime.Version()), nil
	}
	if !filepath.IsAbs(kept) {
		return "", fmt.Errorf("`%s` is %q, not an absolute path", TestsGoCacheVariable, kept)
	}
	return kept, nil
}

// Set sets the test process's Go cache to cache alone for the rest of the test, `GOCACHE` naming it and `GOCACHEPROG`
// empty, so every go command the test starts with the process's environment builds into cache. Like test.Setenv, it
// can't be called from a parallel test.
func Set(test testing.TB, cache string) {
	test.Helper()
	test.Setenv("GOCACHE", cache)
	test.Setenv("GOCACHEPROG", "")
}
