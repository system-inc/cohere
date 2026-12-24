package driver

import (
	"errors"
	"time"
)

// The table's lock, which keeps back-to-back runs in order once a run can answer its caller before it has
// written the cache table (sendVerdict).
//
// A caller may run cohere's fix step and then its check, one straight after the other. With an early return the
// second starts while the first is still recording, so it could read the table before the first one's
// rename lands, and whichever rename came last would win, dropping what the other recorded. Neither is
// ever corruption, since every entry carries its own proof, only a miss; but a miss on exactly the run
// that follows is the case a cache exists for (#zqsdzbq, build's review of 4a0fdbc).
//
// So a run that will write after answering takes the lock before its verdict and keeps it until its table is in
// place, and every run that reads the table holds it shared while it reads, waiting briefly for a writer first. A
// lone run finds no holder and pays an open and a lock, a few microseconds. When somebody holds it for longer than a
// read takes (tableAnswerWait), the run answers without it and waits after (answerHoldingTable).
//
// A run that can't have the lock never writes: the table stays as the holder leaves it, and the next run does a little
// more work. A run stopped or stuck partway through its write can hold the lock for as long as it lives (#yxryg7y).
//
// The table is a file per section (program.ReadCacheTable), so a write is several renames and a read
// several files. The lock is what makes them whole against each other: a reader holding it shared never sees
// one writer's run beside another's findings, since no writer renames anything while it is held
// (#45ekc65).

// tableWriterWait bounds how long a run waits for other runs to let go of its cache directories' locks, every time it
// takes one added up (tableWaits). Past it the run reads without the lock, where the worst outcome is a miss, never a
// stale hit, and writes nothing, so runs stuck for any reason cost the next at most this much.
const tableWriterWait = 2 * time.Second

// tableAnswerWait is how much of that a run may spend on one write while its caller waits for the answer. A run reading
// the table is done in a few hundredths of a second, and waiting that out keeps this run's write ahead of the one its
// caller starts next. A run that is stuck isn't worth the caller's time.
const tableAnswerWait = 100 * time.Millisecond

// tableHeld says that another run held a cache directory's lock for as long as this one waits (tableWriterWait).
const tableHeld = "another cohere held the cache for as long as this run waits"

// errorTableHeld is why a run left something of the cache unwritten.
var errorTableHeld = errors.New(tableHeld)

// answerHoldingTable gives the caller its answer (sendVerdict) and returns with directory's lock held for a write, or
// without it when another run holds on to it. A lock had within tableAnswerWait is taken before the answer, so a run
// the caller starts next waits for this write rather than reading around it. Any longer wait comes after, when nobody
// is waiting for this run. hold takes the lock: holdTableLock, or a test's own that sees when it is asked.
//
// Mutates: invocation the caller is answered, once
func answerHoldingTable(
	invocation *cohereInvocation,
	directory string,
	exitCode int,
	hold takeTableLock,
) (func(), bool) {
	release, isHeld := invocation.tableWaits.take(directory, tableAnswerWait, hold)
	sendVerdict(invocation, invocation.streams.finish(ignoreVerdict(invocation, exitCode)))
	if isHeld {
		return release, true
	}
	return invocation.writeTableWithin(directory, tableWriterWait, hold)
}
