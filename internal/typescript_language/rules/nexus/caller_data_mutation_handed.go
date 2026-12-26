package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// callerDataMutationHanded is an expression a changed value comes from, and where in it the change lies, as
// callerDataMutationReached has it. step is how the value comes from it.
type callerDataMutationHanded struct {
	expression *ast.Node
	depth      int
	property   string
	step       callerDataMutationStep
}

// callerDataMutationStep is how a value comes from the expression it's followed to.
type callerDataMutationStep int

const (
	// callerDataMutationSame is the value itself, under another name or put in something new.
	callerDataMutationSame callerDataMutationStep = iota
	// callerDataMutationTaken is a part taken out of what the expression holds: a property, an element.
	callerDataMutationTaken
	// callerDataMutationCopied is a copy one level deep, which shares what lies in the place the change does.
	callerDataMutationCopied
)

// callerDataMutationOneOf is a value that is one of those written, with the change where it was.
func callerDataMutationOneOf(depth int, property string, written ...*ast.Node) []callerDataMutationHanded {
	var held []callerDataMutationHanded
	for _, value := range written {
		held = append(held, callerDataMutationHanded{value, depth, property, callerDataMutationSame})
	}
	return held
}

// callerDataMutationPartOf is a value that is a part of what the one written holds, a property or an element.
func callerDataMutationPartOf(written *ast.Node, depth int, property string) callerDataMutationHanded {
	return callerDataMutationHanded{written, depth, property, callerDataMutationTaken}
}

// callerDataMutationCopyOf is a value that is a copy one level deep of the one written.
func callerDataMutationCopyOf(written *ast.Node, depth int, property string) callerDataMutationHanded {
	return callerDataMutationHanded{written, depth, property, callerDataMutationCopied}
}

// origins is everything the value is reached from, by a walk that goes on through its expression.
func (from callerDataMutationHanded) origins(
	ruleContext rule.Context,
	walk *callerDataMutationWalk,
) []callerDataMutationReached {
	return from.through(
		correctnessNoCallerDataMutationOrigins(ruleContext, from.expression, from.depth, from.property, walk),
	)
}

// through is what a value is reached from, told apart by this last step to it: a copy is handed on as one until a part
// is taken out of it, which is the caller's own again. Of a copy of a copy, the first one made says what is shared.
func (from callerDataMutationHanded) through(sources []callerDataMutationReached) []callerDataMutationReached {
	if from.step == callerDataMutationSame {
		return sources
	}
	var arrived []callerDataMutationReached
	for _, reached := range sources {
		switch {
		case from.step == callerDataMutationTaken:
			reached.isCopy, reached.shared = false, ""
		case !reached.isCopy:
			reached.isCopy, reached.shared = true, from.property
		}
		arrived = callerDataMutationJoined(arrived, []callerDataMutationReached{reached})
	}
	return arrived
}
