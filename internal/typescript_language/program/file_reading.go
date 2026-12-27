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
// A rule asks while its file is walked, or before the walk decides whether the file replays (askBeforeWalk).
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
	// first has each file checked before it is read.
	first *checkedFirst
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
	owned := make(map[*ast.SourceFile]bool, len(reads.Files))
	for _, sourceFile := range reads.Files {
		if worker, walked := reading.readerOf[reading.ownerOf(sourceFile)]; walked {
			asked.shares[worker] = append(asked.shares[worker], sourceFile)
			owned[sourceFile] = !reading.graph.WalkOnForeignCheckers
		} else {
			asked.loose = append(asked.loose, sourceFile)
		}
	}
	reads.Begin(owned)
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
