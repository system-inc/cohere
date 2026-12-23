package program

import (
	"context"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// LeaveForLast sets which files the next Walk leaves for last.
func (graph *Graph) LeaveForLast(askedLast func(sourceFile *ast.SourceFile) bool) {
	graph.askedLast = askedLast
}

// AskBeforeEachWalk has a walk's workers take files as Walk does: each asks ask about every file of its group before
// taking a checker for it, and then dispatches subject to the files isWalked names, holding one. It returns
// every crash, of an ask or of a file walked.
func (graph *Graph) AskBeforeEachWalk(
	files []*ast.SourceFile,
	subject rule.Entry,
	ask func(ruleContext rule.Context),
	isWalked func(sourceFile *ast.SourceFile) bool,
) []RuleCrash {
	callerContext := context.Background()
	workers := graph.Workers()
	queues, homeFiles := make([]*walkQueue, workers), make([]*ast.SourceFile, workers)
	for worker, indices := range graph.assignFilesToWorkers(callerContext, files, workers, true) {
		queues[worker] = &walkQueue{indices: indices, back: len(indices)}
		if len(indices) > 0 {
			homeFiles[worker] = files[indices[0]]
		}
	}
	reading := newFileReading(callerContext, graph, workers, queues, homeFiles, true)
	crashes := make([][]RuleCrash, workers)
	var waitGroup sync.WaitGroup
	for worker := range workers {
		waitGroup.Go(func() {
			dispatcher := newFileDispatcher(graph, nil, nil)
			dispatcher.reads = reading.worker(worker, nil)
			slots := []*ruleSlot{dispatcher.slotFor(subject.Name)}
			for _, index := range queues[worker].indices {
				dispatcher.reads.serve()
				if crash := dispatcher.askBeforeWalk(files[index], subject, settings.Resolved{}, ask); crash != nil {
					crashes[worker] = append(crashes[worker], *crash)
				}
				if !isWalked(files[index]) {
					continue
				}
				fileChecker, release := graph.CheckerForFile(callerContext, files[index])
				_, _, _, ruleCrashes, _, crashed := dispatcher.dispatchFileSafely(files[index], func(rule.Diagnostic) {
					// Unused: the rule a test asks with reports nothing.
				}, []rule.Entry{subject}, slots, fileChecker, map[string]int{}, map[string]int{}, nil, nil,
					settings.Resolved{})
				release()
				crashes[worker] = append(crashes[worker], ruleCrashes...)
				if crashed != nil {
					crashes[worker] = append(crashes[worker], RuleCrash{
						RuleName: subject.Name,
						FileName: files[index].FileName().AsString(),
						Cause:    crashed,
					})
				}
			}
			dispatcher.reads.finish()
		})
	}
	waitGroup.Wait()
	var all []RuleCrash
	for _, each := range crashes {
		all = append(all, each...)
	}
	return all
}
