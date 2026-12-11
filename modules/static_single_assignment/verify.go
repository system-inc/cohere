// Verification of single static assignment form: the property, checked rather than asserted.
//
// `Construct` is only useful if what it produces is actually in static single assignment (SSA)
// form, and "the tests pass" is weak evidence when the tests were written by the same person
// as the construction. So the defining property is checked directly, over whatever function is
// handed in:
//
//  1. Every value is defined at most once.
//  2. Every use is dominated by its definition.
//
// The second is the real one. It is what makes SSA worth having: a pass that sees a use can reach
// the single definition and know it has already executed. A construction that places a phi at the
// wrong block, or renames a use to a definition sitting on a sibling branch, breaks exactly this
// and breaks nothing that a structural well-formedness check would notice.
//
// # Phi operands are checked against the predecessor, not the phi's own block
//
// A phi is not an ordinary instruction. Its operand for predecessor P is read on the edge from P,
// so the definition must dominate P's exit, not the block holding the phi. Checking it the naive
// way reports a false failure on every correct loop phi, since the back edge's value is defined
// below the header. This distinction is the single easiest thing to get wrong in a checker of this
// kind, and getting it wrong produces a checker that rejects correct code, which is at least loud.
// The reverse mistake - checking phis as though they were instructions in the predecessor - is the
// dangerous one, and it is why this is spelled out.
//
// # Dominance is computed here, over this graph
//
// `internal/utilities/control_flow_graph.AnalyzeDominators` is generic over that package's `Graph[E]`,
// not over an IR's function, so it cannot be pointed at this. Rather than materialise a parallel
// graph to borrow it, the same Cooper-Harvey-Kennedy fixed point is run here, over a reverse
// postorder of the real edges that ComputeDominance makes for itself (it says why the block slice
// isn't one). Being a second implementation is acceptable for a checker: a checker that shares an
// implementation with the thing it checks can agree with it and both be wrong.
package static_single_assignment

import (
	"fmt"
	"slices"
)

// StaticSingleAssignmentViolationKind is which invariant a violation breaks: one of the two single assignment states,
// or the precondition Construct rests on.
type StaticSingleAssignmentViolationKind uint8

const (
	// StaticSingleAssignmentViolationMultipleDefinitions is a value written more than once.
	StaticSingleAssignmentViolationMultipleDefinitions StaticSingleAssignmentViolationKind = iota
	// StaticSingleAssignmentViolationUseNotDominated is a use the definition does not dominate.
	StaticSingleAssignmentViolationUseNotDominated
	// StaticSingleAssignmentViolationEntryHasPredecessors is an entry block some edge enters, which Graph.Entry rules
	// out and Construct refuses.
	StaticSingleAssignmentViolationEntryHasPredecessors
	// StaticSingleAssignmentViolationPredecessorsDisagree is a block whose predecessors are not each block with a real
	// edge into it, once each, as MarkPredecessors lists them: one listed twice, one missing, or one with no edge.
	// Construction counts a block's predecessors to seal it, and a phi takes one operand per predecessor, so a list
	// that disagrees with the edges is a phi missing a value or holding one no edge brings (#mv39hpt).
	StaticSingleAssignmentViolationPredecessorsDisagree
	// StaticSingleAssignmentViolationThrowEdgeSharesContinuation is a block that throws at its last instruction
	// whose Real and Exceptional edges reach one successor. That successor is one predecessor's worth of phi
	// operand, which can't carry both the throw's definitions and their absence, so construction gives it the
	// block's final answer, wrong on the edge that throws (#js7tdfg). An IR refuses it by splitting the block.
	StaticSingleAssignmentViolationThrowEdgeSharesContinuation
)

// VerifyStaticSingleAssignment checks that a function is in single static assignment form and returns every violation.
//
// An empty result means the property holds. It does not mean the function was worth checking: a
// function whose variable references all lowered to globals has almost nothing to check and passes
// trivially. `CollectStaticSingleAssignmentStatistics` is how a caller tells a real pass from a vacuous one.
//
// Nested functions are not descended into; call it per function.
func VerifyStaticSingleAssignment[G Graph[F, B, P], F any, B comparable, P any](
	graph G,
	function F,
) []StaticSingleAssignmentViolation {
	blocks := graph.Blocks(function)
	if len(blocks) == 0 {
		return nil
	}

	var violations []StaticSingleAssignmentViolation
	if entry, predecessors, entered := entryPredecessors(graph, function); entered {
		violations = append(violations, StaticSingleAssignmentViolation{
			Kind:  StaticSingleAssignmentViolationEntryHasPredecessors,
			Block: entry,
			Detail: fmt.Sprintf("the entry block bb%d has predecessors %v, and no edge may enter it",
				entry, predecessors),
		})
	}
	violations = append(violations, predecessorViolations(graph, function, blocks)...)
	// continuations maps a block that throws to the one block its Real edge goes on to (throwContinuations).
	continuations, shared := throwContinuations(graph, function, blocks)
	violations = append(violations, shared...)
	dominance := ComputeDominance(graph, function)

	// Where each value is defined. A parameter is defined at the entry block.
	definedIn := map[IdentifierId]BlockId{}
	// Position within the block, so a use earlier in the same block than its definition is caught.
	definedAt := map[IdentifierId]int{}

	recordDefinition := func(id IdentifierId, blockId BlockId, position int) {
		if previous, exists := definedIn[id]; exists {
			violations = append(violations, StaticSingleAssignmentViolation{
				Kind:       StaticSingleAssignmentViolationMultipleDefinitions,
				Identifier: id,
				Block:      blockId,
				Detail: fmt.Sprintf("value %s is defined in bb%d and again in bb%d",
					graph.PlaceString(function, id), previous, blockId),
			})
			return
		}
		definedIn[id] = blockId
		definedAt[id] = position
	}

	entry := graph.Entry(function)
	for _, parameter := range graph.Parameters(function) {
		recordDefinition(graph.IdentifierOf(parameter), entry, -1)
	}

	// The visitors are made once and read the block and position being walked from these: one handed
	// to a Graph method escapes, so one per instruction would be an allocation per instruction.
	var blockId BlockId
	var currentBlock B
	position, count := 0, 0
	isContextStore := false
	recordInstruction := func(place *P, role Role) {
		if role != Define {
			return
		}
		if isContextStore && !graph.ContextStoreDefines(function, currentBlock, position, *place) {
			return
		}
		// A throwing instruction's definition is made only if it doesn't throw, so it holds from the top
		// of the block control goes on to, never on the edge to a handler. A handler's use naming it is a
		// value the throw never made, and this is where it shows. Modelled here on the edges alone, never
		// by asking the construction it checks.
		if continuation, throws := continuations[blockId]; throws && position == count-1 {
			recordDefinition(graph.IdentifierOf(*place), continuation, -1)
			return
		}
		recordDefinition(graph.IdentifierOf(*place), blockId, position)
	}
	recordTerminal := func(place *P, role Role) {
		if role == Define {
			recordDefinition(graph.IdentifierOf(*place), blockId, count)
		}
	}

	for _, block := range blocks {
		blockId, currentBlock = graph.Id(block), block
		// A phi's result is defined at the top of its block, before every instruction.
		for _, phi := range graph.Phis(block) {
			recordDefinition(graph.IdentifierOf(phi.Place), blockId, -1)
		}
		count = graph.InstructionCount(function, block)
		for position = 0; position < count; position++ {
			// # A context binding is written many times, and upstream's invariant never sees it
			//
			// `AssertConsistentIdentifiers.ts:43` asserts "Expected lvalues to be assigned exactly
			// once" against `instr.lvalue.identifier` -- the instruction's own temporary. A
			// `StoreContext` writes its binding through a different field, `value.lvalue.place`,
			// which is never added to that set. So upstream's context binding, written at its
			// declaration and again at every reassignment, does not trip its own check.
			//
			// Measured on the pinned build: both writes name `lvalueId=2`, one `kind=Let` and one
			// `kind=Reassign`, and the invariant passes.
			//
			// This walk records every definition, which includes a store's inner lvalue, so the same
			// binding reads as defined twice. Narrowed to match upstream's subject rather than widened
			// generally: an ordinary store still reports, and only the place a context store writes
			// through is exempt.
			isContextStore = graph.IsContextStore(function, block, position)
			graph.EachInstructionPlace(function, block, position, recordInstruction)
		}
		graph.EachTerminalPlace(block, recordTerminal)
	}

	// checkUse verifies one use sitting in useBlock at usePosition.
	checkUse := func(id IdentifierId, useBlock BlockId, usePosition int, what string) {
		definitionBlock, defined := definedIn[id]
		if !defined {
			// Never defined in this function: a global, an import, or a capture. Not a violation;
			// Static single assignment (SSA) says nothing about values this function does not define.
			return
		}
		if definitionBlock == useBlock {
			if definedAt[id] > usePosition {
				violations = append(violations, StaticSingleAssignmentViolation{
					Kind:       StaticSingleAssignmentViolationUseNotDominated,
					Identifier: id,
					Block:      useBlock,
					Detail: fmt.Sprintf("%s in bb%d reads %s before it is defined in the same block",
						what, useBlock, graph.PlaceString(function, id)),
				})
			}
			return
		}
		if !dominance.Dominates(definitionBlock, useBlock) {
			violations = append(violations, StaticSingleAssignmentViolation{
				Kind:       StaticSingleAssignmentViolationUseNotDominated,
				Identifier: id,
				Block:      useBlock,
				Detail: fmt.Sprintf("%s in bb%d reads %s defined in bb%d, which does not dominate bb%d",
					what, useBlock, graph.PlaceString(function, id), definitionBlock, useBlock),
			})
		}
	}

	checkInstruction := func(place *P, role Role) {
		if role != Define {
			checkUse(graph.IdentifierOf(*place), blockId, position, "instruction")
		}
	}
	checkTerminal := func(place *P, role Role) {
		if role != Define {
			checkUse(graph.IdentifierOf(*place), blockId, count, "terminal")
		}
	}

	for _, block := range blocks {
		blockId = graph.Id(block)
		// A phi operand is read on the edge from its predecessor, so it must be dominated by the
		// predecessor's exit rather than by the phi's own block. See the file comment.
		for _, phi := range graph.Phis(block) {
			for _, predecessorId := range PhiOperandsInOrder(phi) {
				operand := phi.Operands.At(predecessorId)
				predecessor, ok := graph.Block(function, predecessorId)
				if !ok {
					continue
				}
				// A throwing instruction's definition is recorded at the top of its continuation, and the
				// edge from the throwing block to that continuation is the one edge that carries it.
				if continuation, throws := continuations[predecessorId]; throws && continuation == blockId &&
					definedIn[graph.IdentifierOf(operand)] == blockId && definedAt[graph.IdentifierOf(operand)] == -1 {
					continue
				}
				checkUse(graph.IdentifierOf(operand), predecessorId, graph.InstructionCount(function, predecessor),
					fmt.Sprintf("phi operand for bb%d", predecessorId))
			}
		}
		count = graph.InstructionCount(function, block)
		for position = 0; position < count; position++ {
			graph.EachInstructionPlace(function, block, position, checkInstruction)
		}
		graph.EachTerminalPlace(block, checkTerminal)
	}

	return violations
}

// throwContinuations maps each block that throws at its last instruction to the block that instruction goes
// on to: a block whose Graph says ThrowsAtLastInstruction, with an Exceptional edge to a block no Real edge of
// it reaches, and exactly one block its Real edges reach. A block with no Real edge out, or several, has no
// one continuation, and its definitions are recorded where they are made. It reports, as a violation, each
// such block whose Real and Exceptional edges reach one successor.
func throwContinuations[G Graph[F, B, P], F any, B comparable, P any](
	graph G,
	function F,
	blocks []B,
) (map[BlockId]BlockId, []StaticSingleAssignmentViolation) {
	var continuations map[BlockId]BlockId
	var violations []StaticSingleAssignmentViolation
	scratch := takeEdgeScratch()
	defer edgeScratchPool.Put(scratch)
	for _, block := range blocks {
		if !graph.ThrowsAtLastInstruction(function, block) {
			continue
		}
		edges := edgesOf(graph, block, scratch)
		for _, edge := range edges {
			if edge.edge == Exceptional && slices.ContainsFunc(edges, func(other edgeTo) bool {
				return other.edge == Real && other.successor == edge.successor
			}) {
				violations = append(violations, StaticSingleAssignmentViolation{
					Kind:  StaticSingleAssignmentViolationThrowEdgeSharesContinuation,
					Block: graph.Id(block),
					Detail: fmt.Sprintf("bb%d throws at its last instruction and goes on to bb%d by both its Real "+
						"and its Exceptional edge, so one phi operand would carry the throw and its absence",
						graph.Id(block), edge.successor),
				})
				break
			}
		}
		handlers := handlersOf(edges, nil)
		if len(handlers) == 0 {
			continue
		}
		var continuation BlockId
		realCount := 0
		for _, edge := range edges {
			if edge.edge == Real && (realCount == 0 || edge.successor != continuation) {
				continuation = edge.successor
				realCount++
			}
		}
		if realCount != 1 {
			continue
		}
		if continuations == nil {
			continuations = map[BlockId]BlockId{}
		}
		continuations[graph.Id(block)] = continuation
	}
	return continuations, violations
}

// predecessorViolations is a violation for each block whose predecessors are not, once each, the blocks with a real
// edge into it. A block with two edges to one successor is one predecessor of it, as MarkPredecessors counts it.
func predecessorViolations[G Graph[F, B, P], F any, B comparable, P any](
	graph G,
	function F,
	blocks []B,
) []StaticSingleAssignmentViolation {
	// entering is, for each block, how many distinct blocks have a real edge into it, and from which.
	entering := map[BlockId]map[BlockId]bool{}
	scratch := takeEdgeScratch()
	defer edgeScratchPool.Put(scratch)
	for _, block := range blocks {
		for _, edge := range edgesOf(graph, block, scratch) {
			if edge.edge == Fallthrough {
				continue
			}
			if _, held := graph.Block(function, edge.successor); !held {
				continue
			}
			if entering[edge.successor] == nil {
				entering[edge.successor] = map[BlockId]bool{}
			}
			entering[edge.successor][graph.Id(block)] = true
		}
	}
	var violations []StaticSingleAssignmentViolation
	for _, block := range blocks {
		blockId := graph.Id(block)
		listed := map[BlockId]int{}
		for _, predecessor := range graph.Predecessors(block) {
			listed[predecessor]++
		}
		agrees := len(listed) == len(entering[blockId])
		for predecessor, times := range listed {
			if times != 1 || !entering[blockId][predecessor] {
				agrees = false
			}
		}
		if !agrees {
			violations = append(violations, StaticSingleAssignmentViolation{
				Kind:  StaticSingleAssignmentViolationPredecessorsDisagree,
				Block: blockId,
				Detail: fmt.Sprintf("bb%d lists predecessors %v, where the real edges into it come from %v, once each",
					blockId, graph.Predecessors(block), sortedBlockIds(entering[blockId])),
			})
		}
	}
	return violations
}

// sortedBlockIds is the ids in set, in ascending order, so a violation's detail reads the same every run.
func sortedBlockIds(set map[BlockId]bool) []BlockId {
	ids := make([]BlockId, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// StaticSingleAssignmentStatistics counts what a verification actually had to look at.
//
// This exists because an empty violation list is exactly what a vacuous check returns. A function
// with no phis and no renamed values passes `VerifyStaticSingleAssignment` perfectly while proving
// nothing, and that is the failure mode this whole package has been bitten by twice. A caller
// reporting a clean run should report these numbers alongside it.
type StaticSingleAssignmentStatistics struct {
	// Phis is how many merge points were placed.
	Phis int
	// NamedValues is how many defined values carry a source name rather than being a temporary.
	// Zero here means no source variable was ever resolved, so nothing was renamed.
	NamedValues int
	// Uses is how many use sites were checked for dominance.
	Uses int
}

// CollectStaticSingleAssignmentStatistics measures one function.
func CollectStaticSingleAssignmentStatistics[G Graph[F, B, P], F any, B comparable, P any](
	graph G,
	function F,
) StaticSingleAssignmentStatistics {
	var statistics StaticSingleAssignmentStatistics
	seen := map[IdentifierId]bool{}
	note := func(place P) {
		id := graph.IdentifierOf(place)
		if seen[id] {
			return
		}
		seen[id] = true
		if graph.Named(function, id) {
			statistics.NamedValues++
		}
	}
	instruction := func(place *P, role Role) {
		if role == Define {
			note(*place)
			return
		}
		statistics.Uses++
	}
	terminal := func(place *P, role Role) {
		if role != Define {
			statistics.Uses++
		}
	}
	for _, block := range graph.Blocks(function) {
		phis := graph.Phis(block)
		statistics.Phis += len(phis)
		for _, phi := range phis {
			note(phi.Place)
		}
		count := graph.InstructionCount(function, block)
		for index := 0; index < count; index++ {
			graph.EachInstructionPlace(function, block, index, instruction)
		}
		graph.EachTerminalPlace(block, terminal)
	}
	return statistics
}

// ComputeDominance runs Cooper-Harvey-Kennedy over the function's blocks.
//
// # Why it orders the blocks itself rather than reading the block slice
//
// The algorithm needs every block after some predecessor of it, so that each immediate dominator comes
// before its block and intersect's walk up the tree ends where it should. A reverse postorder of the
// real edges guarantees that. The block slice is not always one: ReversePostorder visits a structural
// fallthrough first, as upstream does, and keeps a block where the fallthrough first reached it, so a
// loop that a fallthrough reaches before its back edge sits ahead of every real predecessor it has. Over
// the slice, the fixed point then settled on too few dominators: 8 of 2,000 generated graphs disagreed
// with dominance computed as plain set intersection, among them a block every path reaches through
// three others that was dominated, the answer said, by the entry and one of them (#6v4a54x). The slice's
// order is what evaluation order and every other pass rely on, so it stays, and this pass walks the
// real edges itself.
//
// Blocks the real edges don't reach (a fallthrough's placeholder) follow the reverse postorder, in the
// slice's order, with no dominator but themselves.
//
// # The tree's children are in go/ir's order
//
// Once the fixed point settles, each block reached is appended to its immediate dominator's children
// in the depth-first preorder of the real edges from the entry, each block's edges in the order
// EachEdge names them. That is how go/ir's buildDomTree makes BasicBlock.Dominees: its step 4 walks
// the preorder of its Lengauer-Tarjan search over Succs and appends each block to its idom's children.
// Immediate dominators are unique, so the two algorithms agree on them, and the same search over the
// same edges gives the same order. A reader ported from go/ir that walks children in order and stops
// at the first thing it finds then stops at the same block.
func ComputeDominance[G Graph[F, B, P], F any, B comparable, P any](graph G, function F) *Dominance {
	blocks, preorder := realReversePostorder(graph, function)
	reached := len(preorder)
	tree := &Dominance{position: make(map[BlockId]int, len(blocks)), blocks: make([]BlockId, len(blocks))}
	for index, block := range blocks {
		tree.position[graph.Id(block)] = index
		tree.blocks[index] = graph.Id(block)
	}
	tree.immediate = make([]int, len(blocks))
	for index := range tree.immediate {
		tree.immediate[index] = -1
	}
	if reached == 0 {
		return tree
	}
	tree.immediate[0] = 0
	blocks = blocks[:reached]

	intersect := func(leftBlock, rightBlock int) int {
		left, right := leftBlock, rightBlock
		for left != right {
			for left > right {
				left = tree.immediate[left]
			}
			for right > left {
				right = tree.immediate[right]
			}
		}
		return left
	}

	for changed := true; changed; {
		changed = false
		for index := 1; index < len(blocks); index++ {
			newImmediate := -1
			for _, predecessorId := range graph.Predecessors(blocks[index]) {
				predecessorIndex, ok := tree.position[predecessorId]
				if !ok || tree.immediate[predecessorIndex] == -1 {
					continue
				}
				if newImmediate == -1 {
					newImmediate = predecessorIndex
				} else {
					newImmediate = intersect(predecessorIndex, newImmediate)
				}
			}
			if newImmediate != -1 && tree.immediate[index] != newImmediate {
				tree.immediate[index] = newImmediate
				changed = true
			}
		}
	}
	tree.collectChildren(preorder)
	return tree
}

// realReversePostorder is the function's blocks in a reverse postorder of the real edges from its entry,
// then the blocks those edges don't reach, in the block slice's order; and the ids of the blocks the
// edges reach, in the preorder of the same search, which is the order go/ir's search numbers them in.
// Fallthroughs are not edges. Exceptional edges are real ones, as everywhere in this module.
func realReversePostorder[G Graph[F, B, P], F any, B comparable, P any](graph G, function F) ([]B, []BlockId) {
	slice := graph.Blocks(function)
	visited := make(map[BlockId]bool, len(slice))
	postorder := make([]B, 0, len(slice))
	preorder := make([]BlockId, 0, len(slice))
	type frame struct {
		block      B
		successors []BlockId
		next       int
	}
	var stack []frame
	scratch := takeEdgeScratch()
	defer edgeScratchPool.Put(scratch)
	enter := func(id BlockId) {
		block, ok := graph.Block(function, id)
		if !ok || visited[id] {
			return
		}
		visited[id] = true
		preorder = append(preorder, id)
		var successors []BlockId
		for _, edge := range edgesOf(graph, block, scratch) {
			if edge.edge != Fallthrough {
				successors = append(successors, edge.successor)
			}
		}
		stack = append(stack, frame{block: block, successors: successors})
	}

	enter(graph.Entry(function))
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.next == len(top.successors) {
			postorder = append(postorder, top.block)
			stack = stack[:len(stack)-1]
			continue
		}
		next := top.successors[top.next]
		top.next++
		enter(next)
	}

	order := make([]B, 0, len(slice))
	for index := len(postorder) - 1; index >= 0; index-- {
		order = append(order, postorder[index])
	}
	for _, block := range slice {
		if !visited[graph.Id(block)] {
			order = append(order, block)
		}
	}
	return order, preorder
}

// entryPredecessors reports the entry block and its predecessors when it has any, which Graph.Entry
// rules out: Construct's lookup walks back through predecessors until a block has none, and an entry
// some edge enters can put it on a cycle that never ends.
func entryPredecessors[G Graph[F, B, P], F any, B comparable, P any](graph G, function F) (BlockId, []BlockId, bool) {
	entry := graph.Entry(function)
	block, ok := graph.Block(function, entry)
	if !ok {
		return entry, nil, false
	}
	predecessors := graph.Predecessors(block)
	return entry, predecessors, len(predecessors) > 0
}
