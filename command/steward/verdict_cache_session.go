package main

import (
	"fmt"
	"os"
	"strings"
)

// verdictCacheProgram is the command line of the program the job's whole tree passes travel through: `GOCACHEPROG`
// when it is the runner's verdict-cache program over the shared folder (runnerVerdictCache), and empty otherwise,
// when none travel.
func verdictCacheProgram() string {
	if !runnerVerdictCache() {
		return ""
	}
	return strings.TrimSpace(os.Getenv("GOCACHEPROG"))
}

// verdictCacheSession is one stretch of the job's asks of its verdict-cache program, the program started at the first
// ask and stopped at the stretch's end (stop), so a stretch that asks nothing starts nothing, and held to waits, the
// whole stretch to one deadline. A program that didn't start is said once and asked no more in the stretch.
type verdictCacheSession struct {
	program string
	waits   verdictCacheWaits
	client  *verdictCacheClient
	// unstarted is set once the program failed to start, so no later ask starts it again.
	unstarted bool
}

// started is session's client, started on the first call, or nil when the job has no program or it didn't start,
// which the first failure says through account, which prints a line of the job's account.
func (session *verdictCacheSession) started(account func(line string)) *verdictCacheClient {
	if session.program == "" || session.unstarted {
		return nil
	}
	if session.client == nil {
		client, startError := startVerdictCache(session.program, session.waits)
		if startError != nil {
			session.unstarted = true
			account(fmt.Sprintf("the runner's verdict-cache program didn't start, so no whole tree pass travels: %v",
				startError))
			return nil
		}
		session.client = client
	}
	return session.client
}

// stop stops session's program when it started, saying through account, which prints a line of the job's account,
// what went wrong in stopping it after what, the stretch's work.
func (session *verdictCacheSession) stop(account func(line string), after string) {
	if session.client == nil {
		return
	}
	if stopError := session.client.stop(); stopError != nil {
		account(fmt.Sprintf("the runner's verdict-cache program, stopped after %s: %v", after, stopError))
	}
	session.client = nil
}
