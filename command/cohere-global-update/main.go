// Command cohere-global-update keeps this Mac's global cohere, the one `npm install -g @system-inc/cohere` installed
// under a prefix, on the newest release. A launchd agent runs it every ten minutes:
//
//	cohere-global-update --prefix ~/.nvm/versions/node/v24.14.1
//
// Each run is one tick (global_update.Updater.Tick), which installs the newest release once npm serves all of it and
// no cohere runs, rolls back when it does not read back, and writes what it did to
// ~/Library/Logs/cohere-global-update.log. It exits 0 whatever the tick found, since the log is where a tick reports,
// and 2 when it cannot start: no --prefix, a flag it cannot read, or no home directory.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/system-inc/cohere/internal/global_update"
	"github.com/system-inc/cohere/internal/release/npm_registry"
)

// requestTimeout bounds one read of one registry document, so a stalled connection fails one tick rather than
// holding every tick after it.
const requestTimeout = 30 * time.Second

func main() {
	os.Exit(exitCode(os.Args[1:], os.Stderr))
}

// exitCode runs one tick with the given arguments and returns the code to exit with, writing to standardError what
// kept it from starting.
func exitCode(arguments []string, standardError io.Writer) int {
	flags := flag.NewFlagSet("cohere-global-update", flag.ContinueOnError)
	flags.SetOutput(standardError)
	prefix := flags.String("prefix", "",
		"the npm global prefix cohere is installed under, like ~/.nvm/versions/node/v24.14.1")
	if parseError := flags.Parse(arguments); parseError != nil {
		return 2
	}
	if *prefix == "" || flags.NArg() != 0 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(standardError, "usage: cohere-global-update --prefix <npm global prefix>")
		return 2
	}
	home, homeError := os.UserHomeDir()
	if homeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(standardError, "cohere-global-update:", homeError)
		return 2
	}

	updater := global_update.Updater{
		Prefix:             filepath.Clean(*prefix),
		Home:               home,
		Fetch:              npm_registry.FetchOverHttp(&http.Client{Timeout: requestTimeout}),
		Run:                runCommand,
		ResolveLink:        filepath.EvalSymlinks,
		Now:                time.Now,
		Platform:           runtime.GOOS + "/" + runtime.GOARCH,
		Environment:        os.Environ(),
		ProcessIdentifier:  os.Getpid(),
		TemporaryDirectory: "",
	}
	if tickError := updater.Tick(); tickError != nil {
		// Ignored: the log could not take the tick's line, so stderr, which launchd may keep, is the last place to
		// say it, and the tick itself is done either way.
		fmt.Fprintln(standardError, "cohere-global-update: the log could not be written:", tickError)
	}
	return 0
}

// runCommand runs name in directory with exactly environment, and returns its stdout and stderr together. It sets no
// timeout: ending a command means signaling it, and an `npm install` stopped partway leaves the install broken.
func runCommand(directory string, environment []string, name string, arguments ...string) ([]byte, error) {
	command := exec.Command(name, arguments...)
	command.Dir = directory
	command.Env = environment
	return command.CombinedOutput()
}
