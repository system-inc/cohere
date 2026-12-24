package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// raisedErrorsOf is what the graph keeps of typeChecker's errors, the same for all who ask, made for the first.
func (graph *Graph) raisedErrorsOf(typeChecker *checker.Checker) *raisedErrors {
	graph.raisedMutex.Lock()
	defer graph.raisedMutex.Unlock()
	if graph.raised == nil {
		graph.raised = map[*checker.Checker]*raisedErrors{}
	}
	if graph.raised[typeChecker] == nil {
		graph.raised[typeChecker] = &raisedErrors{
			typeChecker: typeChecker, byFile: map[tspath.PathKey]raisedInFile{},
		}
	}
	return graph.raised[typeChecker]
}
