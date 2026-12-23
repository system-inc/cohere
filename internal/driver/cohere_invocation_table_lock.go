package driver

import "time"

// readTable holds directory's lock shared while the run reads its table, and returns the release. A lock not had in
// time is read without, as tableWriterWait says.
func (invocation *cohereInvocation) readTable(directory string) func() {
	release, isHeld := invocation.tableWaits.take(directory, tableWriterWait, holdTableReadLock)
	if !isHeld {
		invocation.tableWaits.giveUp()
	}
	return release
}

// writeTable holds directory's lock while the run writes there, and returns the release and whether it is held. A run
// that doesn't hold it must write nothing. It is for a run that has answered, since it may wait all of tableWriterWait.
func (invocation *cohereInvocation) writeTable(directory string) (func(), bool) {
	return invocation.writeTableWithin(directory, tableWriterWait, holdTableLock)
}

// writeTableBeforeAnswer is writeTable for a run whose caller still waits for it, which waits tableAnswerWait at most.
func (invocation *cohereInvocation) writeTableBeforeAnswer(directory string) (func(), bool) {
	return invocation.writeTableWithin(directory, tableAnswerWait, holdTableLock)
}

// writeTableWithin is writeTable waiting no longer than longest, with hold taking the lock.
func (invocation *cohereInvocation) writeTableWithin(
	directory string,
	longest time.Duration,
	hold takeTableLock,
) (func(), bool) {
	release, isHeld := invocation.tableWaits.take(directory, longest, hold)
	if !isHeld {
		invocation.tableWaits.giveUp()
	}
	return release, isHeld
}
