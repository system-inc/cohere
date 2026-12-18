package main

import (
	"os"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// steppedToken is a token taken for work that runs several go commands one after another, held from
// takeSteppedToken until release, so work that spans steps of its own, steward verify's checks and tests, holds one
// token across them. Work its runner gave the whole box holds one from takeWholeBox, which takes no token at all.
type steppedToken struct {
	// run is the token's run, nil for a run inside a parent's share, which takes no token of its own and steps none,
	// and for work given the whole box.
	run *tokenRun
	// whole is the width of work given the whole box (takeWholeBox), every token's worth of the pool, nil otherwise.
	whole *poolShape
	// released is whether release has run, so a second release, on a way out that can't tell, does nothing.
	released bool
}

// share is the environment a command of the work runs in: the run's share rebalanced with the pool as it is now
// (tokenRun.step), the whole box's width for work given the whole box, or the process's own inside a parent's share.
// name names the command in what it says.
func (token *steppedToken) share(name string) []string {
	if token.whole != nil {
		return budgetEnvironment(os.Environ(), *token.whole)
	}
	if token.run == nil {
		return os.Environ()
	}
	return token.run.step(name)
}

// ownShare is the environment of a command the work runs before it borrows anything, a listing of its packages: the
// share of its own token, the whole box's for work given it, or the process's own inside a parent's share.
func (token *steppedToken) ownShare() []string {
	switch {
	case token.whole != nil:
		return budgetEnvironment(os.Environ(), *token.whole)
	case token.run == nil:
		return os.Environ()
	}
	return budgetEnvironment(os.Environ(), token.run.shape)
}

// release gives back what the run borrowed and its token, records the run as ending with code (run_record.go), then
// looks at the cache, the token being free (cache.go). Inside a parent's share, and for work given the whole box,
// which took no token, it gives back nothing, records nothing and looks at no cache, and a second release does
// nothing, so the run is recorded once, with the code of the release that gave the token back.
func (token *steppedToken) release(code int) {
	if token.released {
		return
	}
	token.released = true
	if token.run == nil {
		return
	}
	token.run.giveBack()
	token.run.held.release()
	recordRun(token.run.directory, token.run.record(code), streams.Errors)
	// The run is over and its token free, so this is when the cache is looked at (cache.go).
	startCacheTrim(token.run.directory)
}
