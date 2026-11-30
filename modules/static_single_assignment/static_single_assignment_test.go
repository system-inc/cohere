package static_single_assignment_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	ssa "github.com/system-inc/cohere/modules/static_single_assignment"
)

// The passes are tested here on an IR of the tests' own, as small as Graph allows, so the module
// proves itself without either real IR. cohere's high-level IR and its React rules test the same
// passes through cohere's adapter, and Adamic's suite through its own.

// testPlace carries a tag beside its value, standing in for what a real IR's place carries (cohere's
// effect, reactivity and range), so a test can see it ride along through renaming.
type testPlace struct {
	id  ssa.IdentifierId
	tag string
}

type testInstruction struct {
	uses, defines []testPlace
	contextStore  bool
	// result is the definition a context store's own result is, the one the verifier counts.
	result ssa.IdentifierId
	order  ssa.EvaluationOrder
}

type testEdge struct {
	to   ssa.BlockId
	kind ssa.Edge
}

type testBlock struct {
	id            ssa.BlockId
	instructions  []*testInstruction
	edges         []testEdge
	returns       bool
	predecessors  []ssa.BlockId
	phis          []*ssa.Phi[testPlace]
	terminalOrder ssa.EvaluationOrder
	placeholder   bool
}

type testIdentifier struct {
	declaration ssa.DeclarationId
	name        string
}

func newTestFunction() *testFunction {
	function := &testFunction{
		table:      map[ssa.BlockId]*testBlock{},
		next:       1,
		contextual: map[ssa.DeclarationId]bool{},
		variables:  map[string]ssa.DeclarationId{},
	}
	// Identifier 0 is never a variable's, as in both real IRs.
	function.identifiers = append(function.identifiers, testIdentifier{})
	return function
}

type testGraph struct{}

func (testGraph) Entry(function *testFunction) ssa.BlockId { return function.entry }
func (testGraph) BlockBound(function *testFunction) int {
	if function.boundUnderReported {
		return 0
	}
	return int(function.next)
}
func (testGraph) Block(function *testFunction, id ssa.BlockId) (*testBlock, bool) {
	block, ok := function.table[id]
	return block, ok
}
func (testGraph) Blocks(function *testFunction) []*testBlock { return function.blocks }

// Mutates: function the passes hand their new block order back through this setter, as through a real IR's
func (testGraph) SetBlocks(function *testFunction, blocks []*testBlock) { function.blocks = blocks }
func (testGraph) Retain(function *testFunction, keep func(ssa.BlockId) bool) {
	for id := range function.table {
		if !keep(id) {
			delete(function.table, id)
		}
	}
}
func (testGraph) Placeholder(function *testFunction, block *testBlock) *testBlock {
	placeholder := &testBlock{id: block.id, placeholder: true,
		predecessors: append([]ssa.BlockId(nil), block.predecessors...)}
	function.table[block.id] = placeholder
	return placeholder
}
func (testGraph) Id(block *testBlock) ssa.BlockId             { return block.id }
func (testGraph) Predecessors(block *testBlock) []ssa.BlockId { return block.predecessors }

// Mutates: block the passes record its recomputed predecessors through this setter, as through a real IR's
func (testGraph) SetPredecessors(block *testBlock, predecessors []ssa.BlockId) {
	block.predecessors = predecessors
}
func (testGraph) Phis(block *testBlock) []*ssa.Phi[testPlace] { return block.phis }

// Mutates: block the passes record its phis through this setter, as through a real IR's
func (testGraph) SetPhis(block *testBlock, phis []*ssa.Phi[testPlace]) { block.phis = phis }
func (testGraph) EachEdge(block *testBlock, visit func(ssa.BlockId, ssa.Edge)) {
	for _, edge := range block.edges {
		visit(edge.to, edge.kind)
	}
}
func (testGraph) EndsInReturn(block *testBlock) bool { return block.returns }
func (testGraph) ThrowsAtLastInstruction(function *testFunction, block *testBlock) bool {
	return function.throwsAtLastInstruction
}
func (testGraph) InstructionCount(function *testFunction, block *testBlock) int {
	return len(block.instructions)
}
func (testGraph) EachInstructionPlace(function *testFunction, block *testBlock, index int,
	visit func(*testPlace, ssa.Role)) {
	instruction := block.instructions[index]
	for index := range instruction.uses {
		visit(&instruction.uses[index], ssa.Use)
	}
	for index := range instruction.defines {
		visit(&instruction.defines[index], ssa.Define)
	}
}
func (testGraph) IsContextStore(function *testFunction, block *testBlock, index int) bool {
	return block.instructions[index].contextStore
}
func (testGraph) ContextStoreDefines(function *testFunction, block *testBlock, index int, place testPlace) bool {
	return place.id == block.instructions[index].result
}
func (testGraph) SetInstructionOrder(function *testFunction, block *testBlock, index int, order ssa.EvaluationOrder) {
	block.instructions[index].order = order
}
func (testGraph) EachTerminalPlace(block *testBlock, visit func(*testPlace, ssa.Role)) {
	// A test block's terminal is its edges and a return flag, which hold no place to visit.
}

// Mutates: block the passes record its terminal's evaluation order through this setter, as through a real IR's
func (testGraph) SetTerminalOrder(block *testBlock, order ssa.EvaluationOrder) {
	block.terminalOrder = order
}
func (testGraph) Parameters(function *testFunction) []testPlace { return function.parameters }
func (testGraph) Returns(function *testFunction) *testPlace     { return function.returns }
func (testGraph) Declaration(function *testFunction, id ssa.IdentifierId) ssa.DeclarationId {
	return function.identifiers[id].declaration
}
func (testGraph) Contextual(function *testFunction, declaration ssa.DeclarationId) bool {
	return function.contextual[declaration]
}

// Mutates: function construction mints each renamed value through this, which records it in the test function's table
func (testGraph) Mint(function *testFunction, original ssa.IdentifierId) ssa.IdentifierId {
	source := function.identifiers[original]
	id := ssa.IdentifierId(len(function.identifiers))
	function.identifiers = append(function.identifiers, source)
	return id
}
func (testGraph) Named(function *testFunction, id ssa.IdentifierId) bool {
	return function.identifiers[id].name != ""
}
func (testGraph) PlaceString(function *testFunction, id ssa.IdentifierId) string {
	return fmt.Sprintf("%s$%d", function.identifiers[id].name, id)
}
func (testGraph) IdentifierOf(place testPlace) ssa.IdentifierId { return place.id }
func (testGraph) WithIdentifier(place testPlace, id ssa.IdentifierId) testPlace {
	place.id = id
	return place
}

// finalize and construct are the sequence both real IRs run.
func finalize(function *testFunction) {
	ssa.ReversePostorder(testGraph{}, function)
	ssa.MarkPredecessors(testGraph{}, function)
	ssa.MarkEvaluationOrder(testGraph{}, function)
}

func construct(test *testing.T, function *testFunction) {
	test.Helper()
	finalize(function)
	ssa.Construct(testGraph{}, function)
	if violations := ssa.VerifyStaticSingleAssignment(testGraph{}, function); len(violations) != 0 {
		test.Fatalf("not in single assignment form: %v", violations)
	}
}

// goTo adds a real edge from one block to each of the others.
//
// Mutates: from a test builds its function by adding edges to the blocks it made
func goTo(from *testBlock, to ...*testBlock) {
	for _, block := range to {
		from.edges = append(from.edges, testEdge{to: block.id, kind: ssa.Real})
	}
}

// TestDiamondPlacesOnePhiAtTheJoin: x is written before an if and on one arm, so the join merges two
// values, and the read after it names the phi.
func TestDiamondPlacesOnePhiAtTheJoin(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, left, right, join := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	function.define(entry, "x")
	function.define(left, "x")
	read := function.use(join, "x")
	goTo(entry, left, right)
	goTo(left, join)
	goTo(right, join)

	construct(test, function)

	if len(join.phis) != 1 {
		test.Fatalf("join has %d phis, want 1", len(join.phis))
	}
	phi := join.phis[0]
	if got := ssa.PhiOperandsInOrder(phi); !slices.Equal(got, []ssa.BlockId{left.id, right.id}) {
		test.Errorf("operands from %v, want [%d %d]", got, left.id, right.id)
	}
	if read.uses[0].id != phi.Place.id {
		test.Errorf("the read after the join names $%d, want the phi's $%d", read.uses[0].id, phi.Place.id)
	}
	if left.instructions[0].defines[0].id == entry.instructions[0].defines[0].id {
		test.Errorf("the two writes of x share a value")
	}
	// The place's other fields ride along on the phi and its operands.
	for _, operand := range phi.Operands {
		if operand.Place.tag != "x" {
			test.Errorf("operand from bb%d lost its tag: %+v", operand.Predecessor, operand.Place)
		}
	}
	if phi.Place.tag != "x" {
		test.Errorf("phi lost its tag: %+v", phi.Place)
	}
}

// TestLoopPhiTakesTheBackEdge: i is written before a loop and in its body, so the header merges the
// entry's value with the back edge's, an incomplete phi filled when the body is sealed.
// TestConstructionReachesBlocksPastTheBound builds the diamond with BlockBound answering zero: the builder's
// per-block state, dense by BlockId, grows to each block it meets rather than reading past its end.
func TestConstructionReachesBlocksPastTheBound(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	function.boundUnderReported = true
	entry, left, right, join := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	function.define(entry, "x")
	function.define(left, "x")
	read := function.use(join, "x")
	goTo(entry, left, right)
	goTo(left, join)
	goTo(right, join)

	construct(test, function)

	if len(join.phis) != 1 {
		test.Fatalf("join has %d phis, want 1", len(join.phis))
	}
	if read.uses[0].id != join.phis[0].Place.id {
		test.Errorf("the read after the join names $%d, want the phi's $%d", read.uses[0].id,
			join.phis[0].Place.id)
	}
}

func TestLoopPhiTakesTheBackEdge(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, header, body, exit := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	function.define(entry, "i")
	headerRead := function.use(header, "i")
	function.define(body, "i")
	after := function.use(exit, "i")
	goTo(entry, header)
	goTo(header, body, exit)
	goTo(body, header)

	construct(test, function)

	if len(header.phis) != 1 {
		test.Fatalf("header has %d phis, want 1", len(header.phis))
	}
	phi := header.phis[0]
	if got := phi.Operands.At(body.id).id; got != body.instructions[0].defines[0].id {
		test.Errorf(
			"the back edge's operand is $%d, want the body's write $%d",
			got,
			body.instructions[0].defines[0].id,
		)
	}
	if headerRead.uses[0].id != phi.Place.id || after.uses[0].id != phi.Place.id {
		test.Errorf("reads in and after the loop don't name the header's phi")
	}
}

// TestLoopThatNeverWritesLeavesNoPhi: the header's incomplete phi takes the entry's value and its own
// result, which is redundant, and elimination removes it and rewrites its reads.
func TestLoopThatNeverWritesLeavesNoPhi(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, header, body, exit := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	function.define(entry, "i")
	headerRead := function.use(header, "i")
	function.use(body, "i")
	goTo(entry, header)
	goTo(header, body, exit)
	goTo(body, header)

	construct(test, function)

	if len(header.phis) != 0 {
		test.Fatalf("header kept %d phis, want none", len(header.phis))
	}
	if want := entry.instructions[0].defines[0].id; headerRead.uses[0].id != want {
		test.Errorf("the loop's read names $%d, want the entry's write $%d", headerRead.uses[0].id, want)
	}
}

// TestUnreachableBlockIsDropped: a block no edge reaches leaves the slice and the table.
func TestUnreachableBlockIsDropped(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, exit, orphan := function.block(), function.block(), function.block()
	function.entry = entry.id
	goTo(entry, exit)
	goTo(orphan, exit)

	finalize(function)

	for _, block := range function.blocks {
		if block.id == orphan.id {
			test.Fatalf("the unreachable block is still in the slice")
		}
	}
	if _, ok := (testGraph{}).Block(function, orphan.id); ok {
		test.Errorf("the unreachable block is still in the table")
	}
	if !slices.Equal(exit.predecessors, []ssa.BlockId{entry.id}) {
		test.Errorf("exit's predecessors are %v, want only the entry", exit.predecessors)
	}
}

// TestFallthroughNothingReachesBecomesAPlaceholder: a structured terminal names a continuation no
// real edge reaches, so it stays, empty, and is nobody's successor.
func TestFallthroughNothingReachesBecomesAPlaceholder(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, body, continuation := function.block(), function.block(), function.block()
	function.entry = entry.id
	entry.edges = []testEdge{{to: continuation.id, kind: ssa.Fallthrough}, {to: body.id, kind: ssa.Real}}
	body.returns = true

	finalize(function)

	var kept *testBlock
	for _, block := range function.blocks {
		if block.id == continuation.id {
			kept = block
		}
	}
	if kept == nil || !kept.placeholder {
		test.Fatalf("the fallthrough is %+v, want a placeholder in the slice", kept)
	}
	if len(kept.predecessors) != 0 {
		test.Errorf("a fallthrough made a predecessor: %v", kept.predecessors)
	}
	if !slices.Equal(body.predecessors, []ssa.BlockId{entry.id}) {
		test.Errorf("body's predecessors are %v", body.predecessors)
	}
}

// TestContextStoreReusesItsDefinition: a binding a closure captures is defined once, and a second
// store to it in the same block names the same value, which the verifier accepts on the store's own
// result alone.
func TestContextStoreReusesItsDefinition(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry := function.block()
	function.entry = entry.id
	first := function.define(entry, "n")
	first.contextStore = true
	function.contextual[function.variables["n"]] = true
	second := function.define(entry, "n")
	second.contextStore = true

	construct(test, function)

	if first.defines[0].id != second.defines[0].id {
		test.Errorf("the context stores define $%d and $%d, want one value", first.defines[0].id, second.defines[0].id)
	}
}

// TestExceptionalEdgeIsAnEdge: MayThrow's handler is reached by an exceptional edge, which is a predecessor
// like any other. One graph, asked under both answers to ThrowsAtLastInstruction: where the block throws at
// its last instruction, as Adamic's do, the edge leaves before that instruction's own definition, so the
// handler reads x as written before the throw, x$1, never x$2, which the throwing instruction makes only if
// it doesn't throw (#2yz9ra9, #js7tdfg). Where it doesn't, as cohere's IRs answer, the handler takes the
// block's final answer, x$2. The continuation, reached by the Real edge, reads x$2 under both.
func TestExceptionalEdgeIsAnEdge(test *testing.T) {
	test.Parallel()
	for _, throwsAtLastInstruction := range []bool{true, false} {
		function := newTestFunction()
		function.throwsAtLastInstruction = throwsAtLastInstruction
		entry, next, handler := function.block(), function.block(), function.block()
		function.entry = entry.id
		before := function.define(entry, "x")
		throwing := function.define(entry, "x")
		read := function.use(handler, "x")
		after := function.use(next, "x")
		entry.edges = []testEdge{{to: next.id, kind: ssa.Real}, {to: handler.id, kind: ssa.Exceptional}}

		construct(test, function)

		if !slices.Equal(handler.predecessors, []ssa.BlockId{entry.id}) {
			test.Fatalf("the handler's predecessors are %v, want the throwing block", handler.predecessors)
		}
		want := throwing.defines[0].id
		if throwsAtLastInstruction {
			want = before.defines[0].id
		}
		if got := read.uses[0].id; got != want {
			test.Errorf("throwing at the last instruction %t, the handler reads $%d, want $%d (before $%d, "+
				"the throw's own $%d)", throwsAtLastInstruction, got, want, before.defines[0].id,
				throwing.defines[0].id)
		}
		if got, want := after.uses[0].id, throwing.defines[0].id; got != want {
			test.Errorf("throwing at the last instruction %t, the continuation reads $%d, want the throw's "+
				"write $%d", throwsAtLastInstruction, got, want)
		}
	}
}

// TestVerifierCatchesAThrowEdgeSharingItsContinuation: a block that throws at its last instruction and goes
// on to one block by both its Real and its Exceptional edge gives that block one operand, which can't carry
// the throw and its absence, so the verifier reports it, once. Under no, the shape is an ordinary edge pair
// and nothing is reported.
func TestVerifierCatchesAThrowEdgeSharingItsContinuation(test *testing.T) {
	test.Parallel()
	for _, throwsAtLastInstruction := range []bool{true, false} {
		function := newTestFunction()
		function.throwsAtLastInstruction = throwsAtLastInstruction
		entry, both := function.block(), function.block()
		function.entry = entry.id
		function.define(entry, "x")
		function.use(both, "x")
		entry.edges = []testEdge{{to: both.id, kind: ssa.Real}, {to: both.id, kind: ssa.Exceptional}}
		finalize(function)
		ssa.Construct(testGraph{}, function)

		var shared []ssa.StaticSingleAssignmentViolation
		for _, violation := range ssa.VerifyStaticSingleAssignment(testGraph{}, function) {
			if violation.Kind == ssa.StaticSingleAssignmentViolationThrowEdgeSharesContinuation {
				shared = append(shared, violation)
			}
		}
		if throwsAtLastInstruction && (len(shared) != 1 || shared[0].Block != entry.id) {
			test.Errorf("a throw sharing its continuation read as %v, want one violation at bb%d", shared, entry.id)
		}
		if !throwsAtLastInstruction && len(shared) != 0 {
			test.Errorf("under no, the edge pair read as %v, want nothing", shared)
		}
	}
}

// TestHandlerReadsWhatTheThrowingBlockWasHanded: the throwing instruction is the block's only write of x,
// so what the handler is owed is x on entry to the block. That is a phi at the join the block sits after,
// looked up only when the handler reads it, and the throwing block's own read after its write names the
// write, not the phi.
func TestHandlerReadsWhatTheThrowingBlockWasHanded(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	function.throwsAtLastInstruction = true
	entry, left, right, join := function.block(), function.block(), function.block(), function.block()
	next, handler := function.block(), function.block()
	function.entry = entry.id
	function.define(left, "x")
	function.define(right, "x")
	throwing := function.define(join, "x")
	read := function.use(handler, "x")
	after := function.use(next, "x")
	goTo(entry, left, right)
	goTo(left, join)
	goTo(right, join)
	join.edges = []testEdge{{to: next.id, kind: ssa.Real}, {to: handler.id, kind: ssa.Exceptional}}

	construct(test, function)

	if len(join.phis) != 1 {
		test.Fatalf("the join has %d phis, want the one the handler's read needs", len(join.phis))
	}
	if got, want := read.uses[0].id, join.phis[0].Place.id; got != want {
		test.Errorf("the handler reads $%d, want x on entry to the throwing block, its phi $%d", got, want)
	}
	if got, want := after.uses[0].id, throwing.defines[0].id; got != want {
		test.Errorf("the continuation reads $%d, want the throwing instruction's write $%d", got, want)
	}
}

// TestAThrowsWriteReachesAJoinAfterIt: the throwing block's continuation is a join, also reached straight
// from the entry, so its phi takes the throw's write on the edge from the throwing block. The verifier
// holds that write from the top of the continuation, and the phi's operand on that one edge is the edge
// that carries it, which is clean, as construct's own verification requires.
func TestAThrowsWriteReachesAJoinAfterIt(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	function.throwsAtLastInstruction = true
	entry, throwingBlock, join, handler := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	written := function.define(entry, "x")
	throwing := function.define(throwingBlock, "x")
	read := function.use(join, "x")
	goTo(entry, throwingBlock, join)
	throwingBlock.edges = []testEdge{{to: join.id, kind: ssa.Real}, {to: handler.id, kind: ssa.Exceptional}}

	construct(test, function)

	if len(join.phis) != 1 || read.uses[0].id != join.phis[0].Place.id {
		test.Fatalf("the join's read names $%d and it has %d phis, want its one phi", read.uses[0].id, len(join.phis))
	}
	operands := join.phis[0].Operands
	if operands.At(throwingBlock.id).id != throwing.defines[0].id || operands.At(entry.id).id != written.defines[0].id {
		test.Errorf("the join's phi takes $%d from the throwing block and $%d from the entry, want $%d and $%d",
			operands.At(throwingBlock.id).id, operands.At(entry.id).id, throwing.defines[0].id, written.defines[0].id)
	}
}

// TestVerifierCatchesAHandlerReadingTheThrowsOwnWrite: the throwing instruction's definition holds from the
// top of its continuation, so a handler naming it reads a value the throw never made, which the verifier
// reports, as it reports any use its definition doesn't reach. The continuation's read of it is clean.
func TestVerifierCatchesAHandlerReadingTheThrowsOwnWrite(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	function.throwsAtLastInstruction = true
	entry, next, handler := function.block(), function.block(), function.block()
	function.entry = entry.id
	throwing := function.define(entry, "x")
	read := function.use(handler, "x")
	after := function.use(next, "x")
	entry.edges = []testEdge{{to: next.id, kind: ssa.Real}, {to: handler.id, kind: ssa.Exceptional}}
	finalize(function)
	after.uses[0] = throwing.defines[0]
	if violations := ssa.VerifyStaticSingleAssignment(testGraph{}, function); len(violations) != 0 {
		test.Fatalf("the continuation reading the throw's write read as %v, want no violation", violations)
	}

	read.uses[0] = throwing.defines[0]

	violations := ssa.VerifyStaticSingleAssignment(testGraph{}, function)
	if len(violations) != 1 || violations[0].Kind != ssa.StaticSingleAssignmentViolationUseNotDominated ||
		violations[0].Block != handler.id {
		test.Errorf("the handler reading the throw's own write read as %v, want one undominated use in bb%d",
			violations, handler.id)
	}
}

// TestEvaluationOrderFollowsTheSlice: instructions and terminals are numbered from 1 in reverse
// postorder, with nothing left at zero.
func TestEvaluationOrderFollowsTheSlice(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, exit := function.block(), function.block()
	function.entry = entry.id
	function.define(entry, "a")
	function.use(exit, "a")
	goTo(entry, exit)

	finalize(function)

	var orders []ssa.EvaluationOrder
	for _, block := range function.blocks {
		for _, instruction := range block.instructions {
			orders = append(orders, instruction.order)
		}
		orders = append(orders, block.terminalOrder)
	}
	if !slices.Equal(orders, []ssa.EvaluationOrder{1, 2, 3, 4}) {
		test.Errorf("orders are %v, want [1 2 3 4]", orders)
	}
}

// TestVerifierCatchesAnUndominatedUse: a hand-broken function, a read on one arm of a diamond naming
// a value written on the other, is a violation, so a clean result elsewhere is a real one.
func TestVerifierCatchesAnUndominatedUse(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, left, right := function.block(), function.block(), function.block()
	function.entry = entry.id
	write := function.define(left, "x")
	read := function.use(right, "x")
	read.uses[0].id = write.defines[0].id
	goTo(entry, left, right)
	finalize(function)

	violations := ssa.VerifyStaticSingleAssignment(testGraph{}, function)
	if len(violations) != 1 || violations[0].Kind != ssa.StaticSingleAssignmentViolationUseNotDominated {
		test.Fatalf("violations are %v, want one undominated use", violations)
	}
	statistics := ssa.CollectStaticSingleAssignmentStatistics(testGraph{}, function)
	if statistics.Uses != 1 || statistics.NamedValues != 1 {
		test.Errorf("statistics are %+v, want one use and one named value", statistics)
	}
}

// TestAnEntryWithPredecessorsIsReportedAndRefused: an edge into the entry breaks Graph.Entry's rule.
// VerifyStaticSingleAssignment says so, and Construct refuses with a panic that names the block. Without the
// refusal, the read of x in blockC, which nothing defines, looks back through blockB, blockA and the entry, each
// with one sealed predecessor, and around again until the stack runs out.
func TestAnEntryWithPredecessorsIsReportedAndRefused(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, blockA, blockB, blockC := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	function.use(blockC, "x")
	goTo(entry, blockA)
	goTo(blockA, blockB)
	goTo(blockB, entry, blockC)
	finalize(function)

	violations := ssa.VerifyStaticSingleAssignment(testGraph{}, function)
	if len(violations) == 0 ||
		violations[0].Kind != ssa.StaticSingleAssignmentViolationEntryHasPredecessors ||
		violations[0].Block != entry.id {
		test.Fatalf("violations are %v, want the entry's predecessors first", violations)
	}

	refusal := func() (message string) {
		defer func() {
			message = fmt.Sprint(recover())
		}()
		ssa.Construct(testGraph{}, function)
		return "no refusal"
	}()
	if want := fmt.Sprintf(
		"the entry block bb%d has predecessors [%d]",
		entry.id,
		blockB.id,
	); !strings.Contains(refusal, want) {
		test.Fatalf("Construct gives %q, want a refusal naming %q", refusal, want)
	}
}

// blockIds is the blocks' ids, in order, for comparing with what Dominance answers.
func blockIds(blocks ...*testBlock) []ssa.BlockId {
	var ids []ssa.BlockId
	for _, block := range blocks {
		ids = append(ids, block.id)
	}
	return ids
}

// phiIds is every phi's result in the function, block by block in the slice's order.
func phiIds(function *testFunction) []ssa.IdentifierId {
	var ids []ssa.IdentifierId
	for _, block := range function.blocks {
		for _, phi := range block.phis {
			ids = append(ids, phi.Place.id)
		}
	}
	return ids
}

// handPhi is a phi built without construction, its operands from predecessors 1, 2 and on, for a test
// that hands EliminateRedundantPhis a web of phis no small graph makes.
func handPhi(place testPlace, operands ...testPlace) *ssa.Phi[testPlace] {
	phi := &ssa.Phi[testPlace]{Place: place}
	for index, operand := range operands {
		phi.Operands.Set(ssa.BlockId(index+1), operand)
	}
	return phi
}

// TestIrreducibleLoopWithOneValueLeavesNoPhi: the entry branches into a cycle at two blocks, blockA and
// blockB, and x is written only before it. Construction places a phi in each, each naming the entry's x
// and the other's phi, so neither is trivial. Together they hold only the entry's x, and the strongly
// connected step collapses them to it (Braun et al., Figure 5).
func TestIrreducibleLoopWithOneValueLeavesNoPhi(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, blockA, blockB, exit := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	initial := function.define(entry, "x")
	reads := []*testInstruction{function.use(blockA, "x"), function.use(blockB, "x"), function.use(exit, "x")}
	goTo(entry, blockA, blockB)
	goTo(blockA, blockB, exit)
	goTo(blockB, blockA)

	construct(test, function)

	if phis := phiIds(function); len(phis) != 0 {
		test.Errorf("the cycle kept phis %v, want none", phis)
	}
	for _, read := range reads {
		if read.uses[0].id != initial.defines[0].id {
			test.Errorf("a read names $%d, want the entry's write $%d", read.uses[0].id, initial.defines[0].id)
		}
	}
}

// TestIrreducibleLoopWithTwoValuesKeepsBothPhis: the same cycle, entered with x written differently on
// each way in, so each entry's phi is a real merge and both stay.
func TestIrreducibleLoopWithTwoValuesKeepsBothPhis(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, left, right := function.block(), function.block(), function.block()
	blockA, blockB, exit := function.block(), function.block(), function.block()
	function.entry = entry.id
	fromLeft := function.define(left, "x")
	fromRight := function.define(right, "x")
	readA, readB := function.use(blockA, "x"), function.use(blockB, "x")
	function.use(exit, "x")
	goTo(entry, left, right)
	goTo(left, blockA)
	goTo(right, blockB)
	goTo(blockA, blockB, exit)
	goTo(blockB, blockA)

	construct(test, function)

	if len(blockA.phis) != 1 || len(blockB.phis) != 1 {
		test.Fatalf("blockA has %d phis and blockB %d, want one each", len(blockA.phis), len(blockB.phis))
	}
	if got := blockA.phis[0].Operands.At(left.id).id; got != fromLeft.defines[0].id {
		test.Errorf("blockA's phi takes $%d from the left, want $%d", got, fromLeft.defines[0].id)
	}
	if got := blockB.phis[0].Operands.At(right.id).id; got != fromRight.defines[0].id {
		test.Errorf("blockB's phi takes $%d from the right, want $%d", got, fromRight.defines[0].id)
	}
	if readA.uses[0].id != blockA.phis[0].Place.id || readB.uses[0].id != blockB.phis[0].Place.id {
		test.Errorf("the reads in the cycle don't name their block's phi")
	}
}

// TestNestedLoopWithTwoValuesKeepsItsCycleOfPhis: reducible flow can make a cycle of phis too. The outer
// header's phi takes the inner header's from the latch, and the inner header's takes the outer's and the
// body's write, so the two form a component whose outside values are the entry's i and the body's. Both
// stay, as they did before the strongly connected step.
func TestNestedLoopWithTwoValuesKeepsItsCycleOfPhis(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, outer, inner := function.block(), function.block(), function.block()
	body, latch, exit := function.block(), function.block(), function.block()
	function.entry = entry.id
	initial := function.define(entry, "i")
	function.use(outer, "i")
	function.use(inner, "i")
	written := function.define(body, "i")
	function.use(exit, "i")
	goTo(entry, outer)
	goTo(outer, inner, exit)
	goTo(inner, body, latch)
	goTo(body, inner)
	goTo(latch, outer)

	construct(test, function)

	if len(outer.phis) != 1 || len(inner.phis) != 1 {
		test.Fatalf("the outer header has %d phis and the inner %d, want one each", len(outer.phis), len(inner.phis))
	}
	outerPhi, innerPhi := outer.phis[0], inner.phis[0]
	if outerPhi.Operands.At(entry.id).id != initial.defines[0].id ||
		outerPhi.Operands.At(latch.id).id != innerPhi.Place.id {
		test.Errorf("the outer header's phi is %+v, want the entry's i and the inner header's phi", outerPhi.Operands)
	}
	if innerPhi.Operands.At(outer.id).id != outerPhi.Place.id ||
		innerPhi.Operands.At(body.id).id != written.defines[0].id {
		test.Errorf("the inner header's phi is %+v, want the outer header's phi and the body's i", innerPhi.Operands)
	}
}

// TestComponentRecursesIntoItsInnerPhis is Braun et al.'s Figure 6. phi1 to phi4 form one component with
// two values from outside, phi0 and plus, so phi1 and phi2, which take them, are real merges. phi3 and
// phi4 take only each other and phi2: the inner component, which the recursion collapses to phi2.
// phi0's component is phi0 alone, and stays. The phis kept stay in the order they were in.
func TestComponentRecursesIntoItsInnerPhis(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, head, loop, exit := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	x, y, plus := function.define(entry, "x"), function.define(entry, "y"), function.define(loop, "plus")
	phi0, phi1, phi2 := function.value("v"), function.value("v"), function.value("v")
	phi3, phi4 := function.value("v"), function.value("v")
	head.phis = []*ssa.Phi[testPlace]{handPhi(phi0, x.defines[0], y.defines[0])}
	loop.phis = []*ssa.Phi[testPlace]{
		handPhi(phi1, phi0, phi4),
		handPhi(phi2, phi1, plus.defines[0]),
		handPhi(phi3, phi2, phi4),
		handPhi(phi4, phi3, phi2),
	}
	read := &testInstruction{uses: []testPlace{phi3, phi4}}
	exit.instructions = append(exit.instructions, read)

	ssa.EliminateRedundantPhis(testGraph{}, function)

	if got, want := phiIds(function), []ssa.IdentifierId{phi0.id, phi1.id, phi2.id}; !slices.Equal(got, want) {
		test.Fatalf("the phis kept are %v, want %v", got, want)
	}
	if got := loop.phis[0].Operands.At(2).id; got != phi2.id {
		test.Errorf("phi1's operand from phi4 is $%d, want phi2's $%d", got, phi2.id)
	}
	if read.uses[0].id != phi2.id || read.uses[1].id != phi2.id {
		test.Errorf("the reads of phi3 and phi4 name $%d and $%d, want phi2's $%d",
			read.uses[0].id, read.uses[1].id, phi2.id)
	}
}

// TestCollapsedComponentLeavesATrivialPhiForTheTrivialRule: phiA and phiB form a component holding only
// x, and phiC merges x with phiA. phiC isn't trivial until the component collapses, and then it is, so
// the trivial rule has to run again after the strongly connected step.
func TestCollapsedComponentLeavesATrivialPhiForTheTrivialRule(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, loop, exit := function.block(), function.block(), function.block()
	function.entry = entry.id
	x := function.define(entry, "x")
	phiA, phiB, phiC := function.value("x"), function.value("x"), function.value("x")
	loop.phis = []*ssa.Phi[testPlace]{handPhi(phiA, x.defines[0], phiB), handPhi(phiB, x.defines[0], phiA)}
	exit.phis = []*ssa.Phi[testPlace]{handPhi(phiC, x.defines[0], phiA)}
	read := &testInstruction{uses: []testPlace{phiC}}
	exit.instructions = append(exit.instructions, read)

	ssa.EliminateRedundantPhis(testGraph{}, function)

	if phis := phiIds(function); len(phis) != 0 {
		test.Errorf("the phis kept are %v, want none", phis)
	}
	if read.uses[0].id != x.defines[0].id {
		test.Errorf("the read of phiC names $%d, want x's $%d", read.uses[0].id, x.defines[0].id)
	}
}

// TestATerminalNamingABlockTwiceSealsItOnce: the entry's terminal names the loop header twice, as a
// MaybeThrow whose continuation is its handler or a switch with two cases on one block would. The entry is
// one predecessor of the header, so the header stays unsealed until its latch is walked, and the header's
// phi takes the latch's write. Counting the entry twice sealed the header before the latch, and the phi
// read the latch's value before the latch had one (#mv39hpt).
func TestATerminalNamingABlockTwiceSealsItOnce(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, header, latch, exit := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	function.define(entry, "i")
	headerRead := function.use(header, "i")
	write := function.define(latch, "i")
	function.use(exit, "i")
	goTo(entry, header, header)
	goTo(header, latch, exit)
	goTo(latch, header)

	construct(test, function)

	if got, want := header.predecessors, blockIds(entry, latch); !slices.Equal(got, want) {
		test.Fatalf("the header's predecessors are %v, want %v, each once", got, want)
	}
	if len(header.phis) != 1 {
		test.Fatalf("the header has %d phis, want 1", len(header.phis))
	}
	phi := header.phis[0]
	if got := phi.Operands.At(latch.id).id; got != write.defines[0].id {
		test.Errorf("the latch's operand is $%d, want the latch's write $%d", got, write.defines[0].id)
	}
	if headerRead.uses[0].id != phi.Place.id {
		test.Errorf("the header's read names $%d, want its phi $%d", headerRead.uses[0].id, phi.Place.id)
	}
}

// TestVerifierCatchesPredecessorsTheEdgesDontGive: a block listing a predecessor twice, or one no edge comes
// from, is reported, since construction counts the list to seal a block and a phi takes an operand per entry.
func TestVerifierCatchesPredecessorsTheEdgesDontGive(test *testing.T) {
	test.Parallel()
	for _, extra := range []string{"twice", "without an edge"} {
		function := newTestFunction()
		entry, middle, join := function.block(), function.block(), function.block()
		function.entry = entry.id
		goTo(entry, middle, join)
		goTo(middle, join)
		finalize(function)
		if violations := ssa.VerifyStaticSingleAssignment(testGraph{}, function); len(violations) != 0 {
			test.Fatalf("before the change, %v", violations)
		}
		switch extra {
		case "twice":
			join.predecessors = append(join.predecessors, entry.id)
		case "without an edge":
			middle.predecessors = append(middle.predecessors, join.id)
		}
		violations := ssa.VerifyStaticSingleAssignment(testGraph{}, function)
		if len(violations) != 1 || violations[0].Kind != ssa.StaticSingleAssignmentViolationPredecessorsDisagree {
			test.Errorf("a predecessor listed %s read as %v, want one disagreement", extra, violations)
		}
	}
}

// TestACollapsedComponentResolvesTheNextComponentsOperand: componentA holds only x and collapses to it, and
// componentB's outside values are x and componentA's phiA1. The step visits componentA first, since componentB
// uses it, and reads phiA1 through its collapse as x, so componentB holds one value too and collapses in the
// same pass. Read as itself, phiA1 would be a second value and componentB would wait for another round, which
// EliminateRedundantPhis's fixed point gives it, so this runs the step once, alone.
func TestACollapsedComponentResolvesTheNextComponentsOperand(test *testing.T) {
	test.Parallel()
	function := newTestFunction()
	entry, loopA, loopB, exit := function.block(), function.block(), function.block(), function.block()
	function.entry = entry.id
	x := function.define(entry, "x")
	phiA1, phiA2 := function.value("x"), function.value("x")
	phiB1, phiB2 := function.value("x"), function.value("x")
	loopA.phis = []*ssa.Phi[testPlace]{handPhi(phiA1, x.defines[0], phiA2), handPhi(phiA2, x.defines[0], phiA1)}
	loopB.phis = []*ssa.Phi[testPlace]{handPhi(phiB1, phiA1, phiB2), handPhi(phiB2, x.defines[0], phiB1)}
	read := &testInstruction{uses: []testPlace{phiB1, phiB2}}
	exit.instructions = append(exit.instructions, read)

	if !ssa.EliminateRedundantComponentsOnceForTest(testGraph{}, function) {
		test.Fatal("the step collapsed nothing")
	}

	if phis := phiIds(function); len(phis) != 0 {
		test.Errorf("one pass kept the phis %v, want none", phis)
	}
	if read.uses[0].id != x.defines[0].id || read.uses[1].id != x.defines[0].id {
		test.Errorf("the reads of phiB1 and phiB2 name $%d and $%d, want x's $%d",
			read.uses[0].id, read.uses[1].id, x.defines[0].id)
	}
}
