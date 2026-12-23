package program

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// walkRounds is the walk's queues in the rounds the workers take them, each round's one for each worker as queues are:
// one round of every file, or, where some may be asked about before they replay (Graph.askedLast), the rest first and
// those after.
//
// A question about such a file can wait on every worker's first pass, the slowest included. Asked last, it keeps no
// worker from a file it could walk meanwhile. Marking the end of each queue would not do, since a worker that takes
// from another's queue takes from its end.
func (graph *Graph) walkRounds(files []*ast.SourceFile, queues []*walkQueue) [][]*walkQueue {
	if graph.askedLast == nil {
		return [][]*walkQueue{queues}
	}
	first, last := make([]*walkQueue, len(queues)), make([]*walkQueue, len(queues))
	for worker, queue := range queues {
		first[worker], last[worker] = &walkQueue{}, &walkQueue{}
		for _, index := range queue.indices {
			round := first[worker]
			if graph.askedLast(files[index]) {
				round = last[worker]
			}
			round.indices = append(round.indices, index)
			round.back++
		}
	}
	return [][]*walkQueue{first, last}
}
