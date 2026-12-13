package global_update

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/release/npm_registry"
)

// Every tick here runs in a fake world: a registry answering npm's documents from a table, commands answered by name
// and arguments in place of npm, cohere, ps and ahra, a link table in place of the filesystem's links, and a home of
// the test's own for the log, the state file and ahra. No tick reaches the network or starts a process.

// testPrefix is the npm global prefix every tick here is installed for. It is never on disk: only the fake commands
// and links read it.
const testPrefix = "/fake/prefix"

// previousVersion is the version installed before each tick, and newestVersion the registry's `latest`, compared by
// number so a string comparison would rank them the other way.
const (
	previousVersion = "0.2.9"
	newestVersion   = "0.2.10"
)

// updaterProcessIdentifier is the updater's own process in every fake process list.
const updaterProcessIdentifier = 77

// readBackFailure is how a cohere that does not read back answers `--version`.
type readBackFailure struct {
	output    []byte
	exitError error
}

// noBinary is a cohere whose launcher finds no binary for the platform, as a dispatcher installed before its platform
// package was served is.
var noBinary = &readBackFailure{
	output:    []byte("cohere: no binary for darwin-arm64\n"),
	exitError: errors.New("exit status 1"),
}

// fakeWorld is everything a tick reaches, and what it did there.
type fakeWorld struct {
	test *testing.T
	home string
	// temporaryDirectory is where the comment's text is written, which must be empty once the tick ends.
	temporaryDirectory string
	// linkTarget is where ~/.local/bin/cohere leads.
	linkTarget string
	// latest is the dispatcher's `latest` tag.
	latest string
	// notServed is a package the registry does not serve latest in, by the document it is missing from.
	notServed map[string]string
	// installed is the version the prefix's cohere holds, which an `npm install` changes.
	installed string
	// unreadable is a cohere whose `--version` exits 1 whatever is installed.
	unreadable bool
	// broken are the versions whose cohere does not read back once an `npm install` installs them, with how its
	// `--version` answers instead, and installedBroken is how the one installed answers, or nil when it reads back.
	broken          map[string]*readBackFailure
	installedBroken *readBackFailure
	// processes is what `ps` lists, and processesError its failure.
	processes      string
	processesError error
	// ahraError is how ahra fails when it runs.
	ahraError error

	// commands is every command run, as its name and arguments.
	commands []string
	// comments is the text of every comment ahra was asked to leave.
	comments []string
	// fetches counts every read of the registry.
	fetches int
}

// newFakeWorld is a world where everything is ready for newestVersion to install over previousVersion: the link leads
// into the prefix, npm serves all seven packages, no cohere runs, and ahra is installed.
func newFakeWorld(test *testing.T) *fakeWorld {
	world := &fakeWorld{
		test:               test,
		home:               test.TempDir(),
		temporaryDirectory: test.TempDir(),
		linkTarget:         testPrefix + "/lib/node_modules/@system-inc/cohere/bin/cohere",
		latest:             newestVersion,
		notServed:          map[string]string{},
		installed:          previousVersion,
		broken:             map[string]*readBackFailure{},
		processes: "    1 /sbin/launchd\n" +
			"  512 /Applications/Editor.app/Contents/MacOS/Editor --cohere\n" +
			"   77 /fake/prefix/lib/node_modules/@system-inc/cohere-global-update/bin/cohere-global-update\n",
	}
	ahraPath := filepath.Join(world.home, "Projects", "ahra", "node_modules", ".bin", "ahra")
	if makeError := os.MkdirAll(filepath.Dir(ahraPath), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(ahraPath, []byte("#!/bin/sh\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return world
}

// updater is the Updater wired to this world.
func (world *fakeWorld) updater() Updater {
	return Updater{
		Prefix:             testPrefix,
		Home:               world.home,
		Fetch:              world.fetch,
		Run:                world.run,
		ResolveLink:        world.resolveLink,
		Now:                func() time.Time { return time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC) },
		Platform:           "darwin/arm64",
		Environment:        []string{"HOME=" + world.home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin"},
		ProcessIdentifier:  updaterProcessIdentifier,
		TemporaryDirectory: world.temporaryDirectory,
	}
}

// tick runs one tick in this world, failing the test when its log line could not be written.
func (world *fakeWorld) tick() {
	world.test.Helper()
	if tickError := world.updater().Tick(); tickError != nil {
		world.test.Fatalf("the tick could not write its log line: %v", tickError)
	}
	entries, readError := os.ReadDir(world.temporaryDirectory)
	if readError != nil {
		world.test.Fatal(readError)
	}
	if len(entries) != 0 {
		world.test.Fatalf("the tick left %d files in the temporary directory, want the comment's text removed",
			len(entries))
	}
}

func (world *fakeWorld) resolveLink(path string) (string, error) {
	if path == filepath.Join(world.home, ".local", "bin", "cohere") {
		return world.linkTarget, nil
	}
	return path, nil
}

func (world *fakeWorld) fetch(url string, accept string) (int, []byte, error) {
	world.fetches++
	unscoped, isScoped := strings.CutPrefix(url, npm_registry.Registry+"/@system-inc%2f")
	if !isScoped {
		world.test.Fatalf("the tick read %s, which is no @system-inc package's document", url)
	}
	packageName := "@system-inc/" + unscoped
	served := []string{previousVersion}
	if world.notServed[packageName] != accept {
		served = append(served, world.latest)
	}
	quoted := make([]string, 0, len(served))
	for _, version := range served {
		quoted = append(quoted, strconv.Quote(version)+":{}")
	}
	return 200, []byte(`{"dist-tags":{"latest":` + strconv.Quote(world.latest) + `},"versions":{` +
		strings.Join(quoted, ",") + `}}`), nil
}

func (world *fakeWorld) run(directory string, environment []string, name string, arguments ...string) ([]byte,
	error,
) {
	world.commands = append(world.commands, strings.Join(append([]string{name}, arguments...), " "))
	ahraPath := filepath.Join(world.home, "Projects", "ahra", "node_modules", ".bin", "ahra")
	switch name {
	case testPrefix + "/bin/cohere":
		world.requireCommandEnvironment(environment)
		if world.unreadable {
			return noBinary.output, noBinary.exitError
		}
		if world.installedBroken != nil {
			return world.installedBroken.output, world.installedBroken.exitError
		}
		return []byte("cohere " + world.installed + "\n  platform:       darwin/arm64\n  go:             go1.27.5\n"),
			nil
	case testPrefix + "/bin/npm":
		world.requireCommandEnvironment(environment)
		packageVersion, isInstall := strings.CutPrefix(arguments[2], "@system-inc/cohere@")
		if !isInstall || !slices.Equal(arguments, []string{
			"install", "-g", arguments[2], "--prefer-online", "--no-audit", "--no-fund",
		}) {
			world.test.Fatalf("npm ran with %v, want a global install of the dispatcher at one version", arguments)
		}
		world.installed = packageVersion
		world.installedBroken = world.broken[packageVersion]
		return []byte("changed 2 packages in 3s\n"), nil
	case "/bin/ps":
		return []byte(world.processes), world.processesError
	case ahraPath:
		if _, statError := os.Stat(ahraPath); statError != nil {
			world.test.Fatalf("the tick ran ahra where there is none: %v", statError)
		}
		if directory != filepath.Join(world.home, "Projects", "ahra") || len(arguments) != 7 ||
			!slices.Equal(arguments[:6], []string{"tasks", "comment", "eyax6ez", "--role", "Agent", "--text-file"}) {
			world.test.Fatalf("ahra ran in %s with %v, want a comment on eyax6ez from its text file", directory,
				arguments)
		}
		text, readError := os.ReadFile(arguments[6])
		if readError != nil {
			world.test.Fatalf("ahra's text file could not be read: %v", readError)
		}
		world.comments = append(world.comments, string(text))
		return []byte("commented\n"), world.ahraError
	}
	world.test.Fatalf("the tick ran %s %v, a command the test never named", name, arguments)
	return nil, nil
}

// requireCommandEnvironment fails the test unless a node command runs with the prefix's node first on `PATH` and the
// update check off.
func (world *fakeWorld) requireCommandEnvironment(environment []string) {
	if !slices.Contains(environment, "PATH="+testPrefix+"/bin:/usr/bin:/bin") ||
		!slices.Contains(environment, "COHERE_NO_UPDATE_CHECK=1") {
		world.test.Fatalf("a command ran with %v, want the prefix's bin first on PATH and the update check off",
			environment)
	}
}

// installs is every `npm install` the tick ran, as the package it installed.
func (world *fakeWorld) installs() []string {
	var installs []string
	for _, command := range world.commands {
		if strings.HasPrefix(command, testPrefix+"/bin/npm ") {
			installs = append(installs, strings.Fields(command)[3])
		}
	}
	return installs
}

// logLines is every line the log holds, with its time stamp taken off, or none when there is no log.
func (world *fakeWorld) logLines() []string {
	content, readError := os.ReadFile(filepath.Join(world.home, "Library", "Logs", "cohere-global-update.log"))
	if errors.Is(readError, os.ErrNotExist) {
		return nil
	}
	if readError != nil {
		world.test.Fatal(readError)
	}
	var lines []string
	for line := range strings.Lines(string(content)) {
		stamped, isStamped := strings.CutPrefix(line, "2026-12-13T10:00:00Z ")
		if !isStamped {
			world.test.Fatalf("the log line %q does not open with the tick's time", line)
		}
		lines = append(lines, strings.TrimSuffix(stamped, "\n"))
	}
	return lines
}

// onlyLogLine is the log's one line, failing the test unless it holds exactly one opening with opening.
func (world *fakeWorld) onlyLogLine(opening string) string {
	world.test.Helper()
	lines := world.logLines()
	if len(lines) != 1 || !strings.HasPrefix(lines[0], opening) {
		world.test.Fatalf("the log holds %q, want one line opening with %q", lines, opening)
	}
	return lines[0]
}

// failedVersions is the state file's failed list, or none when there is no state file.
func (world *fakeWorld) failedVersions() []string {
	kept, readError := world.updater().readState()
	if readError != nil {
		world.test.Fatal(readError)
	}
	return kept.Failed
}

// A link that leads anywhere but the prefix's own package, a build of its owner's or another Node's install, is not
// the install the updater follows: the tick runs nothing, reads nothing, and logs where the link leads.
func TestALinkOutsideThePrefixSkipsAndRunsNothing(test *testing.T) {
	test.Parallel()
	for _, linkTarget := range []string{
		"/fake/checkout/cohere/bin/cohere",
		"/fake/other-node/lib/node_modules/@system-inc/cohere/bin/cohere",
		testPrefix + "/lib/node_modules/@system-inc/cohere-darwin-arm64/bin/cohere",
	} {
		world := newFakeWorld(test)
		world.linkTarget = linkTarget
		world.tick()
		if len(world.commands) != 0 || world.fetches != 0 {
			test.Fatalf("a link to %s ran %v and read the registry %d times, want nothing", linkTarget,
				world.commands, world.fetches)
		}
		line := world.onlyLogLine("skipped: ")
		if !strings.Contains(line, linkTarget) || !strings.Contains(line, testPrefix) {
			test.Fatalf("the log line %q does not say where the link leads and what the prefix is", line)
		}
	}
}

// A `latest` that is the installed version, or below it by number though above it as text, installs nothing and
// writes nothing, since a tick that finds nothing newer every ten minutes would bury the log.
func TestTheInstalledVersionOrAnOlderOneInstallsNothingAndLogsNothing(test *testing.T) {
	test.Parallel()
	for _, installed := range []string{newestVersion, "0.2.11", "0.10.0"} {
		world := newFakeWorld(test)
		world.installed = installed
		world.tick()
		if installs := world.installs(); len(installs) != 0 {
			test.Fatalf("with %s installed and %s latest, the tick installed %v", installed, newestVersion, installs)
		}
		if lines := world.logLines(); len(lines) != 0 {
			test.Fatalf("with %s installed and %s latest, the tick logged %q, want nothing", installed, newestVersion,
				lines)
		}
	}
}

// A version that failed here before is never tried again, and saying so every ten minutes would bury the log.
func TestAVersionInTheFailedListIsNotTried(test *testing.T) {
	test.Parallel()
	world := newFakeWorld(test)
	if writeError := world.updater().writeState(state{Failed: []string{newestVersion}}); writeError != nil {
		test.Fatal(writeError)
	}
	world.tick()
	if installs := world.installs(); len(installs) != 0 {
		test.Fatalf("the tick installed %v, a version that failed before", installs)
	}
	if lines := world.logLines(); len(lines) != 0 {
		test.Fatalf("the tick logged %q, want nothing", lines)
	}
}

// A release whose dispatcher is served while one platform package is not, in either of the two documents npm reads,
// is never installed: that install is a cohere with no binary for the platform. The tick logs the wait, naming the
// missing package and no other.
func TestFiveOfSixPlatformsServedNeverInstalls(test *testing.T) {
	test.Parallel()
	for _, missingDocument := range []struct {
		name   string
		accept string
	}{
		{name: "full document", accept: npm_registry.FullDocumentAccept},
		{name: "install document", accept: npm_registry.InstallDocumentAccept},
	} {
		world := newFakeWorld(test)
		world.notServed["@system-inc/cohere-darwin-x64"] = missingDocument.accept
		world.tick()
		if installs := world.installs(); len(installs) != 0 {
			test.Fatalf("with darwin-x64's %s lagging, the tick installed %v", missingDocument.name, installs)
		}
		line := world.onlyLogLine("waited: " + newestVersion + " not served yet: ")
		if !strings.Contains(line, "@system-inc/cohere-darwin-x64 (its "+missingDocument.name+" holds no 0.2.10)") ||
			strings.Count(line, "@system-inc/") != 1 {
			test.Fatalf("the log line %q does not name darwin-x64's %s alone", line, missingDocument.name)
		}
	}
}

// A cohere running from the prefix is never swapped out from under: the tick waits for a later one, and only reads
// the process list.
func TestARunningCohereWaitsAndInstallsNothing(test *testing.T) {
	test.Parallel()
	world := newFakeWorld(test)
	world.processes += " 4242 " + testPrefix + "/bin/node " + testPrefix +
		"/lib/node_modules/@system-inc/cohere/bin/cohere check\n"
	world.tick()
	if installs := world.installs(); len(installs) != 0 {
		test.Fatalf("the tick installed %v while cohere ran", installs)
	}
	world.onlyLogLine("waited: cohere running (pid 4242)")
}

// A process list that cannot be read is not a list with no cohere in it: the tick installs nothing and says why.
func TestAProcessListThatCannotBeReadInstallsNothing(test *testing.T) {
	test.Parallel()
	world := newFakeWorld(test)
	world.processesError = errors.New("exit status 1")
	world.tick()
	if installs := world.installs(); len(installs) != 0 {
		test.Fatalf("the tick installed %v with no process list", installs)
	}
	world.onlyLogLine("failed: the running processes could not be listed")
}

// An installed cohere whose version cannot be read is not installed over, since nothing could roll back to it.
func TestAnInstalledVersionThatCannotBeReadInstallsNothing(test *testing.T) {
	test.Parallel()
	world := newFakeWorld(test)
	world.unreadable = true
	world.tick()
	if installs := world.installs(); len(installs) != 0 {
		test.Fatalf("the tick installed %v over a cohere it could not read", installs)
	}
	world.onlyLogLine("failed: the installed cohere's version could not be read")
}

// With every package served and no cohere running but the updater itself, whose own path sits under the prefix's
// packages, the tick installs the newest version once, reads it back, and logs it.
func TestTheHappyPathInstallsReadsBackAndLogs(test *testing.T) {
	test.Parallel()
	world := newFakeWorld(test)
	world.tick()
	if installs := world.installs(); !slices.Equal(installs, []string{"@system-inc/cohere@" + newestVersion}) {
		test.Fatalf("the tick installed %v, want the dispatcher at %s once", installs, newestVersion)
	}
	if world.installed != newestVersion || len(world.comments) != 0 || len(world.failedVersions()) != 0 {
		test.Fatalf("the tick left %s installed, %d comments and %v failed, want %s and none", world.installed,
			len(world.comments), world.failedVersions(), newestVersion)
	}
	world.onlyLogLine("installed 0.2.10 (was 0.2.9)")
}

// A version that installs and does not read back, whether its cohere fails, still says the version before, or names
// no binary for this platform, is rolled back to the one before, recorded so no tick tries it again, and noted on the
// release's task in a comment that does not open with a name, so it wakes no one.
func TestAFailedReadBackRollsBackRecordsAndCommentsQuietly(test *testing.T) {
	test.Parallel()
	for _, failure := range []struct {
		name    string
		failure *readBackFailure
		words   string
	}{
		{name: "an exit of 1", failure: noBinary, words: "no binary for darwin-arm64"},
		{
			name:    "the version before",
			failure: &readBackFailure{output: []byte("cohere 0.2.9\n  platform:       darwin/arm64\n")},
			words:   "did not open with cohere 0.2.10",
		},
		{
			name: "an exit of 1 after the right lines",
			failure: &readBackFailure{
				output:    []byte("cohere 0.2.10\n  platform:       darwin/arm64\n"),
				exitError: errors.New("exit status 1"),
			},
			words: "cohere --version failed (exit status 1)",
		},
		{
			name:    "another platform",
			failure: &readBackFailure{output: []byte("cohere 0.2.10\n  platform:       linux/arm64\n")},
			words:   "did not name platform darwin/arm64",
		},
	} {
		world := newFakeWorld(test)
		world.broken[newestVersion] = failure.failure
		world.tick()
		if installs := world.installs(); !slices.Equal(installs, []string{
			"@system-inc/cohere@" + newestVersion,
			"@system-inc/cohere@" + previousVersion,
		}) {
			test.Fatalf("with %s, the tick installed %v, want %s and then %s back", failure.name, installs,
				newestVersion, previousVersion)
		}
		if world.installed != previousVersion {
			test.Fatalf("with %s, the tick left %s installed, want %s rolled back to", failure.name, world.installed,
				previousVersion)
		}
		if failed := world.failedVersions(); !slices.Equal(failed, []string{newestVersion}) {
			test.Fatalf("with %s, the state file records %v as failed, want %s", failure.name, failed, newestVersion)
		}
		if len(world.comments) != 1 || strings.HasPrefix(world.comments[0], "@") ||
			!strings.Contains(world.comments[0], newestVersion) ||
			!strings.Contains(world.comments[0], previousVersion) ||
			!strings.Contains(world.comments[0], failure.words) {
			test.Fatalf("with %s, the tick commented %q, want one quiet comment naming both versions and %q",
				failure.name, world.comments, failure.words)
		}
		line := world.onlyLogLine("failed: " + newestVersion)
		if !strings.Contains(line, "rolled back to "+previousVersion) ||
			!strings.HasSuffix(line, "commented on eyax6ez") {
			test.Fatalf("with %s, the log line %q does not say it rolled back and commented", failure.name, line)
		}
	}
}

// A rollback that does not read back either leaves this Mac's cohere possibly unable to run, so its comment opens
// with the release owner's name, which wakes them.
func TestARollbackThatDoesNotReadBackWakesTheOwner(test *testing.T) {
	test.Parallel()
	world := newFakeWorld(test)
	world.broken[newestVersion] = noBinary
	world.broken[previousVersion] = noBinary
	world.tick()
	if len(world.comments) != 1 || !strings.HasPrefix(world.comments[0], "@system_cohere_release ") {
		test.Fatalf("the tick commented %q, want one comment opening with @system_cohere_release", world.comments)
	}
	if failed := world.failedVersions(); !slices.Equal(failed, []string{newestVersion}) {
		test.Fatalf("the state file records %v as failed, want %s", failed, newestVersion)
	}
	line := world.onlyLogLine("failed: " + newestVersion)
	if !strings.Contains(line, "and the rollback to "+previousVersion+" did not read back") {
		test.Fatalf("the log line %q does not say the rollback did not read back", line)
	}
}

// A comment that cannot be left, because ahra is not installed or fails, is said in the log line, and the tick ends
// as any other: the version is still recorded and the line still written.
func TestAMissingOrFailingAhraIsLoggedAndTheTickStillEnds(test *testing.T) {
	test.Parallel()
	missing := newFakeWorld(test)
	missing.broken[newestVersion] = noBinary
	if removeError := os.Remove(
		filepath.Join(missing.home, "Projects", "ahra", "node_modules", ".bin", "ahra"),
	); removeError != nil {
		test.Fatal(removeError)
	}
	missing.tick()
	if line := missing.onlyLogLine("failed: " + newestVersion); !strings.Contains(line, "ahra is not at ") {
		test.Fatalf("the log line %q does not say ahra is missing", line)
	}
	if failed := missing.failedVersions(); !slices.Equal(failed, []string{newestVersion}) {
		test.Fatalf("with ahra missing, the state file records %v as failed, want %s", failed, newestVersion)
	}

	failing := newFakeWorld(test)
	failing.broken[newestVersion] = noBinary
	failing.ahraError = errors.New("exit status 1")
	failing.tick()
	if line := failing.onlyLogLine("failed: " + newestVersion); !strings.Contains(line, "ahra failed (exit status 1)") {
		test.Fatalf("the log line %q does not say ahra failed", line)
	}
}

// A `latest` that is no plain major.minor.patch, a prerelease above all, is never installed, and a tick that finds
// one writes nothing.
func TestAPrereleaseOrNonNumericLatestIsNeverInstalled(test *testing.T) {
	test.Parallel()
	for _, latest := range []string{"0.3.0-rc.1", "0.3.0+build.5", "v0.3.0", "0.3", "0.3.0.1", "0.3.x", "0.+3.0"} {
		world := newFakeWorld(test)
		world.latest = latest
		world.tick()
		if installs := world.installs(); len(installs) != 0 {
			test.Fatalf("with latest %s, the tick installed %v", latest, installs)
		}
		if lines := world.logLines(); len(lines) != 0 {
			test.Fatalf("with latest %s, the tick logged %q, want nothing", latest, lines)
		}
	}
}
