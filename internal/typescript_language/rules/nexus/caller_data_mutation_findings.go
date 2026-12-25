package nexus

import (
	"cmp"
	"maps"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// callerDataMutationFindings are what the rule found in a file, by whose data is changed: a parameter of the function
// that changes it or hands it on, or the call that gives a component its state. Each has one finding, the first in the
// file, since one answer, a marker or a copy, is an answer to all of them. They're reported at the file's end.
type callerDataMutationFindings map[*ast.Node]callerDataMutationFinding

// callerDataMutationFinding is a place to report, and what to say there.
type callerDataMutationFinding struct {
	at      *ast.Node
	message rule.Message
}

// add keeps a finding about somebody's data where none that stands before it is known.
func (findings callerDataMutationFindings) add(owner *ast.Node, at *ast.Node, message rule.Message) {
	if first, isFound := findings[owner]; !isFound || at.Pos() < first.at.Pos() {
		findings[owner] = callerDataMutationFinding{at, message}
	}
}

// report reports the findings in the order they stand. Two that stand at one place are of one call that hands on two
// parameters, and what's said of each tells them apart.
func (findings callerDataMutationFindings) report(ruleContext rule.Context) {
	inOrder := slices.SortedFunc(maps.Values(findings), func(one, other callerDataMutationFinding) int {
		return cmp.Or(cmp.Compare(one.at.Pos(), other.at.Pos()), cmp.Compare(one.at.End(), other.at.End()),
			cmp.Compare(one.message.Description, other.message.Description))
	})
	for _, finding := range inOrder {
		ruleContext.ReportNode(finding.at, finding.message)
	}
}
