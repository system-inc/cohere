package control_flow_graph

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// This file is ours and absent upstream, like `dominators.go` and `dataflow.go`: it adds an entry point beside
// Build and changes no vendored line.

// BlockExits is how control leaves one block statement, read from the block's graph laid out on its own.
//
// A rule asking "does every path through this block end in a throw" wants the block's own exits, and Build
// answers only for a whole code path root, whose end mixes the block's exits with everything around it.
// ExitsOf lays the block out as Build lays out a root's body, so its paths are the ones Build would lay out
// for it, with two differences that are the point: the block's end is the end of the graph, and a jump out of
// it lands on a target that stands for everything outside.
type BlockExits struct {
	// EndReachable reports whether control can run off the end of the block.
	EndReachable bool

	// Escapes reports whether a reachable `return`, `break`, `continue` or `yield` in the block's own code
	// takes control out of it. A `break` or `continue` whose loop, switch or label sits inside the block stays
	// inside it, and a `yield` counts because the caller may end the generator there with `.return()`.
	Escapes bool

	// Throws are the reachable `throw` statements in the block's own code whose exception leaves the block,
	// in the order they are laid out. A throw inside the `try` block of a `try` statement the block holds,
	// when that statement has a `catch`, is caught inside and is not here. One that passes through a nested
	// `finally` on its way out is. A throw inside a nested function is in that function's code, not the
	// block's.
	Throws []*ast.Node
}

// ExitsOf lays out one block statement as if it were a code path root's body and reports how control leaves it.
//
// Only explicit paths are read. The graph forks at a node that could throw only inside a `try` block, so a
// call that might throw is not an exit here unless a `try` inside the block catches it, and then it is not an
// exit either. Paths that leave through an implicit throw are the caller's exception, never the block's choice.
func ExitsOf(block *ast.Node) BlockExits {
	exits := BlockExits{}
	builder := &Builder[struct{}]{blocks: make([]*Block[struct{}], 0, blockChunkSize)}
	builder.hooks = Hooks[struct{}]{
		Statement: func(builder *Builder[struct{}], node *ast.Node) {
			if node.Kind == ast.KindThrowStatement && builder.current.Reachable && !caughtInside(builder) {
				exits.Throws = append(exits.Throws, node)
			}
		},
	}
	builder.current = builder.newBlock()
	builder.current.hasIncoming = true
	builder.current.Reachable = true

	// Every jump that leaves the block, to a loop, a switch or a label around it, lands here. The target
	// answers to every label above the block, since a labelled jump that matched no target would end its path
	// with no exit at all, which would read as the block never completing.
	outside := builder.newBlock()
	builder.jumps = append(builder.jumps, jumpTarget[struct{}]{
		labels:     labelsAround(block),
		breakTo:    outside,
		continueTo: outside,
		breakable:  true,
	})

	builder.statement(block)

	exits.EndReachable = builder.current.Reachable
	// No `try` frame encloses the block here, so a `return` or `yield` that leaves it reaches the graph's final
	// blocks, through any `finally` inside it.
	exits.Escapes = outside.hasIncoming || len(builder.finals) > 0
	return exits
}

// caughtInside reports whether an exception raised at the current position lands in a `catch` laid out in this
// graph: some enclosing frame is still in its `try` block and has a `catch`.
func caughtInside[E any](builder *Builder[E]) bool {
	for _, frame := range builder.tryStack {
		if frame.position == positionTry && frame.catchEntry != nil {
			return true
		}
	}
	return false
}

// labelsAround is every label on a statement enclosing node, out to its code path root.
func labelsAround(node *ast.Node) []string {
	labels := []string{}
	for ancestor := node.Parent; ancestor != nil && !IsRoot(ancestor); ancestor = ancestor.Parent {
		if ancestor.Kind == ast.KindLabeledStatement {
			labels = append(labels, ancestor.AsLabeledStatement().Label.Text())
		}
	}
	return labels
}
