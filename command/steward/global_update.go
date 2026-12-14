package main

import (
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// steward global-update install|uninstall: a launchd agent on Kirk's Mac that keeps the npm global cohere he chose on
// the newest release. install finds the global install his `~/.local/bin/cohere` leads to, builds
// command/cohere-global-update into `~/Library/Application Support/cohere`, outside the package it updates so a broken
// release can't break its updater, writes the agent's plist into `~/Library/LaunchAgents` and loads it, every 10
// minutes running one update tick of that install's prefix. Installing again builds and loads the same agent afresh.
// uninstall boots the agent out and removes its plist, its binary and its state by name, leaving its log. It runs one
// go build, under a token, and otherwise only launchctl, so the verb itself takes none.

// globalUpdateLabel is the agent's launchd label, and its plist's name with `.plist` after it.
const globalUpdateLabel = "inc.system.cohere.global-update"

// globalUpdateProgram is the update tick's program, its source by its path in the repository and the binary's name.
const (
	globalUpdateSource  = "./command/cohere-global-update"
	globalUpdateProgram = "cohere-global-update"
)

// globalUpdateLink is the path below home whose links lead to the global install Kirk chose, and globalUpdatePackage
// the npm global install's launcher below its prefix, which the link must end at.
const globalUpdateLink = ".local/bin/cohere"

var globalUpdatePackage = filepath.Join("lib", "node_modules", "@system-inc", "cohere", "bin", "cohere")

// globalUpdateInterval is how often launchd starts a tick, in seconds, and globalUpdateNiceness how nice it runs, so an
// update yields to whatever a person is doing.
const (
	globalUpdateInterval = 600
	globalUpdateNiceness = 10
)

// globalUpdateNotLoaded are the exit codes launchctl's bootout answers a service that isn't loaded with: 3, `No such
// process`, as it answers a label in the gui domain it doesn't hold, and 113, `Could not find specified service`.
// Either is the state a bootout wants, so neither fails install or uninstall.
var globalUpdateNotLoaded = []int{3, 113}

// globalUpdateInputOutputError is the exit code bootstrap answers while the service a bootout just asked to go is still
// leaving, `Bootstrap failed: 5: Input/output error`, which install retries globalUpdateBootstrapAttempts times,
// globalUpdatePause apart, so a second install loads where the first one's agent was.
const (
	globalUpdateInputOutputError  = 5
	globalUpdateBootstrapAttempts = 5
	globalUpdatePause             = time.Second
)

// globalUpdateHost is everything outside steward that install and uninstall touch, injected so a test runs neither
// launchctl, go build nor anything in the real home.
type globalUpdateHost struct {
	// home is the home directory every path is below.
	home string
	// uid is the user whose gui domain the agent loads into.
	uid int
	// resolveLinks is the path a link leads to through every link on its way.
	resolveLinks func(path string) (string, error)
	// build builds globalUpdateSource into binary.
	build func(binary string) error
	// launchctl runs launchctl with arguments and returns its exit code and what it printed, or an error when it
	// could not run at all.
	launchctl func(arguments ...string) (int, string, error)
	// pause waits between bootstrap's attempts.
	pause func(duration time.Duration)
	// output is where what install and uninstall did is said.
	output *bufio.Writer
}

// globalUpdatePaths are where the agent's files are below a home.
type globalUpdatePaths struct {
	binary string
	plist  string
	log    string
	state  string
}

// globalUpdatePathsIn are the agent's paths below home.
func globalUpdatePathsIn(home string) globalUpdatePaths {
	support := filepath.Join(home, "Library", "Application Support", "cohere")
	return globalUpdatePaths{
		binary: filepath.Join(support, globalUpdateProgram),
		plist:  filepath.Join(home, "Library", "LaunchAgents", globalUpdateLabel+".plist"),
		log:    filepath.Join(home, "Library", "Logs", globalUpdateProgram+".log"),
		state:  filepath.Join(support, "global-update.json"),
	}
}

// globalUpdatePrefix is the npm global prefix of the install home's globalUpdateLink leads to, or an error naming
// where it leads when that is no npm global install of `@system-inc/cohere`, a dev checkout's launcher among them.
func globalUpdatePrefix(host globalUpdateHost) (string, error) {
	link := filepath.Join(host.home, globalUpdateLink)
	resolved, resolveError := host.resolveLinks(link)
	if resolveError != nil {
		return "", fmt.Errorf("reading where %s leads: %w; install the npm release globally first, and link %s to "+
			"its bin/cohere", link, resolveError, link)
	}
	prefix, found := strings.CutSuffix(resolved, string(filepath.Separator)+globalUpdatePackage)
	if !found || prefix == "" {
		return "", fmt.Errorf("%s leads to %s, which is no npm global install of @system-inc/cohere "+
			"(<prefix>/%s); install the npm release globally first, and link %s to its bin/cohere", link, resolved,
			globalUpdatePackage, link)
	}
	return prefix, nil
}

// globalUpdatePlist is the agent's launchd plist: every 10 minutes at low priority, binary run with the prefix, its
// output and errors to log. Every string is escaped, since a home's path may hold any character.
func globalUpdatePlist(binary string, prefix string, log string) string {
	escaped := func(text string) string {
		builder := strings.Builder{}
		// Ignored: a strings.Builder's write never fails.
		_ = xml.EscapeText(&builder, []byte(text))
		return builder.String()
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>` + escaped(globalUpdateLabel) + `</string>
    <key>ProgramArguments</key>
    <array>
        <string>` + escaped(binary) + `</string>
        <string>--prefix</string>
        <string>` + escaped(prefix) + `</string>
    </array>
    <key>StartInterval</key>
    <integer>` + fmt.Sprint(globalUpdateInterval) + `</integer>
    <key>RunAtLoad</key>
    <true/>
    <key>ProcessType</key>
    <string>Background</string>
    <key>LowPriorityIO</key>
    <true/>
    <key>Nice</key>
    <integer>` + fmt.Sprint(globalUpdateNiceness) + `</integer>
    <key>StandardOutPath</key>
    <string>` + escaped(log) + `</string>
    <key>StandardErrorPath</key>
    <string>` + escaped(log) + `</string>
</dict>
</plist>
`
}

// globalUpdateDomain is the gui domain of the host's user, which a launch agent loads into.
func globalUpdateDomain(host globalUpdateHost) string {
	return fmt.Sprintf("gui/%d", host.uid)
}

// globalUpdateBootout boots the agent out of the host's gui domain, and returns whether it was loaded: a bootout
// answered as not loaded is no failure, and any other is.
func globalUpdateBootout(host globalUpdateHost) (bool, error) {
	service := globalUpdateDomain(host) + "/" + globalUpdateLabel
	code, said, runError := host.launchctl("bootout", service)
	if runError != nil {
		return false, fmt.Errorf("running launchctl bootout %s: %w", service, runError)
	}
	if code == 0 {
		return true, nil
	}
	if slices.Contains(globalUpdateNotLoaded, code) {
		return false, nil
	}
	return false, fmt.Errorf("launchctl bootout %s exited %d: %s", service, code, strings.TrimSpace(said))
}

// globalUpdateInstall installs the agent on host and says what it did: the prefix it keeps up to date, the binary it
// built, the plist it wrote, and that it is loaded. Run again, it leaves the same files and one loaded agent.
func globalUpdateInstall(host globalUpdateHost) error {
	prefix, prefixError := globalUpdatePrefix(host)
	if prefixError != nil {
		return prefixError
	}
	paths := globalUpdatePathsIn(host.home)
	for _, directory := range []string{filepath.Dir(paths.binary), filepath.Dir(paths.plist), filepath.Dir(paths.log)} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			return makeError
		}
	}
	if buildError := host.build(paths.binary); buildError != nil {
		return fmt.Errorf("building %s: %w", paths.binary, buildError)
	}
	plist := globalUpdatePlist(paths.binary, prefix, paths.log)
	if writeError := os.WriteFile(paths.plist, []byte(plist), 0o644); writeError != nil {
		return writeError
	}
	if _, bootoutError := globalUpdateBootout(host); bootoutError != nil {
		return bootoutError
	}
	domain := globalUpdateDomain(host)
	for attempt := 1; ; attempt++ {
		code, said, runError := host.launchctl("bootstrap", domain, paths.plist)
		if runError != nil {
			return fmt.Errorf("running launchctl bootstrap %s %s: %w", domain, paths.plist, runError)
		}
		if code == 0 {
			break
		}
		if code != globalUpdateInputOutputError || attempt == globalUpdateBootstrapAttempts {
			return fmt.Errorf("launchctl bootstrap %s %s exited %d: %s", domain, paths.plist, code,
				strings.TrimSpace(said))
		}
		host.pause(globalUpdatePause)
	}
	fmt.Fprintf(host.output, "global-update: keeping the npm global cohere at %s on the newest release\n", prefix)
	fmt.Fprintf(host.output, "global-update: built %s\n", paths.binary)
	fmt.Fprintf(host.output, "global-update: wrote %s\n", paths.plist)
	fmt.Fprintf(host.output, "global-update: loaded %s into %s: it runs every %d minutes, logging to %s\n",
		globalUpdateLabel, domain, globalUpdateInterval/60, paths.log)
	return nil
}

// globalUpdateUninstall boots the agent out of host and removes its plist, its binary and its state, and says what it
// removed, or that nothing was installed. Its log stays, the record of what it did.
func globalUpdateUninstall(host globalUpdateHost) error {
	loaded, bootoutError := globalUpdateBootout(host)
	if bootoutError != nil {
		return bootoutError
	}
	if loaded {
		fmt.Fprintf(host.output, "global-update: booted %s out of %s\n", globalUpdateLabel, globalUpdateDomain(host))
	}
	paths := globalUpdatePathsIn(host.home)
	removed := false
	for _, path := range []string{paths.plist, paths.binary, paths.state} {
		removeError := os.Remove(path)
		if errors.Is(removeError, os.ErrNotExist) {
			continue
		}
		if removeError != nil {
			return removeError
		}
		removed = true
		fmt.Fprintf(host.output, "global-update: removed %s\n", path)
	}
	if !loaded && !removed {
		fmt.Fprintln(host.output, "global-update: nothing was installed")
		return nil
	}
	fmt.Fprintf(host.output, "global-update: kept the log, %s\n", paths.log)
	return nil
}

// buildGlobalUpdateProgram builds globalUpdateSource into binary from the working directory, the module's root, under
// a token as every go command steward runs is. The build carries no VCS stamp, since a worktree whose TypeScript is
// a link to another checkout's refuses git status (gateEnvironment).
func buildGlobalUpdateProgram(binary string) error {
	code := withToken("global-update", "global-update's build of "+globalUpdateProgram, func(environment []string) int {
		building := exec.Command("go", goShareArguments(environment,
			[]string{"build", "-o", binary, globalUpdateSource})...)
		building.Env = gateEnvironment(environment)
		building.Stdout, building.Stderr = streams.Errors, streams.Errors
		if buildError := building.Run(); buildError != nil {
			return exitCodeOf(buildError)
		}
		return 0
	})
	if code != 0 {
		return fmt.Errorf("go build %s exited %d", globalUpdateSource, code)
	}
	return nil
}

// runLaunchctl runs the system's launchctl with arguments, its exit code and what it printed the answer.
func runLaunchctl(arguments ...string) (int, string, error) {
	said, runError := exec.Command("/bin/launchctl", arguments...).CombinedOutput()
	var exited *exec.ExitError
	if errors.As(runError, &exited) {
		return exited.ExitCode(), string(said), nil
	}
	return 0, string(said), runError
}

// globalUpdateVerb runs `steward global-update install` or `uninstall` on this machine and returns its exit code: 0
// once it did, 1 when it refused, and 2 for a command line it refuses.
func globalUpdateVerb(arguments []string) int {
	if len(arguments) != 1 || (arguments[0] != "install" && arguments[0] != "uninstall") {
		return usage()
	}
	home, homeError := os.UserHomeDir()
	if homeError != nil {
		fmt.Fprintf(streams.Errors, "steward: global-update %s: %v\n", arguments[0], homeError)
		return 1
	}
	host := globalUpdateHost{
		home:         home,
		uid:          os.Getuid(),
		resolveLinks: filepath.EvalSymlinks,
		build:        buildGlobalUpdateProgram,
		launchctl:    runLaunchctl,
		pause:        time.Sleep,
		output:       streams.Output,
	}
	act := globalUpdateInstall
	if arguments[0] == "uninstall" {
		act = globalUpdateUninstall
	}
	if actError := act(host); actError != nil {
		fmt.Fprintf(streams.Errors, "steward: global-update %s refused: %v\n", arguments[0], actError)
		return 1
	}
	return 0
}
