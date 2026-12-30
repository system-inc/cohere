package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// readingWorker is one worker's part in a walk's reads.
type readingWorker struct {
	reading *fileReading
	worker  int
	timings *Timings
	// allowance is what a reader may ask of this worker's checker about each file.
	allowance questionAllowance
}

// await returns once every file of reads is read. typeChecker is the one this worker is walking on, whose lock the
// walk holds, so this worker's share is read through it without taking the lock again.
func (part *readingWorker) await(reads *rule.FileReads, ruleName string, typeChecker *checker.Checker) {
	reading := part.reading
	reading.mutex.Lock()
	defer reading.mutex.Unlock()
	reading.ask(reads, ruleName)
	for !reads.Ended() {
		if asked, files := reading.take(part.worker); asked != nil {
			reading.mutex.Unlock()
			part.read(asked, files, typeChecker)
			reading.mutex.Lock()
			continue
		}
		reading.changed.Wait()
	}
}

// awaitUnheld is await for a worker that holds no checker, one asking about a file it may yet replay
// (fileDispatcher.askBeforeWalk). It reads its share as it does between files, taking its checker for each read and
// letting go of it after. It has made its first pass and still counts as walking, so all that ends await ends this.
func (part *readingWorker) awaitUnheld(reads *rule.FileReads, ruleName string) {
	reading := part.reading
	reading.mutex.Lock()
	defer reading.mutex.Unlock()
	reading.ask(reads, ruleName)
	for !reads.Ended() {
		if !part.serveLocked() {
			reading.changed.Wait()
		}
	}
}

// serve reads this worker's share of every unfinished ask. The walk calls it between files, holding no checker.
func (part *readingWorker) serve() {
	if part.reading.asking.Load() == 0 || part.reading.homeFiles[part.worker] == nil {
		return
	}
	part.reading.mutex.Lock()
	defer part.reading.mutex.Unlock()
	part.serveLocked()
}

// finish is this worker out of files: it reads its share of whatever is asked until no worker is walking.
func (part *readingWorker) finish() {
	reading := part.reading
	reading.mutex.Lock()
	defer reading.mutex.Unlock()
	reading.walking--
	if reading.walking == 0 {
		reading.changed.Broadcast()
		return
	}
	for reading.walking > 0 {
		if reading.homeFiles[part.worker] == nil || !part.serveLocked() {
			reading.changed.Wait()
		}
	}
}

// serveLocked reads what is asked of this worker, with the mutex held around each read and never during one, and
// reports whether there was any.
func (part *readingWorker) serveLocked() bool {
	reading := part.reading
	served := false
	for asked, files := reading.take(part.worker); asked != nil; asked, files = reading.take(part.worker) {
		served = true
		reading.mutex.Unlock()
		typeChecker, release := reading.graph.CheckerForFile(reading.callerContext, reading.homeFiles[part.worker])
		part.read(asked, files, typeChecker)
		release()
		reading.mutex.Lock()
	}
	return served
}

// read reads files through typeChecker, billed to the rule that asked, and finishes the ask when they were its last.
//
// Mutates: asked keeps this worker's reader, and has the files counted as read
func (part *readingWorker) read(asked *askedRead, files []*ast.SourceFile, typeChecker *checker.Checker) {
	reading := part.reading
	var failure any
	func() {
		defer func() {
			if panicked := recover(); panicked != nil {
				failure = panicked
			}
		}()
		part.timings.workerMeter().reads(part.timings.forRule(asked.ruleName), func() {
			// A worker's reader is its own, so it is made and kept without the lock.
			if asked.readers[part.worker] == nil {
				asked.readers[part.worker] = asked.reads.NewReader(typeChecker)
			}
			for _, sourceFile := range files {
				if reading.first.before(typeChecker, sourceFile) {
					failure = rule.ErrorTypesRanOut
					return
				}
				part.allowance.startFile(reading.graph, typeChecker, sourceFile)
				part.allowance.renew()
				asked.readers[part.worker](sourceFile)
				if part.allowance.isSpent() {
					// A reader answered `any` may have missed what the file holds, so each rule that waits on the read
					// ends with these words.
					failure = rule.ErrorTypesRanOut
					return
				}
			}
		})
	}()

	reading.mutex.Lock()
	defer reading.mutex.Unlock()
	if failure != nil && asked.failure == nil {
		asked.failure = failure
	}
	asked.unread -= len(files)
	if asked.unread > 0 {
		return
	}
	for index, other := range reading.asked {
		if other == asked {
			reading.asked = append(reading.asked[:index:index], reading.asked[index+1:]...)
			break
		}
	}
	asked.reads.Finish(asked.failure)
	reading.asking.Add(-1)
	reading.changed.Broadcast()
}
