//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// globalUpdateTestUid is the user the fake host's gui domain is of.
const globalUpdateTestUid = 501

// globalUpdateFake is a host's outside world for a test: a home below a temporary directory, a build that writes a
// stand-in binary, and a launchctl that records each call and answers it by answer, none of them the machine's.
type globalUpdateFake struct {
	calls  [][]string
	built  []string
	pauses []time.Duration
	answer func(arguments []string) int
	said   bytes.Buffer
	output *bufio.Writer
}

// saidSoFar is what the fake's host has said.
func (fake *globalUpdateFake) saidSoFar(test *testing.T) string {
	test.Helper()
	if flushError := fake.output.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	return fake.said.String()
}

// host is the fake's host for home, its links resolved as the filesystem's are, all of them below the test's
// temporary directory.
func (fake *globalUpdateFake) host(home string) globalUpdateHost {
	if fake.output == nil {
		fake.output = bufio.NewWriter(&fake.said)
	}
	return globalUpdateHost{
		home:         home,
		uid:          globalUpdateTestUid,
		resolveLinks: filepath.EvalSymlinks,
		build: func(binary string) error {
			fake.built = append(fake.built, binary)
			return os.WriteFile(binary, []byte("a stand-in for cohere-global-update\n"), 0o755)
		},
		launchctl: func(arguments ...string) (int, string, error) {
			fake.calls = append(fake.calls, arguments)
			if fake.answer == nil {
				return 0, "", nil
			}
			code := fake.answer(arguments)
			if code == 0 {
				return 0, "", nil
			}
			return code, "launchctl's answer", nil
		},
		pause: func(duration time.Duration) {
			fake.pauses = append(fake.pauses, duration)
		},
		output: fake.output,
	}
}

// globalUpdateHome is a home whose `.local/bin/cohere` links to the `cohere` in an npm prefix's bin, which npm links to
// the global install's launcher below that prefix, and the prefix with its links resolved. Both paths hold a space and
// characters XML escapes.
func globalUpdateHome(test *testing.T) (string, string) {
	test.Helper()
	root := test.TempDir()
	home := filepath.Join(root, "Kirk's <home> & more")
	prefix := filepath.Join(root, "node versions", "v24.14.1")
	launcher := filepath.Join(prefix, globalUpdatePackage)
	globalUpdateMakeFile(test, launcher)
	globalUpdateLinkTo(test, filepath.Join(prefix, "bin", "cohere"),
		filepath.Join("..", "lib", "node_modules", "@system-inc", "cohere", "bin", "cohere"))
	globalUpdateLinkTo(test, filepath.Join(home, globalUpdateLink), filepath.Join(prefix, "bin", "cohere"))
	resolved, resolveError := filepath.EvalSymlinks(prefix)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return home, resolved
}

// globalUpdateMakeFile writes a file at path, making its directory.
func globalUpdateMakeFile(test *testing.T, path string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
}

// globalUpdateLinkTo makes a symbolic link at path to target, making its directory.
func globalUpdateLinkTo(test *testing.T, path string, target string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if linkError := os.Symlink(target, path); linkError != nil {
		test.Fatal(linkError)
	}
}

// globalUpdatePlistValue is an element of a plist as encoding/xml's tokens read it: its name, its text, and the
// elements it holds.
type globalUpdatePlistValue struct {
	name  string
	text  string
	items []globalUpdatePlistValue
}

// globalUpdateReadElement reads the element whose start decoder just read, named name, through its end.
func globalUpdateReadElement(decoder *xml.Decoder, name string) (globalUpdatePlistValue, error) {
	element := globalUpdatePlistValue{name: name}
	for {
		token, tokenError := decoder.Token()
		if tokenError != nil {
			return element, tokenError
		}
		switch read := token.(type) {
		case xml.StartElement:
			item, itemError := globalUpdateReadElement(decoder, read.Name.Local)
			if itemError != nil {
				return element, itemError
			}
			element.items = append(element.items, item)
		case xml.CharData:
			element.text += string(read)
		case xml.EndElement:
			element.text = strings.TrimSpace(element.text)
			return element, nil
		}
	}
}

// globalUpdateReadPlist parses the plist at path into its dict's values by their keys.
func globalUpdateReadPlist(test *testing.T, path string) map[string]globalUpdatePlistValue {
	test.Helper()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	decoder := xml.NewDecoder(bytes.NewReader(contents))
	plist := globalUpdatePlistValue{}
	for plist.name != "plist" {
		token, tokenError := decoder.Token()
		if tokenError != nil {
			test.Fatalf("the plist doesn't parse: %v\n%s", tokenError, contents)
		}
		if start, isStart := token.(xml.StartElement); isStart {
			element, elementError := globalUpdateReadElement(decoder, start.Name.Local)
			if elementError != nil {
				test.Fatalf("the plist doesn't parse: %v\n%s", elementError, contents)
			}
			plist = element
		}
	}
	if len(plist.items) != 1 || plist.items[0].name != "dict" {
		test.Fatalf("the plist holds no dict alone:\n%s", contents)
	}
	items := plist.items[0].items
	if len(items)%2 != 0 {
		test.Fatalf("the plist's dict holds %d elements, not keys and values:\n%s", len(items), contents)
	}
	values := map[string]globalUpdatePlistValue{}
	for index := 0; index < len(items); index += 2 {
		if items[index].name != "key" {
			test.Fatalf("the plist's dict holds a %s where a key belongs:\n%s", items[index].name, contents)
		}
		values[items[index].text] = items[index+1]
	}
	return values
}

func TestGlobalUpdateInstallFindsThePrefixAtTheEndOfTheLinks(test *testing.T) {
	test.Parallel()
	home, prefix := globalUpdateHome(test)
	fake := &globalUpdateFake{}
	if installError := globalUpdateInstall(fake.host(home)); installError != nil {
		test.Fatal(installError)
	}
	plist := globalUpdateReadPlist(test, globalUpdatePathsIn(home).plist)
	arguments := []string{}
	for _, item := range plist["ProgramArguments"].items {
		arguments = append(arguments, item.text)
	}
	if want := []string{globalUpdatePathsIn(home).binary, "--prefix", prefix}; !slices.Equal(arguments, want) {
		test.Errorf("ProgramArguments are %q, want %q", arguments, want)
	}
	if !strings.Contains(fake.saidSoFar(test), prefix) {
		test.Errorf("install doesn't name the prefix %s:\n%s", prefix, fake.saidSoFar(test))
	}
}

func TestGlobalUpdateInstallRefusesALinkIntoADevCheckout(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	home := filepath.Join(root, "home")
	dispatch := filepath.Join(root, "cohere", ".build", "cohere-dispatch")
	globalUpdateMakeFile(test, dispatch)
	globalUpdateLinkTo(test, filepath.Join(home, globalUpdateLink), dispatch)
	fake := &globalUpdateFake{}
	installError := globalUpdateInstall(fake.host(home))
	if installError == nil {
		test.Fatal("install took a link into a dev checkout's cohere-dispatch for an npm global install")
	}
	if !strings.Contains(installError.Error(), filepath.Join(".build", "cohere-dispatch")) {
		test.Errorf("the refusal doesn't name where the link leads: %v", installError)
	}
	if len(fake.built) > 0 || len(fake.calls) > 0 {
		test.Errorf("a refused install built %q and ran launchctl %q", fake.built, fake.calls)
	}
	if _, statError := os.Stat(globalUpdatePathsIn(home).plist); !os.IsNotExist(statError) {
		test.Errorf("a refused install left a plist: %v", statError)
	}
}

func TestGlobalUpdateInstallRefusesAHomeWithNoLink(test *testing.T) {
	test.Parallel()
	home := test.TempDir()
	fake := &globalUpdateFake{}
	installError := globalUpdateInstall(fake.host(home))
	if installError == nil || !strings.Contains(installError.Error(), "install the npm release globally first") {
		test.Errorf("install with no link said %v", installError)
	}
}

func TestGlobalUpdatePlistHoldsEveryKeyItsPathsWithSpacesIntact(test *testing.T) {
	test.Parallel()
	home, prefix := globalUpdateHome(test)
	fake := &globalUpdateFake{}
	if installError := globalUpdateInstall(fake.host(home)); installError != nil {
		test.Fatal(installError)
	}
	paths := globalUpdatePathsIn(home)
	plist := globalUpdateReadPlist(test, paths.plist)
	for key, want := range map[string][2]string{
		"Label":             {"string", globalUpdateLabel},
		"StartInterval":     {"integer", "600"},
		"RunAtLoad":         {"true", ""},
		"ProcessType":       {"string", "Background"},
		"LowPriorityIO":     {"true", ""},
		"Nice":              {"integer", "10"},
		"StandardOutPath":   {"string", paths.log},
		"StandardErrorPath": {"string", paths.log},
	} {
		value, held := plist[key]
		if !held {
			test.Errorf("the plist holds no %s", key)
			continue
		}
		if value.name != want[0] || value.text != want[1] {
			test.Errorf("the plist's %s is <%s>%s, want <%s>%s", key, value.name, value.text, want[0],
				want[1])
		}
	}
	arguments := plist["ProgramArguments"]
	if arguments.name != "array" || len(arguments.items) != 3 {
		test.Fatalf("the plist's ProgramArguments is %+v, want an array of three", arguments)
	}
	for index, want := range []string{paths.binary, "--prefix", prefix} {
		if item := arguments.items[index]; item.name != "string" || item.text != want {
			test.Errorf("ProgramArguments' %d is <%s>%s, want <string>%s", index, item.name, item.text, want)
		}
	}
	if !strings.Contains(paths.binary, " ") || !strings.Contains(prefix, " ") {
		test.Errorf("the binary %s or the prefix %s holds no space, so nothing showed one survives", paths.binary,
			prefix)
	}
}

func TestGlobalUpdateInstallBuildsThenBootsOutAndBootstraps(test *testing.T) {
	test.Parallel()
	home, _ := globalUpdateHome(test)
	fake := &globalUpdateFake{answer: func(arguments []string) int {
		if arguments[0] == "bootout" {
			return 3 // No such process: nothing was loaded.
		}
		return 0
	}}
	if installError := globalUpdateInstall(fake.host(home)); installError != nil {
		test.Fatal(installError)
	}
	paths := globalUpdatePathsIn(home)
	if want := []string{paths.binary}; !slices.Equal(fake.built, want) {
		test.Errorf("install built %q, want %q", fake.built, want)
	}
	want := [][]string{
		{"bootout", "gui/501/" + globalUpdateLabel},
		{"bootstrap", "gui/501", paths.plist},
	}
	if !slices.EqualFunc(fake.calls, want, slices.Equal) {
		test.Errorf("install ran launchctl %q, want %q", fake.calls, want)
	}
	for _, said := range []string{paths.binary, paths.plist, paths.log, "every 10 minutes"} {
		if !strings.Contains(fake.saidSoFar(test), said) {
			test.Errorf("install doesn't say %q:\n%s", said, fake.saidSoFar(test))
		}
	}
}

func TestGlobalUpdateInstallTwiceLeavesOnePlistTheSame(test *testing.T) {
	test.Parallel()
	home, _ := globalUpdateHome(test)
	loaded := false
	fake := &globalUpdateFake{}
	fake.answer = func(arguments []string) int {
		switch arguments[0] {
		case "bootout":
			if !loaded {
				return 113 // Could not find specified service.
			}
			loaded = false
		case "bootstrap":
			if loaded {
				return 37 // Already loaded, as launchctl refuses a second bootstrap.
			}
			loaded = true
		}
		return 0
	}
	paths := globalUpdatePathsIn(home)
	if installError := globalUpdateInstall(fake.host(home)); installError != nil {
		test.Fatal(installError)
	}
	first, firstError := os.ReadFile(paths.plist)
	if firstError != nil {
		test.Fatal(firstError)
	}
	if installError := globalUpdateInstall(fake.host(home)); installError != nil {
		test.Fatalf("a second install refused: %v", installError)
	}
	second, secondError := os.ReadFile(paths.plist)
	if secondError != nil {
		test.Fatal(secondError)
	}
	if !bytes.Equal(first, second) {
		test.Errorf("a second install wrote another plist:\n%s\nwhere the first wrote:\n%s", second, first)
	}
	entries, listError := os.ReadDir(filepath.Dir(paths.plist))
	if listError != nil {
		test.Fatal(listError)
	}
	if len(entries) != 1 {
		test.Errorf("two installs left %d files in LaunchAgents, want 1", len(entries))
	}
	if !loaded || len(fake.calls) != 4 {
		test.Errorf("two installs ran launchctl %q, leaving the agent loaded: %t", fake.calls, loaded)
	}
}

func TestGlobalUpdateInstallRetriesABootstrapWhileTheOldAgentLeaves(test *testing.T) {
	test.Parallel()
	home, _ := globalUpdateHome(test)
	bootstraps := 0
	fake := &globalUpdateFake{answer: func(arguments []string) int {
		if arguments[0] != "bootstrap" {
			return 0
		}
		bootstraps++
		if bootstraps < 3 {
			return globalUpdateInputOutputError
		}
		return 0
	}}
	if installError := globalUpdateInstall(fake.host(home)); installError != nil {
		test.Fatal(installError)
	}
	if bootstraps != 3 || len(fake.pauses) != 2 {
		test.Errorf("install bootstrapped %d times and paused %d, want 3 and 2", bootstraps, len(fake.pauses))
	}
}

func TestGlobalUpdateInstallRefusesABootstrapThatKeepsFailing(test *testing.T) {
	test.Parallel()
	home, _ := globalUpdateHome(test)
	fake := &globalUpdateFake{answer: func(arguments []string) int {
		if arguments[0] == "bootstrap" {
			return globalUpdateInputOutputError
		}
		return 0
	}}
	if installError := globalUpdateInstall(fake.host(home)); installError == nil {
		test.Fatal("install took a bootstrap that never loaded for one that did")
	}
	if len(fake.calls) != 1+globalUpdateBootstrapAttempts {
		test.Errorf("install ran launchctl %d times, want a bootout and %d bootstraps", len(fake.calls),
			globalUpdateBootstrapAttempts)
	}
}

func TestGlobalUpdateBootoutFailingOtherwiseThanNotLoadedRefuses(test *testing.T) {
	test.Parallel()
	home, _ := globalUpdateHome(test)
	fake := &globalUpdateFake{answer: func(arguments []string) int {
		if arguments[0] == "bootout" {
			return 1
		}
		return 0
	}}
	if installError := globalUpdateInstall(fake.host(home)); installError == nil {
		test.Error("install took a bootout that failed for one that found nothing loaded")
	}
	if uninstallError := globalUpdateUninstall(fake.host(home)); uninstallError == nil {
		test.Error("uninstall took a bootout that failed for one that found nothing loaded")
	}
}

func TestGlobalUpdateUninstallRemovesThePlistTheBinaryAndTheStateAndKeepsTheLog(test *testing.T) {
	test.Parallel()
	home, _ := globalUpdateHome(test)
	fake := &globalUpdateFake{}
	if installError := globalUpdateInstall(fake.host(home)); installError != nil {
		test.Fatal(installError)
	}
	paths := globalUpdatePathsIn(home)
	globalUpdateMakeFile(test, paths.state)
	globalUpdateMakeFile(test, paths.log)
	fake.calls = nil
	if uninstallError := globalUpdateUninstall(fake.host(home)); uninstallError != nil {
		test.Fatal(uninstallError)
	}
	for _, path := range []string{paths.plist, paths.binary, paths.state} {
		if _, statError := os.Stat(path); !os.IsNotExist(statError) {
			test.Errorf("uninstall left %s: %v", path, statError)
		}
		if !strings.Contains(fake.saidSoFar(test), "removed "+path) {
			test.Errorf("uninstall doesn't say it removed %s:\n%s", path, fake.saidSoFar(test))
		}
	}
	if _, statError := os.Stat(paths.log); statError != nil {
		test.Errorf("uninstall removed the log: %v", statError)
	}
	if want := [][]string{{"bootout", "gui/501/" + globalUpdateLabel}}; !slices.EqualFunc(fake.calls, want,
		slices.Equal) {
		test.Errorf("uninstall ran launchctl %q, want %q", fake.calls, want)
	}
}

func TestGlobalUpdateUninstallWithNothingInstalledSucceeds(test *testing.T) {
	test.Parallel()
	home := test.TempDir()
	fake := &globalUpdateFake{answer: func([]string) int {
		return 3 // No such process: nothing was loaded.
	}}
	if uninstallError := globalUpdateUninstall(fake.host(home)); uninstallError != nil {
		test.Fatal(uninstallError)
	}
	if !strings.Contains(fake.saidSoFar(test), "nothing was installed") {
		test.Errorf("uninstall with nothing installed said:\n%s", fake.saidSoFar(test))
	}
}
