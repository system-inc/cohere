package nexus

import (
	"math"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationNever is a place no file reaches.
const callerDataMutationNever = math.MaxInt

// callerDataMutationMentions are the places that read a name, and what is known of all those before one of them and all
// from one on. Many calls may each hand over the one name, `query = addFilter(query);`, and each asks about every other
// place that reads it, so asking them one by one would cost the square of their number.
type callerDataMutationMentions struct {
	symbol *ast.Symbol
	reads  []*ast.Node
	places map[*ast.Node]int
	// before[index] is of the reads that stand before the one at index, and after[index] of that one and all after it.
	before []callerDataMutationStretch
	after  []callerDataMutationStretch
}

// callerDataMutationStretch is a run of reads. isOne says they all stand in one function, which is nil for the module,
// from and until are the places between which none of them can show a change (harmlessBetween), and end is where the
// last of them ends.
type callerDataMutationStretch struct {
	isOne    bool
	function *ast.Node
	from     int
	until    int
	end      int
}

// callerDataMutationStretched is a stretch and one read more, the first of it where isFirst says so, which can't show a
// change between from and until.
func callerDataMutationStretched(
	stretch callerDataMutationStretch,
	mention *ast.Node,
	from int,
	until int,
	isFirst bool,
) callerDataMutationStretch {
	function := ast.GetContainingFunction(mention)
	if isFirst {
		return callerDataMutationStretch{true, function, from, until, mention.End()}
	}
	return callerDataMutationStretch{
		isOne:    stretch.isOne && stretch.function == function,
		function: function,
		from:     max(stretch.from, from),
		until:    min(stretch.until, until),
		end:      max(stretch.end, mention.End()),
	}
}

// callerDataMutationMentionsIn is what is known of the places that read a name, worked out on the first ask.
func callerDataMutationMentionsIn(only callerDataMutationOnlyNew, symbol *ast.Symbol) *callerDataMutationMentions {
	if known := only.helpers.mentions[symbol]; known != nil {
		return known
	}
	mentions := &callerDataMutationMentions{symbol: symbol, places: map[*ast.Node]int{}}
	for _, mention := range callerDataMutationMentionsOf(only.ruleContext, symbol) {
		// A plain write of the name shows nothing of what it held.
		if type_checking.AssignedValue(mention) == nil {
			mentions.places[mention] = len(mentions.reads)
			mentions.reads = append(mentions.reads, mention)
		}
	}
	count := len(mentions.reads)
	mentions.before = make([]callerDataMutationStretch, count+1)
	mentions.after = make([]callerDataMutationStretch, count+1)
	for index, mention := range mentions.reads {
		from, until := only.harmlessBetween(mention, symbol)
		mentions.before[index+1] = callerDataMutationStretched(
			mentions.before[index],
			mention,
			from,
			until,
			index == 0,
		)
	}
	for index, mention := range slices.Backward(mentions.reads) {
		// What stands after a call is asked for its function and its end alone.
		mentions.after[index] = callerDataMutationStretched(
			mentions.after[index+1],
			mention,
			0,
			callerDataMutationNever,
			index == count-1,
		)
	}
	only.helpers.mentions[symbol] = mentions
	return mentions
}

// areHarmless says whether no place that reads the name, other than name, can show anybody what call changes
// (callerDataMutationOnlyNew.isHarmless). Where call hands name over, those before it and those after it are answered
// for together, and only those within it one by one.
func (mentions *callerDataMutationMentions) areHarmless(
	only callerDataMutationOnlyNew,
	name *ast.Node,
	call *ast.Node,
) bool {
	isShown := func(mention *ast.Node) bool {
		return mention != name && !only.isHarmless(mention, call, mentions.symbol)
	}
	index, isRead := mentions.places[name]
	if !isRead || !ast.IsNodeDescendantOf(name, call) || callerDataMutationIsReturned(call) {
		// Which of them the function comes to before it goes out by call is each one's to say.
		return !slices.ContainsFunc(mentions.reads, isShown)
	}
	first, last := index, index+1
	for first > 0 && ast.IsNodeDescendantOf(mentions.reads[first-1], call) {
		first--
	}
	for last < len(mentions.reads) && ast.IsNodeDescendantOf(mentions.reads[last], call) {
		last++
	}
	if slices.ContainsFunc(mentions.reads[first:last], isShown) {
		return false
	}
	function := ast.GetContainingFunction(call)
	if before := mentions.before[first]; first > 0 &&
		(!before.isOne || before.function != function || before.from > call.Pos() || call.End() > before.until) {
		return false
	}
	if last == len(mentions.reads) {
		return true
	}
	// After call the name has to hold call's own answer, and in the same function it does as far as call must have
	// given one.
	after := mentions.after[last]
	if !only.isTakenBack(call, mentions.symbol) || after.end > callerDataMutationAnsweredUntil(call) {
		return false
	}
	return after.isOne && after.function == function || !slices.ContainsFunc(mentions.reads[last:], isShown)
}

// callerDataMutationMentionsOf is every place in the file that reads or writes a variable's value, a type that names it
// left out, since that's gone when the code runs. The file's names are found in one walk, on the first ask, and the
// variable each mention of one spelling reads on the first ask for that spelling. A name such as `items` may be that of
// a hundred variables, and asking every mention of it again for each would cost the square.
func callerDataMutationMentionsOf(ruleContext rule.Context, symbol *ast.Symbol) []*ast.Node {
	type mentioned struct {
		spelled   map[string][]*ast.Node
		variables map[string]map[*ast.Symbol][]*ast.Node
	}
	inFile := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/mentions",
		func() mentioned {
			names := map[string][]*ast.Node{}
			var visit ast.Visitor
			visit = func(node *ast.Node) bool {
				if node.Kind == ast.KindIdentifier && reference.IsValueReference(node) {
					names[node.Text()] = append(names[node.Text()], node)
				}
				return node.ForEachChild(visit)
			}
			ruleContext.SourceFile.AsNode().ForEachChild(visit)
			return mentioned{names, map[string]map[*ast.Symbol][]*ast.Node{}}
		})
	variables, isKnown := inFile.variables[symbol.Name()]
	if !isKnown {
		variables = map[*ast.Symbol][]*ast.Node{}
		for _, name := range inFile.spelled[symbol.Name()] {
			read := reference.ReadSymbol(ruleContext.TypeChecker, name)
			variables[read] = append(variables[read], name)
		}
		inFile.variables[symbol.Name()] = variables
	}
	return variables[symbol]
}
