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

// Guard says whether a test's edge, the one its truth takes when truth is true and its falsity's otherwise,
// closes the paths through it: an exit reached only through a guarded edge is not one of the block's exits.
// The test is the node the Test hook names, an operand `condition` can't split or a switch's `case` clause.
type Guard func(test *ast.Node, truth bool) bool

// ExitsOf lays out one block statement as if it were a code path root's body and reports how control leaves it
// along the paths from its start that take no edge the guard closes. A nil guard closes none.
//
// Only explicit paths are read. The graph forks at a node that could throw only inside a `try` block, so a
// call that might throw is not an exit here unless a `try` inside the block catches it, and then it is not an
// exit either. Paths that leave through an implicit throw are the caller's exception, never the block's choice.
//
// The paths are walked over edges rather than read off each block's reachability, since a block a guarded edge
// alone leads to is still somewhere control arrives, only never along a path the guard leaves open.
func ExitsOf(block *ast.Node, guard Guard) BlockExits {
	type edge struct {
		from *Block[struct{}]
		to   *Block[struct{}]
	}
	type throwAt struct {
		block *Block[struct{}]
		node  *ast.Node
	}
	closed := map[edge]bool{}
	throws := []throwAt{}
	builder := &Builder[struct{}]{blocks: make([]*Block[struct{}], 0, blockChunkSize)}
	builder.hooks = Hooks[struct{}]{
		Statement: func(builder *Builder[struct{}], node *ast.Node) {
			if node.Kind == ast.KindThrowStatement && builder.current.Reachable && !caughtInside(builder) {
				throws = append(throws, throwAt{block: builder.current, node: node})
			}
		},
	}
	if guard != nil {
		builder.hooks.Test = func(builder *Builder[struct{}], node *ast.Node, whenTrue, whenFalse *Block[struct{}]) {
			// One block both ways is a test that decides nothing, so neither edge can close a path.
			if whenTrue == whenFalse {
				return
			}
			if guard(node, true) {
				closed[edge{from: builder.current, to: whenTrue}] = true
			}
			if guard(node, false) {
				closed[edge{from: builder.current, to: whenFalse}] = true
			}
		}
	}
	entry := builder.newBlock()
	entry.hasIncoming = true
	entry.Reachable = true
	builder.current = entry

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
	end := builder.current

	// The open paths, walked from the start. The target of the edge out of an abrupt exit is never entered, so
	// its reachability is false and the walk stops there; `outside` is never entered either, and is read by
	// whether the walk lands on it.
	visited := make([]bool, len(builder.blocks))
	visited[entry.Index()] = true
	pending := []*Block[struct{}]{entry}
	for len(pending) > 0 {
		from := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, to := range from.Successors {
			if visited[to.Index()] || closed[edge{from: from, to: to}] || (!to.Reachable && to != outside) {
				continue
			}
			visited[to.Index()] = true
			if to != outside {
				pending = append(pending, to)
			}
		}
	}

	exits := BlockExits{}
	exits.EndReachable = end.Reachable && visited[end.Index()]
	// No `try` frame encloses the block here, so a `return` or `yield` that leaves it reaches the graph's final
	// blocks, through any `finally` inside it.
	exits.Escapes = visited[outside.Index()]
	for _, final := range builder.finals {
		exits.Escapes = exits.Escapes || visited[final.Index()]
	}
	for _, throw := range throws {
		if visited[throw.block.Index()] {
			exits.Throws = append(exits.Throws, throw.node)
		}
	}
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
