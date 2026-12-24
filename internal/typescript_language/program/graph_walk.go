package program

import (
	"context"
	"slices"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Walk runs rules over files (walkOnce), and where that stopped a rule when its types ran out, answers with a judgment
// of them all in order.
//
// Whether TypeScript's checker gives up on a type rests on what it had worked out before. A file may name a type
// thirty deep and then one sixty deep, which its own checker reaches from the first. A rule judging another file, on a
// checker that never saw the first, asks for the second alone, which is past the checker's limit. tsc passes that
// project, so whether the rule was stopped would rest on how many checkers there were and which came to the file
// (#yrws4jw). Judged on one checker that has checked the whole project in its order, nothing does.
//
// The whole answer is the second walk's and not the stopped rules' alone, since a file judged after the checker gave up
// was answered `any` for the type with no word. A walk that stops no rule, as nearly every one, pays nothing.
func (graph *Graph) Walk(callerContext context.Context, files []*ast.SourceFile, rules []rule.Entry) (Result, error) {
	if graph.inOrder == nil {
		result, walkError := graph.walkOnce(callerContext, files, rules)
		if walkError != nil || graph.JudgesOnce || graph.isTriedInOrder || !hasStoppedRule(result) {
			return result, walkError
		}
		if orderError := graph.checkInOrder(callerContext); orderError != nil {
			return Result{}, orderError
		}
		if graph.inOrder == nil {
			return result, nil
		}
	}
	started := time.Now()
	defer func() { graph.orderedFor += time.Since(started) }()
	// The checkers of this graph made up an answer, so nothing of it is kept, by a cache handed to it since too.
	if graph.FindingsReuse != nil {
		graph.FindingsReuse.refuse()
	}
	graph.inOrder.judgeAs(graph)
	return graph.inOrder.walkOnce(callerContext, files, rules)
}

// Judge is the graph whose checkers answered the last walk's rules: this one, or the one that judged them in order.
func (graph *Graph) Judge() *Graph {
	if graph.inOrder != nil {
		return graph.inOrder
	}
	return graph
}

// GoOnFrom hands a graph built again after a fix what the run's report says of the one it replaces: whether the run
// checks types, and what its judgments in order took.
func (graph *Graph) GoOnFrom(replaced *Graph) {
	graph.ReportsTypes, graph.orderedFor = replaced.ReportsTypes, replaced.orderedFor
}

// JudgedInOrderFor is how long the walks of the graph, and of those it was built in place of, spent on judgments in
// order, zero where none was needed.
func (graph *Graph) JudgedInOrderFor() time.Duration {
	return graph.orderedFor
}

// hasStoppedRule is whether a walk stopped a rule when its types ran out.
func hasStoppedRule(result Result) bool {
	return slices.ContainsFunc(result.Coverage.RulesCrashed, func(crash RuleCrash) bool {
		return crash.Cause.Error() == rule.ErrorTypesRanOut.Error()
	})
}
