// Package global_update keeps a Mac's global cohere, the one `npm install -g @system-inc/cohere` installed, on the
// newest release. A launchd agent runs one Tick every ten minutes; each tick installs the newest release only once npm
// serves the dispatcher and every platform package at it, only while no cohere runs, and rolls back to the version
// before when the new one does not read back.
//
// npm serves one release's packages minutes apart, and an install in that gap once left a dispatcher with no binary
// for its platform for six minutes, so a version is installed only when all seven packages are served. The updater
// follows the install its owner chose, read again on every tick: a link at ~/.local/bin/cohere that leads into the
// prefix's own package, and nothing it saved before.
package global_update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/release/npm_registry"
	release "github.com/system-inc/cohere/internal/release/packaging"
)

// Updater is one Mac's global cohere and everything outside the updater it reaches, each handed in so a test answers
// from a fake registry, fake commands and a home of its own.
type Updater struct {
	// Prefix is the npm global prefix the agent was installed for, like ~/.nvm/versions/node/v24.14.1, whose bin
	// holds the node, npm and cohere the updater runs.
	Prefix string
	// Home is the home directory the link, the log and the state file are found under.
	Home string
	// Fetch reads one document from the registry.
	Fetch npm_registry.Fetch
	// Run runs a command in directory with exactly environment, and returns what it wrote to stdout and stderr, and
	// an error when it did not start or exited other than 0.
	Run func(directory string, environment []string, name string, arguments ...string) (output []byte, exitError error)
	// ResolveLink follows every link in a path to the path it lands on.
	ResolveLink func(path string) (string, error)
	// Now reads the clock each log line is stamped with.
	Now func() time.Time
	// Platform is the machine's Go platform, like darwin/arm64, which an installed cohere's `--version` must name.
	Platform string
	// Environment is the updater's own environment, which every command it runs starts from.
	Environment []string
	// ProcessIdentifier is the updater's own process, which the look for a running cohere passes over, since the
	// updater's own path can sit under the packages it installs.
	ProcessIdentifier int
	// TemporaryDirectory is where a comment's text is written for ahra to read, or "" for the system's.
	TemporaryDirectory string
}

// commentTask is the task a failed update comments on, and ownerMention the name that opens a comment that must wake
// the release's owner. A comment wakes the name it opens with, so only a rollback that did not read back opens with it.
const (
	commentTask  = "eyax6ez"
	ownerMention = "@system_cohere_release"
)

// excerptLength is the most of a command's words a log line or a comment quotes, so one npm failure's pages of output
// stay one readable line.
const excerptLength = 400

// Tick looks once for a newer release and installs it when it is safe to, writing one line to the log for each
// outcome but a tick that finds nothing newer, which writes nothing. Its error is only a log line it could not write;
// every other failure is that line.
func (updater Updater) Tick() error {
	line := updater.tick()
	if line == "" {
		return nil
	}
	return updater.log(line)
}

// tick is one tick's steps in order, returning the line it logs, or "" when there is nothing to say.
func (updater Updater) tick() string {
	if skipped := updater.chosenInstallSkipped(); skipped != "" {
		return "skipped: " + skipped
	}

	installedVersion, installedError := updater.installedVersion()
	if installedError != nil {
		return "failed: " + installedError.Error()
	}

	newestVersion, newestError := updater.newestVersion()
	if newestError != nil {
		return "failed: " + newestError.Error()
	}
	// Only a plain release above the installed one is installed: a prerelease tag, or a `latest` moved back to an
	// older version, is never followed.
	newest, newestParsed := parseVersion(newestVersion)
	installed, installedParsed := parseVersion(installedVersion)
	if !installedParsed {
		return fmt.Sprintf("failed: the installed cohere is %s, which is no major.minor.patch to compare with %s",
			installedVersion, newestVersion)
	}
	if !newestParsed || !newest.above(installed) {
		return ""
	}

	kept, stateError := updater.readState()
	if stateError != nil {
		return "failed: " + stateError.Error()
	}
	if kept.holdsFailed(newestVersion) {
		return ""
	}

	if unserved := updater.unserved(newestVersion); unserved != "" {
		return "waited: " + newestVersion + " not served yet: " + unserved
	}

	running, runningError := updater.runningCohere()
	if runningError != nil {
		return "failed: " + runningError.Error()
	}
	if running != 0 {
		return "waited: cohere running (pid " + strconv.Itoa(running) + ")"
	}

	installWords, readsBack := updater.installAndReadBack(newestVersion)
	if readsBack {
		return "installed " + newestVersion + " (was " + installedVersion + ")"
	}
	return updater.rollBack(newestVersion, installedVersion, installWords, kept)
}

// chosenInstallSkipped says why this tick leaves the install alone when ~/.local/bin/cohere does not lead into the
// prefix's own package, as when its owner moved to another Node or pointed it at a build of their own, and returns ""
// when it does.
func (updater Updater) chosenInstallSkipped() string {
	linkPath := filepath.Join(updater.Home, ".local", "bin", "cohere")
	linked, linkError := updater.ResolveLink(linkPath)
	if linkError != nil {
		return fmt.Sprintf("%s does not resolve (%v), so there is no install to follow under %s", linkPath, linkError,
			updater.Prefix)
	}
	// The package's directory is resolved too, so a prefix reached through a link of its own still contains the
	// path the cohere link lands on.
	packageDirectory, packageError := updater.ResolveLink(updater.packageDirectory())
	if packageError != nil {
		return fmt.Sprintf("%s points to %s, and %s holds no cohere (%v)", linkPath, linked, updater.Prefix,
			packageError)
	}
	if !strings.HasPrefix(filepath.Clean(linked), filepath.Clean(packageDirectory)+string(filepath.Separator)) {
		return fmt.Sprintf("%s points to %s, outside the install under %s", linkPath, linked, updater.Prefix)
	}
	return ""
}

// packageDirectory is the dispatcher package's directory under the prefix.
func (updater Updater) packageDirectory() string {
	return filepath.Join(updater.Prefix, "lib", "node_modules", filepath.FromSlash(release.DispatcherPackageName))
}

// commandEnvironment is the environment npm, cohere and ahra run in: the updater's own, with the prefix's bin first
// on `PATH`, since each is a node script and launchd's `PATH` holds no node, and the update check off, so reading a
// version never asks the registry.
func (updater Updater) commandEnvironment() []string {
	environment := release.WithoutVariable(
		release.WithoutVariable(updater.Environment, "PATH"),
		"COHERE_NO_UPDATE_CHECK",
	)
	return append(environment,
		"PATH="+filepath.Join(updater.Prefix, "bin")+":/usr/bin:/bin",
		"COHERE_NO_UPDATE_CHECK=1",
	)
}

// runCohereVersion runs the prefix's `cohere --version`, from the root so no project's own cohere answers instead.
func (updater Updater) runCohereVersion() ([]byte, error) {
	return updater.Run("/", updater.commandEnvironment(), filepath.Join(updater.Prefix, "bin", "cohere"), "--version")
}

// installedVersion is the version the prefix's cohere says it is, the first line of its `--version`.
func (updater Updater) installedVersion() (string, error) {
	output, runError := updater.runCohereVersion()
	if runError != nil {
		return "", fmt.Errorf("the installed cohere's version could not be read: %w: %s", runError, excerpt(output))
	}
	firstLine, _, _ := strings.Cut(string(output), "\n")
	version, isVersion := strings.CutPrefix(strings.TrimSpace(firstLine), "cohere ")
	if !isVersion || version == "" {
		return "", fmt.Errorf("the installed cohere's version could not be read: its first line is %q", firstLine)
	}
	return version, nil
}

// newestVersion is the dispatcher's `latest` tag in its full document.
func (updater Updater) newestVersion() (string, error) {
	status, body, fetchError := updater.Fetch(
		npm_registry.DocumentUrl(release.DispatcherPackageName),
		npm_registry.FullDocumentAccept,
	)
	if fetchError != nil {
		return "", fmt.Errorf("the newest release could not be read: %w", fetchError)
	}
	if status != 200 {
		return "", fmt.Errorf("the newest release could not be read: the registry answered HTTP %d", status)
	}
	var document struct {
		DistributionTags struct {
			Latest string `json:"latest"`
		} `json:"dist-tags"`
	}
	if unmarshalError := json.Unmarshal(body, &document); unmarshalError != nil {
		return "", fmt.Errorf("the newest release could not be read: %w", unmarshalError)
	}
	if document.DistributionTags.Latest == "" {
		return "", fmt.Errorf("the newest release could not be read: %s has no latest tag",
			release.DispatcherPackageName)
	}
	return document.DistributionTags.Latest, nil
}

// unserved names every package npm does not serve at version yet and why, read once and not waited for, or returns
// "" when it serves all seven.
func (updater Updater) unserved(version string) string {
	packageNames := []string{release.DispatcherPackageName}
	for _, target := range release.Targets {
		packageNames = append(packageNames, target.PackageName())
	}
	waitError := npm_registry.WaitUntilServed(version, packageNames, npm_registry.Poll{
		Fetch: updater.Fetch,
		Now:   updater.Now,
		// A bound of zero polls once and never sleeps; the next tick is the next poll.
		Sleep:    func(time.Duration) { /* A bound of zero never sleeps. */ },
		Interval: time.Second,
		Bound:    0,
	})
	if waitError == nil {
		return ""
	}
	notServedError, isNotServed := waitError.(*npm_registry.NotServedError)
	if !isNotServed {
		return waitError.Error()
	}
	reasons := make([]string, 0, len(notServedError.Unserved))
	for _, unserved := range notServedError.Unserved {
		reasons = append(reasons, unserved.Package+" ("+unserved.Reason+")")
	}
	return strings.Join(reasons, ", ")
}

// runningCohere is the process of a cohere running from the prefix, any process but the updater's own whose
// arguments hold a path under the prefix's @system-inc packages, or 0 when none runs. The launcher runs under node
// with its path in its arguments, and the binary it starts sits under the same directory. It only reads: an install
// waits for a running cohere rather than stopping it.
func (updater Updater) runningCohere() (int, error) {
	output, runError := updater.Run("/", updater.Environment, "/bin/ps", "-axww", "-o", "pid=,args=")
	if runError != nil {
		return 0, fmt.Errorf("the running processes could not be listed, so none is known not to be cohere: %w",
			runError)
	}
	scopeDirectory := filepath.Join(updater.Prefix, "lib", "node_modules", release.PackageScope) +
		string(filepath.Separator)
	for line := range strings.Lines(string(output)) {
		processIdentifierText, arguments, _ := strings.Cut(strings.TrimSpace(line), " ")
		processIdentifier, parseError := strconv.Atoi(processIdentifierText)
		if parseError != nil || processIdentifier == updater.ProcessIdentifier {
			continue
		}
		if strings.Contains(arguments, scopeDirectory) {
			return processIdentifier, nil
		}
	}
	return 0, nil
}

// installAndReadBack installs version with the prefix's npm and reads it back, returning whether it reads back and,
// when it does not, the words that say why.
func (updater Updater) installAndReadBack(version string) (string, bool) {
	output, installError := updater.Run("/", updater.commandEnvironment(), filepath.Join(updater.Prefix, "bin", "npm"),
		"install", "-g", release.DispatcherPackageName+"@"+version, "--prefer-online", "--no-audit", "--no-fund")
	if installError != nil {
		return fmt.Sprintf("npm install failed (%v): %s", installError, excerpt(output)), false
	}
	return updater.readBack(version)
}

// readBack reads the prefix's cohere back after an install: it must exit 0, open with `cohere <version>`, and name
// this machine's platform, the one a dispatcher with no binary for it could not. It returns the words that say why
// it does not, or "" when it does.
func (updater Updater) readBack(version string) (string, bool) {
	output, runError := updater.runCohereVersion()
	if runError != nil {
		return fmt.Sprintf("cohere --version failed (%v): %s", runError, excerpt(output)), false
	}
	firstLine, _, _ := strings.Cut(string(output), "\n")
	if strings.TrimSpace(firstLine) != "cohere "+version {
		return fmt.Sprintf("cohere --version did not open with cohere %s: %s", version, excerpt(output)), false
	}
	// The platform line pads its value to line up with the lines below it, so it is matched by its words.
	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "platform:" && fields[1] == updater.Platform {
			return "", true
		}
	}
	return fmt.Sprintf("cohere --version did not name platform %s: %s", updater.Platform, excerpt(output)), false
}

// rollBack installs previous again after version failed to install or read back, records version as failed so no
// tick tries it again, and leaves a comment on the release's task, one that wakes its owner when previous does not
// read back either. It returns the tick's log line.
func (updater Updater) rollBack(version string, previous string, installWords string, kept state) string {
	rollbackWords, rolledBack := updater.installAndReadBack(previous)

	var line string
	var comment string
	if rolledBack {
		line = fmt.Sprintf("failed: %s did not install or read back (%s), rolled back to %s", version, installWords,
			previous)
		comment = fmt.Sprintf("cohere-global-update: %s did not install or read back on this Mac, so it rolled "+
			"back to %s, which reads back, and will not try %s again. What %s said: %s", version, previous, version,
			version, installWords)
	} else {
		line = fmt.Sprintf(
			"failed: %s did not install or read back (%s), and the rollback to %s did not read back (%s)",
			version, installWords, previous, rollbackWords)
		comment = fmt.Sprintf("%s cohere-global-update: %s did not install or read back on this Mac, and the rollback "+
			"to %s did not read back either, so this Mac's global cohere may not run. What %s said: %s. What the "+
			"rollback to %s said: %s", ownerMention, version, previous, version, installWords, previous, rollbackWords)
	}

	kept.Failed = append(kept.Failed, version)
	if writeError := updater.writeState(kept); writeError != nil {
		line += "; " + writeError.Error()
	}
	return line + "; " + updater.comment(comment)
}

// comment leaves text on the release's task through ahra, and says how it went, for the log line. A comment that
// cannot be left never stops the tick.
func (updater Updater) comment(text string) string {
	ahraDirectory := filepath.Join(updater.Home, "Projects", "ahra")
	ahraPath := filepath.Join(ahraDirectory, "node_modules", ".bin", "ahra")
	if _, statError := os.Stat(ahraPath); statError != nil {
		return "no comment was left: ahra is not at " + ahraPath
	}
	textFile, createError := os.CreateTemp(updater.TemporaryDirectory, "cohere-global-update-comment-*.txt")
	if createError != nil {
		return "no comment was left: " + createError.Error()
	}
	// Ignored: the file is only the comment's text, and one left behind in the temporary directory harms nothing.
	defer os.Remove(textFile.Name())
	_, writeError := textFile.WriteString(text)
	closeError := textFile.Close()
	if writeError != nil || closeError != nil {
		return fmt.Sprintf("no comment was left: the comment's text could not be written: %v",
			errors.Join(writeError, closeError))
	}
	output, runError := updater.Run(ahraDirectory, updater.commandEnvironment(), ahraPath,
		"tasks", "comment", commentTask, "--role", "Agent", "--text-file", textFile.Name())
	if runError != nil {
		return fmt.Sprintf("no comment was left: ahra failed (%v): %s", runError, excerpt(output))
	}
	return "commented on " + commentTask
}

// log appends line to the log, stamped with the time.
func (updater Updater) log(line string) error {
	logPath := filepath.Join(updater.Home, "Library", "Logs", "cohere-global-update.log")
	if makeError := os.MkdirAll(filepath.Dir(logPath), 0o755); makeError != nil {
		return makeError
	}
	logFile, openError := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if openError != nil {
		return openError
	}
	_, writeError := logFile.WriteString(updater.Now().UTC().Format(time.RFC3339) + " " + line + "\n")
	closeError := logFile.Close()
	if writeError != nil {
		return writeError
	}
	return closeError
}

// excerpt is a command's words on one line, cut to excerptLength, so they fit in a log line and a comment.
func excerpt(output []byte) string {
	words := strings.Join(strings.Fields(string(output)), " ")
	if len(words) > excerptLength {
		// The cut can fall inside a character, whose dangling bytes are dropped rather than quoted broken.
		return strings.ToValidUTF8(words[:excerptLength], "") + "..."
	}
	return words
}
