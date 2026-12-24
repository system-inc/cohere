//go:build unix

// The Swift project here is checked through a stand-in cohere-swift, a /bin/sh script, so the file builds on Unix,
// as swift_binary_test.go does.

package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// startedInTree writes a nested shape with real git: a top repository holding a TypeScript program and one tracked
// Swift file, so a run there is a root of several projects; a middle repository, its submodule; and a leaf, the
// middle's submodule, whose `.git` is a file naming a git directory two superprojects up, as nexus's is. Every
// committed file is in the standard format. It returns the top and the leaf.
func startedInTree(test *testing.T) (string, string) {
	test.Helper()
	temporary := test.TempDir()
	git := func(directory string, arguments ...string) {
		test.Helper()
		command := exec.Command("git", append([]string{
			"-c", "user.email=fixture@example.com",
			"-c", "user.name=fixture",
			"-c", "commit.gpgsign=false",
			"-c", "init.defaultBranch=main",
			"-c", "protocol.file.allow=always",
		}, arguments...)...)
		command.Dir = directory
		command.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		if output, outputError := command.CombinedOutput(); outputError != nil {
			test.Fatalf("git %v in %s: %v\n%s", arguments, directory, outputError, output)
		}
	}
	commitAll := func(directory string, files map[string]string) {
		test.Helper()
		writeTree(test, directory, files)
		git(directory, "init", "--quiet")
		git(directory, "add", ".")
		git(directory, "commit", "--quiet", "-m", "first")
	}

	leafOrigin := filepath.Join(temporary, "leaf")
	commitAll(leafOrigin, map[string]string{"source/Leaf.ts": "export const leaf = 1;\n"})
	middleOrigin := filepath.Join(temporary, "middle")
	commitAll(middleOrigin, map[string]string{"Middle.ts": "export const middle = 1;\n"})
	git(middleOrigin, "submodule", "add", "--quiet", leafOrigin, "libraries/leaf")
	git(middleOrigin, "commit", "--quiet", "-m", "the leaf")
	top := filepath.Join(temporary, "top")
	commitAll(top, map[string]string{
		"tsconfig.json": discoveryTsconfig,
		"Cohere.ts": "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
			"export default { rules: {} } satisfies CohereConfigurationInterface;\n",
		"Top.ts":               "export const top = 1;\n",
		"apple/Greeting.swift": "let greeting = 1\n",
	})
	git(top, "submodule", "add", "--quiet", middleOrigin, "libraries/middle")
	git(top, "commit", "--quiet", "-m", "the middle")
	git(top, "submodule", "update", "--quiet", "--init", "--recursive")

	leaf := filepath.Join(top, "libraries", "middle", "libraries", "leaf")
	const wantMarker = "gitdir: ../../../../.git/modules/libraries/middle/modules/libraries/leaf"
	marker, readError := os.ReadFile(filepath.Join(leaf, ".git"))
	if readError != nil || strings.TrimSpace(string(marker)) != wantMarker {
		test.Fatalf("the leaf's .git is not the gitdir file nexus has, so this case proves nothing: %q (%v)",
			marker, readError)
	}
	return top, leaf
}

// typeScriptSection is the TypeScript project's section of a root of several projects' report, from its heading to
// the next one, so a line the Swift project's run printed is never read as the TypeScript run's.
func typeScriptSection(test *testing.T, output string) string {
	test.Helper()
	_, section, found := strings.Cut(output, "== . (TypeScript) ==\n")
	if !found {
		test.Fatalf("the report has no TypeScript section:\n%s", output)
	}
	section, _, _ = strings.Cut(section, "\n== ")
	return section
}

// TestARunInsideASubmoduleFormatsTheSubmoduleAtARootOfSeveralProjects: a run started inside a library formats the
// library, also where the project above holds more than one language, Swift beside TypeScript.
//
// Such a root runs each project as a child standing in the project's directory. Taking that directory for where the
// run began, a run in the project's nexus would write the project and never nexus, its fix run reading green over
// nexus's new unformatted files while the project's `--no-fix` called them nexus's drift (#wzmrf71). So each child is
// told where the run began (startedInVariable), and its run cache is keyed on the repository it writes, so a run in the
// library and a run at the top, from the same root and with the same arguments, never replay each other.
//
// In process; a root of several projects starts each one's run as a child, the built cohere.
func TestARunInsideASubmoduleFormatsTheSubmoduleAtARootOfSeveralProjects(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	swiftBinary := fakeSwiftBinary(test, "cat "+filepath.Join(contractDirectory(test), "Clean.jsonl"))
	top, leaf := startedInTree(test)
	run := func(directory string, arguments ...string) (string, int) {
		test.Helper()
		return runInProcessWithSwiftBinary(test, withChildren, swiftBinary, directory, arguments...)
	}

	untracked := filepath.Join(leaf, "source", "Untracked.ts")
	topUgly := filepath.Join(top, "TopUgly.ts")
	writeTree(test, top, map[string]string{
		"libraries/middle/libraries/leaf/source/Untracked.ts": "export   const   untracked  =  2\n",
		"TopUgly.ts": "export   const   topUgly  =  2\n",
	})
	ownDrift := untracked + ":1:1 - --fix would rewrite this file: format"
	nestedDrift := untracked + ":1:1 - the formatter would rewrite this file in nested repository " +
		"libraries/middle/libraries/leaf"
	const replayedMarker = "phases: replayed the run at"

	// At the top, the leaf is a nested repository, checked and written nowhere on --no-fix, twice, and the second
	// replays the first.
	for attempt, wantReplayed := range []bool{false, true} {
		output, _ := run(top, "--no-fix")
		section := typeScriptSection(test, output)
		if !strings.Contains(section, nestedDrift) || strings.Contains(section, ownDrift) ||
			!strings.Contains(section, topUgly+":1:1 - --fix would rewrite this file: format") {
			test.Errorf("the top's check %d did not read the leaf as nested and its own file as its own:\n%s",
				attempt+1, output)
		}
		if strings.Contains(section, replayedMarker) != wantReplayed {
			test.Errorf("the top's check %d replayed %t, want %t:\n%s",
				attempt+1, !wantReplayed, wantReplayed, output)
		}
	}

	// In the leaf, the new untracked file is the leaf's own drift, and the top's file is nobody's here. The first
	// check never replays the top's, which the same root and arguments once did, and the second replays the first.
	for attempt, wantReplayed := range []bool{false, true} {
		output, _ := run(leaf, "--no-fix")
		section := typeScriptSection(test, output)
		if !strings.Contains(section, ownDrift) || strings.Contains(section, nestedDrift) ||
			strings.Contains(section, topUgly) {
			test.Errorf("the leaf's check %d did not report the untracked file as the leaf's own drift alone:\n%s",
				attempt+1, output)
		}
		if strings.Contains(section, replayedMarker) != wantReplayed {
			test.Errorf("the leaf's check %d replayed %t, want %t:\n%s",
				attempt+1, !wantReplayed, wantReplayed, output)
		}
	}

	// And the top's next check is the top's again, never the leaf's verdict replayed.
	output, _ := run(top, "--no-fix")
	if section := typeScriptSection(test, output); !strings.Contains(section, nestedDrift) ||
		strings.Contains(section, ownDrift) {
		test.Errorf("the top's check after the leaf's read the leaf's verdict:\n%s", output)
	}

	// A plain run in the leaf formats the untracked file and leaves the top's alone.
	output, exitCode := run(leaf)
	if exitCode != 0 {
		test.Errorf("the leaf's plain run exited %d:\n%s", exitCode, output)
	}
	if got := readForTest(test, untracked); got != "export const untracked = 2;\n" {
		test.Errorf("the leaf's plain run did not format its untracked file:\n%s\noutput:\n%s", got, output)
	}
	if got := readForTest(test, topUgly); got != "export   const   topUgly  =  2\n" {
		test.Errorf("the leaf's plain run wrote the top's file:\n%s", got)
	}

	// A plain run at the top formats the top as it always did, and the leaf below it too (#s1jv8bs).
	later := filepath.Join(leaf, "source", "Later.ts")
	writeTree(test, leaf, map[string]string{"source/Later.ts": "export   const   later  =  3\n"})
	output, exitCode = run(top)
	if exitCode != 0 {
		test.Errorf("the top's plain run exited %d:\n%s", exitCode, output)
	}
	if got := readForTest(test, topUgly); got != "export const topUgly = 2;\n" {
		test.Errorf("the top's plain run did not format the top:\n%s\noutput:\n%s", got, output)
	}
	if got := readForTest(test, later); got != "export const later = 3;\n" {
		test.Errorf("the top's plain run did not format the leaf below it:\n%s\noutput:\n%s", got, output)
	}
}
