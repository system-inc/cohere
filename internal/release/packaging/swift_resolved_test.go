//go:build unix

package release

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// installResolvedSet writes an installed resolved set as Machines installs one: its scratch, two checkouts, each with
// its manifest and git's `HEAD` as SwiftPM's are, and SwiftPM's workspace state, beside the Package.resolved it was
// resolved from. It returns the set.
func installResolvedSet(test *testing.T) string {
	test.Helper()
	set := test.TempDir()
	for _, name := range []string{"swift-syntax", "swift-format"} {
		writeFile(test, filepath.Join(set, "scratch", "checkouts", name, "Package.swift"), "// installed\n")
		writeFile(test, filepath.Join(set, "scratch", "checkouts", name, ".git", "HEAD"), "ref: refs/heads/main\n")
	}
	writeFile(test, filepath.Join(set, "scratch", "workspace-state.json"), "{}\n")
	writeFile(test, filepath.Join(set, "Package.resolved"), "{}\n")
	return set
}

// An installed set's scratch is copied whole into a scratch path that holds no checkouts yet, one that doesn't exist or
// one that is empty, and a scratch path holding every one of the set's checkouts already, an earlier build's, is left
// as it was, one of them a worktree whose `.git` is a file; either way the flags every SwiftPM call adds are
// returned. With no set named, nothing is copied or made and no flag is returned.
//
// Not parallel: it names the set with test.Setenv.
func TestAnInstalledSwiftSetIsCopiedOnlyIntoAScratchMissingItsCheckouts(test *testing.T) {
	set := installResolvedSet(test)

	test.Setenv(SwiftResolvedVariable, "")
	unnamed := filepath.Join(test.TempDir(), "scratch")
	if flags, unnamedError := SwiftResolvedArguments(unnamed); unnamedError != nil || flags != nil {
		test.Errorf("with no set named it returned %q (%v), want no flag", flags, unnamedError)
	}
	if _, statError := os.Stat(unnamed); statError == nil {
		test.Errorf("with no set named it made the scratch %s", unnamed)
	}

	test.Setenv(SwiftResolvedVariable, set)
	for _, scratch := range []string{filepath.Join(test.TempDir(), "a fresh scratch"), test.TempDir()} {
		flags, copyError := SwiftResolvedArguments(scratch)
		if copyError != nil || !slices.Equal(flags, []string{"--disable-sandbox", "--skip-update"}) {
			test.Fatalf("a scratch with no checkouts got %q (%v), want the two flags", flags, copyError)
		}
		for _, name := range []string{filepath.Join("checkouts", "swift-syntax", "Package.swift"),
			"workspace-state.json"} {
			if _, statError := os.Stat(filepath.Join(scratch, name)); statError != nil {
				test.Errorf("the set's %s wasn't copied into %s: %v", name, scratch, statError)
			}
		}
		if _, statError := os.Stat(filepath.Join(scratch, "scratch")); statError == nil {
			test.Errorf("the set's scratch was copied into %s as a directory of its own, not its contents", scratch)
		}
	}

	kept := test.TempDir()
	for _, name := range []string{"earlier", "swift-syntax", "swift-format"} {
		writeFile(test, filepath.Join(kept, "checkouts", name, "Package.swift"), "// an earlier build's\n")
	}
	writeFile(test, filepath.Join(kept, "checkouts", "swift-syntax", ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(test, filepath.Join(kept, "checkouts", "swift-format", ".git"), "gitdir: /elsewhere\n")
	flags, keptError := SwiftResolvedArguments(kept)
	if keptError != nil || !slices.Equal(flags, []string{"--disable-sandbox", "--skip-update"}) {
		test.Fatalf("a scratch with checkouts got %q (%v), want the two flags", flags, keptError)
	}
	entries, readError := os.ReadDir(kept)
	if readError != nil {
		test.Fatal(readError)
	}
	if len(entries) != 1 || entries[0].Name() != "checkouts" {
		test.Errorf("a scratch with checkouts was copied into: it holds %v", entries)
	}
	earlier, readError := os.ReadFile(filepath.Join(kept, "checkouts", "swift-syntax", "Package.swift"))
	if readError != nil || string(earlier) != "// an earlier build's\n" {
		test.Errorf("the set's checkouts were copied over an earlier build's: %q (%v)", earlier, readError)
	}
}

// A checkout gone from a scratch whose `checkouts` stayed, as a cache trimmed oldest first left swift-format's
// (J-kkjp3js), empties the scratch whole and gets the set's scratch again: the gone package back, the kept one the
// set's again, and what no set holds gone too, the build's `out` and `manifest.pif` a trim left half there
// (J-mzqnb9e), so the scratch ends exactly the set's and SwiftPM never reaches for the network. Red under:
// swiftResolvedMissing naming none.
//
// Not parallel: it names the set with test.Setenv.
func TestAnInstalledSwiftSetIsCopiedAgainWhenACheckoutIsGone(test *testing.T) {
	set := installResolvedSet(test)
	test.Setenv(SwiftResolvedVariable, set)
	scratch := test.TempDir()
	if _, copyError := SwiftResolvedArguments(scratch); copyError != nil {
		test.Fatal(copyError)
	}
	writeFile(test, filepath.Join(scratch, "checkouts", "swift-syntax", "Package.swift"), "// written since\n")
	writeFile(test, filepath.Join(scratch, "workspace-state.json"), "{\"written\": \"since\"}\n")
	writeFile(test, filepath.Join(scratch, "out", "junk"), "a trimmed build's\n")
	writeFile(test, filepath.Join(scratch, "manifest.pif"), "a trimmed build's\n")
	if removeError := os.RemoveAll(filepath.Join(scratch, "checkouts", "swift-format")); removeError != nil {
		test.Fatal(removeError)
	}
	flags, againError := SwiftResolvedArguments(scratch)
	if againError != nil || !slices.Equal(flags, []string{"--disable-sandbox", "--skip-update"}) {
		test.Fatalf("a scratch missing a checkout got %q (%v), want the two flags", flags, againError)
	}
	installed := filepath.Join(set, "scratch")
	if got, want := readStagedTree(test, scratch), readStagedTree(test, installed); !maps.Equal(got, want) {
		test.Errorf("after the set was copied again, the scratch holds %v, want exactly the set's %v", got, want)
	}
	entries, readError := os.ReadDir(scratch)
	if readError != nil {
		test.Fatal(readError)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !slices.Equal(names, []string{"checkouts", "workspace-state.json"}) {
		test.Errorf("after the set was copied again, the scratch holds %q, want only the set's entries", names)
	}
	information, statError := os.Stat(filepath.Join(scratch, "checkouts", "swift-format"))
	if statError != nil || information.Mode().Perm()&0o200 == 0 {
		test.Errorf("the copied-again swift-format checkout isn't writable by its owner: %v", statError)
	}
}

// Every checkout folder in place with no file in any of them, each `.git` an empty folder tree, as Machines read
// Shackler's trimmed scratch (J-mzqnb9e), is no checkout at all: the scratch is emptied and gets the set's scratch
// again, so SwiftPM finds every pin checked out. Red under: swiftResolvedCheckedOut taking the folder, or its `.git`,
// as the checkout.
//
// Not parallel: it names the set with test.Setenv.
func TestAnInstalledSwiftSetIsCopiedAgainOverEmptyCheckoutFolders(test *testing.T) {
	set := installResolvedSet(test)
	test.Setenv(SwiftResolvedVariable, set)
	scratch := test.TempDir()
	for _, name := range []string{"swift-syntax", "swift-format"} {
		if makeError := os.MkdirAll(filepath.Join(scratch, "checkouts", name, ".git", "objects", "pack"),
			0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	flags, againError := SwiftResolvedArguments(scratch)
	if againError != nil || !slices.Equal(flags, []string{"--disable-sandbox", "--skip-update"}) {
		test.Fatalf("a scratch of empty checkout folders got %q (%v), want the two flags", flags, againError)
	}
	installed := filepath.Join(set, "scratch")
	if got, want := readStagedTree(test, scratch), readStagedTree(test, installed); !maps.Equal(got, want) {
		test.Errorf("a scratch of empty checkout folders holds %v, want exactly the set's %v", got, want)
	}
	emptied := filepath.Join(scratch, "checkouts", "swift-format", ".git", "objects")
	if _, statError := os.Stat(emptied); statError == nil {
		test.Error("the empty checkout folders stayed in the scratch the set was copied into")
	}
}

// A sandbox that refuses clonefile, as an integrate job's on Shackler does (J-pjh3d4h), still gets the set: the clone
// fails, whatever it left is cleared, and a plain copy writes the same files. The set is read-only, as Machines
// installs it, and every copied file and directory ends writable by its owner either way, since SwiftPM writes into its
// scratch. The cp first on `PATH` here refuses `-cR` in the words Shackler's sandbox used, after leaving a partial
// file, and hands every other copy to the real cp.
//
// Not parallel: it puts a refusing cp first on `PATH` and names the set, with test.Setenv.
func TestAnInstalledSwiftSetIsCopiedWhereCloningIsRefused(test *testing.T) {
	set := installResolvedSet(test)
	readOnly := func(mode string) {
		test.Helper()
		if output, modeError := exec.Command("chmod", "-R", mode, set).CombinedOutput(); modeError != nil {
			test.Fatalf("chmod -R %s %s: %v: %s", mode, set, modeError, output)
		}
	}
	readOnly("a-w")
	// The set's files go writable again before test.TempDir removes them.
	test.Cleanup(func() { readOnly("u+w") })
	bin := test.TempDir()
	refusing := "#!/bin/sh\nif [ \"$1\" = -cR ]; then\n  for last; do :; done\n  : > \"$last/partial-clone\"\n" +
		"  echo 'cp: clonefile failed: Operation not permitted' >&2\n  exit 1\nfi\nexec /bin/cp \"$@\"\n"
	writeError := executable_testing.WriteFile(filepath.Join(bin, "cp"), []byte(refusing), 0o755)
	if writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv(SwiftResolvedVariable, set)
	scratch := test.TempDir()
	flags, copyError := SwiftResolvedArguments(scratch)
	if copyError != nil || !slices.Equal(flags, []string{"--disable-sandbox", "--skip-update"}) {
		test.Fatalf("a refused clone gave %q (%v), want the two flags from a plain copy", flags, copyError)
	}
	if _, statError := os.Stat(filepath.Join(scratch, "partial-clone")); statError == nil {
		test.Error("what the refused clone left stayed in the scratch")
	}
	for _, name := range []string{"checkouts", filepath.Join("checkouts", "swift-syntax"),
		filepath.Join("checkouts", "swift-syntax", "Package.swift"), "workspace-state.json"} {
		information, statError := os.Stat(filepath.Join(scratch, name))
		if statError != nil {
			test.Errorf("the set's %s wasn't copied: %v", name, statError)
			continue
		}
		if information.Mode().Perm()&0o200 == 0 {
			test.Errorf("the copied %s is %v, not writable by its owner", name, information.Mode().Perm())
		}
	}
}

// coreutils' cp, a Linux box's, copies the set's contents into the scratch as macOS's does, never a directory named
// scratch beneath it (#9747vyy). The cp first on `PATH` here answers as coreutils' does: it refuses `-c`, and copies a
// source that ends in a slash as the directory itself, beneath the target, and only one that ends in `/.` as its
// contents.
//
// Not parallel: it puts a cp shaped as coreutils' first on `PATH` and names the set, with test.Setenv.
func TestAnInstalledSwiftSetIsCopiedByCoreutilsCp(test *testing.T) {
	set := installResolvedSet(test)
	bin := test.TempDir()
	coreutils := "#!/bin/sh\ncase \"$1\" in -cR) echo \"cp: invalid option -- 'c'\" >&2; exit 1 ;; esac\n" +
		"case \"$2\" in */.) exec /bin/cp -R \"$2\" \"$3\" ;; esac\nexec /bin/cp -R \"${2%/}\" \"$3\"\n"
	writeError := executable_testing.WriteFile(filepath.Join(bin, "cp"), []byte(coreutils), 0o755)
	if writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv(SwiftResolvedVariable, set)
	scratch := test.TempDir()
	flags, copyError := SwiftResolvedArguments(scratch)
	if copyError != nil || !slices.Equal(flags, []string{"--disable-sandbox", "--skip-update"}) {
		test.Fatalf("coreutils' cp gave %q (%v), want the two flags from a plain copy", flags, copyError)
	}
	if _, statError := os.Stat(filepath.Join(scratch, "checkouts", "swift-syntax", "Package.swift")); statError != nil {
		test.Errorf("the set's checkouts weren't copied into the scratch itself: %v", statError)
	}
	if _, statError := os.Stat(filepath.Join(scratch, "scratch")); statError == nil {
		test.Errorf("coreutils' cp copied the set's scratch into %s as a directory of its own, not its contents",
			scratch)
	}
}

// A set that can't be copied is refused in words, never built around: one named by no whole path, and one whose scratch
// cp can't copy, which says cp's own words.
//
// Not parallel: it names the set with test.Setenv.
func TestAnInstalledSwiftSetThatCantBeCopiedIsRefused(test *testing.T) {
	test.Setenv(SwiftResolvedVariable, "relative/set")
	if _, relativeError := SwiftResolvedArguments(test.TempDir()); relativeError == nil ||
		!strings.Contains(relativeError.Error(), "is no directory's whole path") {
		test.Errorf("a set named by a relative path was taken: %v", relativeError)
	}
	empty := test.TempDir()
	test.Setenv(SwiftResolvedVariable, empty)
	if _, copyError := SwiftResolvedArguments(test.TempDir()); copyError == nil ||
		!strings.Contains(copyError.Error(), "copying the installed resolved set "+filepath.Join(empty, "scratch")) ||
		!strings.Contains(copyError.Error(), "cp -cR failed (") || !strings.Contains(copyError.Error(), "and cp -R: ") {
		test.Errorf("a set with no scratch wasn't refused naming its copy: %v", copyError)
	}
}

// A release's build of cohere-swift carries the two flags on each of its SwiftPM calls, the resolve, the build and its
// `--show-bin-path`, when an installed set is named, and none of them when none is, and states the tree's state on
// each, the answer the tree was read as, in place of one this process inherited. The swift on the path here records
// each call's arguments and the state it was stated, a line each, and names a directory holding a product, which is no
// executable, so the build is refused after its SwiftPM calls, at the product's checks. The tree is read by a reader
// of the test's own, since no test here starts git; set modified when the set is named, so each answer is stated once.
//
// Not parallel: it puts a fake swift first on `PATH`, names the set and states a tree's state, with test.Setenv.
func TestAReleasesSwiftPmCallsCarryTheInstalledSetsFlags(test *testing.T) {
	bin := test.TempDir()
	product := test.TempDir()
	calls := filepath.Join(test.TempDir(), "calls")
	stated := filepath.Join(test.TempDir(), "stated")
	writeFile(test, filepath.Join(product, SwiftBinaryFileName), "#!/bin/sh\n")
	fake := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\n" +
		"echo \"${" + SwiftSourceTreeModifiedVariable + "-unset}\" >> '" + stated + "'\n" +
		"case \"$*\" in\n*--show-bin-path*) echo " + product + " ;;\nesac\n"
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "swift"), []byte(fake), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv(SwiftSourceTreeModifiedVariable, "inherited")
	set := installResolvedSet(test)

	for _, named := range []bool{false, true} {
		test.Setenv(SwiftResolvedVariable, map[bool]string{false: "", true: set}[named])
		for _, recording := range []string{calls, stated} {
			if removeError := os.Remove(recording); removeError != nil && !os.IsNotExist(removeError) {
				test.Fatal(removeError)
			}
		}
		module := test.TempDir()
		if makeError := os.MkdirAll(filepath.Join(module, "swift_language", "Sources", "CohereSwift", "Command"),
			0o755); makeError != nil {
			test.Fatal(makeError)
		}
		asked := ""
		readTreeState := func(moduleDirectory string) (bool, error) {
			asked = moduleDirectory
			return named, nil
		}
		buildError := buildSwiftBinary(module, test.TempDir(), Target{GoOperatingSystem: "darwin",
			GoArchitecture: runtime.GOARCH}, filepath.Join(test.TempDir(), SwiftBinaryFileName), "0.2.0",
			"0123456789abcdef", readTreeState)
		if asked != module {
			test.Fatalf("the tree's state was asked of %q, and the module is %s", asked, module)
		}
		if buildError == nil || strings.Contains(buildError.Error(), "cohere-swift's dependencies") ||
			strings.Contains(buildError.Error(), "building cohere-swift") ||
			strings.Contains(buildError.Error(), "asking SwiftPM") {
			test.Fatalf("the build didn't reach the product's checks past its SwiftPM calls: %v", buildError)
		}
		recorded, readError := os.ReadFile(calls)
		if readError != nil {
			test.Fatal(readError)
		}
		lines := strings.Split(strings.TrimSpace(string(recorded)), "\n")
		if len(lines) != 3 || !strings.HasPrefix(lines[0], "package resolve ") ||
			!strings.HasPrefix(lines[1], "build ") || !strings.HasSuffix(lines[2], " --show-bin-path") {
			test.Fatalf("SwiftPM was called %q, want the resolve, the build and its --show-bin-path", lines)
		}
		for _, line := range lines {
			flagged := strings.Contains(line, " --disable-sandbox") && strings.Contains(line, " --skip-update")
			unflagged := !strings.Contains(line, "--disable-sandbox") && !strings.Contains(line, "--skip-update")
			if named && !flagged || !named && !unflagged {
				test.Errorf("with a set named %v, SwiftPM was called %q", named, line)
			}
		}
		statedRecording, readError := os.ReadFile(stated)
		if readError != nil {
			test.Fatal(readError)
		}
		statedLines := strings.Split(strings.TrimSpace(string(statedRecording)), "\n")
		want := strconv.FormatBool(named)
		if len(statedLines) != 3 || statedLines[0] != want || statedLines[1] != want || statedLines[2] != want {
			test.Errorf("a tree read as modified %v was stated to its three SwiftPM calls as %q", named, statedLines)
		}
	}
}
