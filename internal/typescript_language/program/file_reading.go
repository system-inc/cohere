package program

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fileReading is one walk's reads of the whole program that its rules ask for (rule.Context.ReadEachFile): each file
// is read on the checker that owns it, so an index over every file checks none of them a second time (#8a1cf03).
//
// # Who reads what, and when
//
// Nothing is read until a rule asks, so a walk that replays every file reads none. An ask is shared out by owner:
// each worker takes the files of the one checker it walks on. The asking worker reads its share at once and waits for
// the rest. Every other worker reads its share at its next stop: before its next file, while it waits on an ask of
// its own, or when it is out of files, where it stays until every worker is, since until then one may still ask.
//
// A worker's first stop comes after its first pass, where it checks every file its checker reports. So no reader asks
// a checker anything before that check is captured, the order FusedCheck needs of every rule's question (#hd4yar8).
// A file whose checker no worker walks on is read by whichever worker comes for it first, on that worker's checker:
// its owner may be checked only after the walk, and must be asked nothing before then.
//
// # Why it always ends
//
// A waiting worker keeps reading whatever is asked of its checker, and a worker with no share left waits only on
// workers that are walking a file or checking their first pass, both of which end. The one way to stop it is a caller
// that holds something a walking worker is blocked on, which ReadEachFile forbids. A reader that panics is recovered,
// its files counted as read, and every rule that waits on them is told (rule.FileReads.Finished).
//
// Walks of one graph run one after another, so no other walk's worker holds a checker this one waits for.
type fileReading struct {
	callerContext context.Context
	graph         *Graph
	homeFiles     []*ast.SourceFile
	// readerOf is the worker that reads each checker's files, for each checker some worker walks the files of.
	readerOf map[*checker.Checker]int

	// asking is how many asks are unfinished, read without the lock by a worker between two files.
	asking atomic.Int64

	mutex sync.Mutex
	// changed is signalled when an ask is made or finished, and when the last worker is out of files.
	changed *sync.Cond
	asked   []*askedRead
	// walking is how many workers may still ask.
	walking int
}

// askedRead is one ask: the files left for each worker, those any worker may take, and how many are not read yet.
type askedRead struct {
	reads    *rule.FileReads
	ruleName string
	shares   [][]*ast.SourceFile
	loose    []*ast.SourceFile
	unread   int
	readers  []func(sourceFile *ast.SourceFile)
	failure  any
}

// readingWorker is one worker's part in a walk's reads.
type readingWorker struct {
	reading *fileReading
	worker  int
	timings *Timings
}

// newFileReading is a walk's reads with nothing asked yet. queues and homeFiles are the walk's, one for each worker.
func newFileReading(
	callerContext context.Context,
	graph *Graph,
	workers int,
	queues []*walkQueue,
	homeFiles []*ast.SourceFile,
	needsCheckers bool,
) *fileReading {
	reading := &fileReading{
		callerContext: callerContext,
		graph:         graph,
		homeFiles:     homeFiles,
		readerOf:      map[*checker.Checker]int{},
		walking:       workers,
	}
	reading.changed = sync.NewCond(&reading.mutex)
	if !needsCheckers {
		// No rule of this walk reads a checker, so none can ask, and finding owners would make every checker.
		return reading
	}
	for worker, home := range homeFiles {
		if home == nil {
			continue
		}
		// Under WalkOnForeignCheckers a worker checks and walks another's group on its own checker, and reads it there.
		group := worker
		if graph.WalkOnForeignCheckers {
			walked := foreignQueue(queues, homeFiles, worker)
			for candidate, queue := range queues {
				if queue == walked {
					group = candidate
				}
			}
		}
		reading.readerOf[reading.ownerOf(homeFiles[group])] = worker
	}
	return reading
}

// ownerOf is the checker that owns a file, named and not asked anything.
func (reading *fileReading) ownerOf(sourceFile *ast.SourceFile) *checker.Checker {
	owner, release := reading.graph.Program.GetTypeCheckerForFile(reading.callerContext, sourceFile)
	release()
	return owner
}

func (reading *fileReading) worker(worker int, timings *Timings) *readingWorker {
	return &readingWorker{reading: reading, worker: worker, timings: timings}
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

// ask shares reads out, once however many workers ask. The mutex is held.
func (reading *fileReading) ask(reads *rule.FileReads, ruleName string) {
	if reads.Ended() {
		return
	}
	for _, asked := range reading.asked {
		if asked.reads == reads {
			return
		}
	}
	asked := &askedRead{
		reads:    reads,
		ruleName: ruleName,
		shares:   make([][]*ast.SourceFile, len(reading.homeFiles)),
		unread:   len(reads.Files),
		readers:  make([]func(sourceFile *ast.SourceFile), len(reading.homeFiles)),
	}
	for _, sourceFile := range reads.Files {
		if worker, walked := reading.readerOf[reading.ownerOf(sourceFile)]; walked {
			asked.shares[worker] = append(asked.shares[worker], sourceFile)
		} else {
			asked.loose = append(asked.loose, sourceFile)
		}
	}
	if asked.unread == 0 {
		reads.Finish(nil)
		return
	}
	reading.asked = append(reading.asked, asked)
	reading.asking.Add(1)
	reading.changed.Broadcast()
}

// take is what a worker reads next: its whole share of an ask, or one file no walked checker owns. The mutex is held.
func (reading *fileReading) take(worker int) (*askedRead, []*ast.SourceFile) {
	for _, asked := range reading.asked {
		if files := asked.shares[worker]; len(files) > 0 {
			asked.shares[worker] = nil
			return asked, files
		}
		if count := len(asked.loose); count > 0 {
			files := asked.loose[count-1:]
			asked.loose = asked.loose[:count-1]
			return asked, files
		}
	}
	return nil, nil
}

// read reads files through typeChecker, billed to the rule that asked, and finishes the ask when they were its last.
func (part *readingWorker) read(asked *askedRead, files []*ast.SourceFile, typeChecker *checker.Checker) {
	reading := part.reading
	var failure any
	func() {
		defer func() { failure = recover() }()
		part.timings.workerMeter().reads(part.timings.forRule(asked.ruleName), func() {
			// A worker's reader is its own, so it is made and kept without the lock.
			if asked.readers[part.worker] == nil {
				asked.readers[part.worker] = asked.reads.NewReader(typeChecker)
			}
			for _, sourceFile := range files {
				asked.readers[part.worker](sourceFile)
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
