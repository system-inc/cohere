package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// driverEntry is the -race list's entry for internal/driver, the one that narrows when only rules and sets changed.
func driverEntry(test *testing.T) raceEntry {
	test.Helper()
	index := slices.IndexFunc(raceGated, func(entry raceEntry) bool { return entry.directory == "internal/driver" })
	if index < 0 || len(raceGated[index].ruleOnly) == 0 {
		test.Fatal("internal/driver is not on the -race list with a ruleOnly run, so no change narrows anything")
	}
	return raceGated[index]
}

// The -race run of internal/driver narrows to its ruleOnly tests when every changed file is a rule's or a set's, and
// is whole for any other change: the driver's own files, the packages it runs concurrently, the registry's own files,
// a file nobody listed, a change with no file, and a change whose files could not be read. It fails toward the whole
// run, and the line it says names the file that made it whole.
func TestTheDriversRaceRunNarrowsOnlyWhenEveryChangedFileIsARuleOrASet(test *testing.T) {
	test.Parallel()
	entry := driverEntry(test)
	narrowed := "narrowed to " + strconv.Itoa(len(entry.ruleOnly)) + " tests, since only rules and sets changed"
	for _, row := range []struct {
		name   string
		change raceChange
		want   raceNarrowing
	}{
		{
			name:   "a driver file",
			change: raceChange{files: []string{"internal/driver/run.go"}},
			want:   raceNarrowing{said: "whole, since internal/driver/run.go changed"},
		},
		{
			name:   "a driver test file",
			change: raceChange{files: []string{"internal/driver/fix_parallel_test.go"}},
			want:   raceNarrowing{said: "whole, since internal/driver/fix_parallel_test.go changed"},
		},
		{
			name:   "a program file",
			change: raceChange{files: []string{"internal/typescript_language/program/graph.go"}},
			want:   raceNarrowing{said: "whole, since internal/typescript_language/program/graph.go changed"},
		},
		{
			name:   "a settings file",
			change: raceChange{files: []string{"internal/settings/load.go"}},
			want:   raceNarrowing{said: "whole, since internal/settings/load.go changed"},
		},
		{
			name:   "a rule runner file",
			change: raceChange{files: []string{"rule_runner/rule_runner.go"}},
			want:   raceNarrowing{said: "whole, since rule_runner/rule_runner.go changed"},
		},
		{
			name:   "a registry file",
			change: raceChange{files: []string{"internal/typescript_language/registry/registry.go"}},
			want:   raceNarrowing{said: "whole, since internal/typescript_language/registry/registry.go changed"},
		},
		{
			name:   "a rule file",
			change: raceChange{files: []string{"internal/typescript_language/rules/core/no_debugger.go"}},
			want:   raceNarrowing{narrowed: true, said: narrowed},
		},
		{
			name:   "a rule's test file",
			change: raceChange{files: []string{"internal/typescript_language/rules/core/no_debugger_test.go"}},
			want:   raceNarrowing{narrowed: true, said: narrowed},
		},
		{
			name:   "a set file",
			change: raceChange{files: []string{"internal/settings/sets/react.json"}},
			want:   raceNarrowing{narrowed: true, said: narrowed},
		},
		{
			name:   "a generated library set",
			change: raceChange{files: []string{"internal/settings/library_sets/library_sets.go"}},
			want:   raceNarrowing{narrowed: true, said: narrowed},
		},
		{
			name: "rules and sets together",
			change: raceChange{files: []string{
				"internal/typescript_language/rules/react/no_unused_state.go",
				"internal/settings/sets/next.json",
			}},
			want: raceNarrowing{narrowed: true, said: narrowed},
		},
		{
			name: "a rule and a driver file",
			change: raceChange{files: []string{
				"internal/typescript_language/rules/core/no_debugger.go",
				"internal/driver/run.go",
			}},
			want: raceNarrowing{said: "whole, since internal/driver/run.go changed"},
		},
		{
			name: "a driver file and a rule, the driver file last",
			change: raceChange{files: []string{
				"internal/typescript_language/rules/core/no_debugger.go",
				"internal/settings/sets/next.json",
				"internal/driver/run.go",
			}},
			want: raceNarrowing{said: "whole, since internal/driver/run.go changed"},
		},
		{
			name:   "a file nobody listed",
			change: raceChange{files: []string{"documentation/Notes.md"}},
			want:   raceNarrowing{said: "whole, since documentation/Notes.md changed"},
		},
		{
			name: "a directory whose name only begins like a rules directory",
			change: raceChange{files: []string{
				"internal/typescript_language/rules_extra/helper.go",
			}},
			want: raceNarrowing{said: "whole, since internal/typescript_language/rules_extra/helper.go changed"},
		},
		{
			name:   "an empty change",
			change: raceChange{},
			want:   raceNarrowing{said: "whole, since no changed file was found to say it is only rules and sets"},
		},
		{
			name:   "files that could not be read",
			change: raceChange{unread: "git diff failed", files: []string{"internal/settings/sets/next.json"}},
			want:   raceNarrowing{said: "whole, since the change's files are unread: git diff failed"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if got := row.change.decide(entry); got != row.want {
				test.Errorf("decide = %+v, want %+v", got, row.want)
			}
		})
	}
}

// An entry that names no ruleOnly tests never narrows and says nothing, whatever the change.
func TestAnEntryWithNoRuleOnlyTestsNeverNarrows(test *testing.T) {
	test.Parallel()
	change := raceChange{files: []string{"internal/typescript_language/rules/core/no_debugger.go"}}
	if got := change.decide(raceEntry{directory: "internal/edit"}); got != (raceNarrowing{}) {
		test.Errorf("decide = %+v, want nothing", got)
	}
}

// racePatterns writes the driver's token with its ruleOnly run only for a change of rules and sets, and as the whole
// package otherwise, and the race step's lines say the same way the tokens went.
func TestRacePatternsNarrowTheDriverOnlyForAChangeOfRulesAndSets(test *testing.T) {
	test.Parallel()
	entry := driverEntry(test)
	root := test.TempDir()
	for _, directory := range []string{"internal/edit", "internal/driver"} {
		if makeError := os.MkdirAll(filepath.Join(root, filepath.FromSlash(directory)), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	narrowedToken := "./internal/driver" + raceRunSeparator + ruleOnlyRun(entry.ruleOnly)
	for _, row := range []struct {
		name   string
		change raceChange
		driver string
		said   string
	}{
		{"a driver file", raceChange{files: []string{"internal/driver/run.go"}}, "./internal/driver",
			"-race internal/driver: whole, since internal/driver/run.go changed"},
		{"a rule", raceChange{files: []string{"internal/typescript_language/rules/core/no_debugger.go"}},
			narrowedToken, "-race internal/driver: narrowed to " + strconv.Itoa(len(entry.ruleOnly)) +
				" tests, since only rules and sets changed"},
		{"an empty change", raceChange{}, "./internal/driver",
			"-race internal/driver: whole, since no changed file was found to say it is only rules and sets"},
		{"an unread change", raceChange{unread: "no base"}, "./internal/driver",
			"-race internal/driver: whole, since the change's files are unread: no base"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			tokens := racePatterns(root, row.change)
			// The list puts internal/edit before internal/driver.
			want := []string{"./internal/edit", row.driver}
			if !slices.Equal(tokens, want) {
				test.Errorf("racePatterns = %q, want %q", tokens, want)
			}
			if said := raceNarrowingsSaid(row.change); !slices.Equal(said, []string{row.said}) {
				test.Errorf("the race step says %q, want %q", said, []string{row.said})
			}
		})
	}
}

// readRaceChange names the files a merge changes against its first parent, a file moved out of a rules directory at
// both ends, and says its files unread, never empty, for a job with no base and for a commit git doesn't hold.
//
// Not parallel: it sets the git environment variables that keep this machine's git configuration out of the test's
// repository, which every test of the process would share.
func TestReadRaceChangeNamesTheFilesAMergeChangesAndSaysWhenItCannot(test *testing.T) {
	test.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	test.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	test.Setenv("GIT_AUTHOR_NAME", "test")
	test.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	test.Setenv("GIT_COMMITTER_NAME", "test")
	test.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	repository := test.TempDir()
	git := func(arguments ...string) string {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir = repository
		output, outputError := command.CombinedOutput()
		if outputError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, outputError, output)
		}
		return strings.TrimSpace(string(output))
	}
	write := func(name string, contents string) {
		test.Helper()
		path := filepath.Join(repository, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	git("init", "-q", "-b", "main")
	write("internal/typescript_language/rules/core/no_debugger.go", "package core\n")
	write("internal/driver/run.go", "package driver\n")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	base := git("rev-parse", "HEAD")
	write("internal/typescript_language/rules/core/no_debugger.go", "package core\n\nvar changed = 1\n")
	if renameError := os.Rename(filepath.Join(repository, "internal", "driver", "run.go"),
		filepath.Join(repository, "internal", "typescript_language", "rules", "core", "run.go")); renameError != nil {
		test.Fatal(renameError)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "change")
	merge := git("rev-parse", "HEAD")

	got := readRaceChange(repository, base, merge)
	want := []string{
		"internal/driver/run.go",
		"internal/typescript_language/rules/core/no_debugger.go",
		"internal/typescript_language/rules/core/run.go",
	}
	if got.unread != "" || !slices.Equal(got.files, want) {
		test.Errorf("readRaceChange = %+v, want the files %q", got, want)
	}
	if decision := got.decide(driverEntry(test)); decision.narrowed {
		test.Errorf("a change that moves a driver file into rules narrowed: %+v", decision)
	}
	if got := readRaceChange(repository, "", merge); got.unread == "" || len(got.files) != 0 {
		test.Errorf("a job with no base read %+v, want its files unread", got)
	}
	if got := readRaceChange(repository, "0123456789012345678901234567890123456789", merge); got.unread == "" {
		test.Errorf("a base git doesn't hold read %+v, want its files unread", got)
	}
}
