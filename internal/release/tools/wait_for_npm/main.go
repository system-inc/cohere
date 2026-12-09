// Command wait_for_npm waits until registry.npmjs.org serves every named package at a version, and exits 0 then.
//
//	go run ./internal/release/tools/wait_for_npm --version 0.2.931 @system-inc/cohere-darwin-arm64 ...
//
// It exits 1 when the bound passes with a package unserved, naming each one and why, and 2 when it is called with
// no version, no package or a flag it cannot read, so a mistyped call never reads as a registry that lags.
//
//	go run ./internal/release/tools/wait_for_npm --version 0.2.931 --held @system-inc/cohere-darwin-arm64
//
// With --held it waits for nothing and answers for the one package named whether npm already holds it at the version
// (npm_registry.Held): exit 0 when it does, 3 when it does not, and 1 when the registry's answer says neither. The
// publish job asks it before each `npm publish`, so a run of the job again skips what an earlier attempt published.
// The answer is in the exit code alone, so a caller tells held from not held from a failure without reading text.
//
// release.yml's publish job runs it between publishing the six platform packages and publishing @system-inc/cohere,
// which depends on them: npm serves a publish minutes after accepting it, and unevenly, so an install in between
// resolved 0.2.931's dispatcher with no darwin-arm64 binary. The wait is the npm_registry package's, whose tests run it
// against a fake registry on a fake clock; this is the one place it reads the real registry.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/release/npm_registry"
)

// requestTimeout bounds one read of one document, so a stalled connection is one failed poll rather than a wait that
// never reaches its bound.
const requestTimeout = 30 * time.Second

// notHeldExitCode is --held's exit code for a package npm does not hold at the version, apart from 1 and 2, so a
// failure to read the registry or a mistyped call never reads as a package still to publish.
const notHeldExitCode = 3

func main() {
	flags := flag.NewFlagSet("wait_for_npm", flag.ContinueOnError)
	version := flags.String("version", "", "the version every package must be served at, like 0.2.931")
	interval := flags.Duration("interval", 15*time.Second, "the time between polls")
	bound := flags.Duration("bound", 30*time.Minute, "how long to wait before failing")
	held := flags.Bool("held", false, "answer at once whether npm already holds the one package at the version")
	if parseError := flags.Parse(os.Args[1:]); parseError != nil {
		os.Exit(2)
	}
	if *version == "" || flags.NArg() == 0 || (*held && flags.NArg() != 1) {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "usage: wait_for_npm --version <version> [--interval 15s] [--bound 30m] <package>...\n"+
			"       wait_for_npm --version <version> --held <package>")
		os.Exit(2)
	}
	fetch := npm_registry.FetchOverHttp(&http.Client{Timeout: requestTimeout})

	if *held {
		holds, heldError := npm_registry.Held(*version, flags.Arg(0), fetch)
		if heldError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintln(os.Stderr, "wait_for_npm:", heldError)
			os.Exit(1)
		}
		if !holds {
			os.Exit(notHeldExitCode)
		}
		return
	}

	started := time.Now()
	waitError := npm_registry.WaitUntilServed(*version, flags.Args(), npm_registry.Poll{
		Fetch:    fetch,
		Now:      time.Now,
		Sleep:    time.Sleep,
		Interval: *interval,
		Bound:    *bound,
		Waiting: func(unserved []npm_registry.Unserved) {
			names := make([]string, 0, len(unserved))
			for _, each := range unserved {
				names = append(names, each.Package+" ("+each.Reason+")")
			}
			// Ignored: a progress line that fails to print changes nothing about the wait.
			fmt.Printf("wait_for_npm: after %s, still unserved at %s: %s\n",
				time.Since(started).Round(time.Second), *version, strings.Join(names, ", "))
		},
	})
	if waitError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "wait_for_npm:", waitError)
		os.Exit(1)
	}
	// Ignored: the exit code is the verdict, and this line only reports it.
	fmt.Printf(
		"wait_for_npm: %s serves all %d packages at %s, after %s\n",
		npm_registry.Registry,
		flags.NArg(),
		*version,
		time.Since(started).Round(time.Second),
	)
}
