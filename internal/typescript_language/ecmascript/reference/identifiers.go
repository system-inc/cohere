package reference

import (
	"sort"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// IdentifiersNamed returns every identifier in the rule's file whose text is name, in the order a
// ForEachChild walk from the source file reaches them, which is source order.
//
// A rule asking "where else is this binding written, or read" has to look at the whole file: a write
// can sit before the declaration, after it, or inside a callback several scopes down. Walking the
// file once per binding visits every identifier for every binding, so a file with a hundred `let`s
// was walked two or three hundred times by prefer-const alone (#hekjpw3). This walks it once, the
// first time any rule asks, and indexes the identifiers by text, so the per-binding question reads
// the few nodes that could answer it. The order is the walk's own, so a caller that took the first
// match of a whole-file walk takes the same node from this list.
//
// Text equality is a pre-filter, not resolution: two bindings of one name in different scopes share
// a list, and the caller still asks the checker which of them a node resolves to.
//
// The returned slice is the index's own storage, capped at its length, so appending to it copies
// rather than writing over the next name's identifiers.
func IdentifiersNamed(ruleContext rule.Context, name string) []*ast.Node {
	index := identifierIndexOf(ruleContext)
	span := spanNamed(index, name)
	if span == nil {
		return nil
	}
	return handOut(index, span.start, span.end)
}

// IdentifiersInReachOf returns every identifier that could name the binding boundName declares, in
// IdentifiersNamed's order and, like it, for the caller to resolve.
//
// A `let`, `const`, `using` or class can only be named inside the block that declares it, and a class
// expression's name only inside the class, so for one of those it is the identifiers inside there. A
// file of many small functions often declares the same few names in each of them, and asking the whole
// file about every one of those bindings costs as many resolutions as the square of the functions.
//
// Any other binding gets the whole file: a `var` or a parameter, a name at the top of a file, and a
// name in a `namespace`, which another block of the same namespace can name once it is exported.
func IdentifiersInReachOf(ruleContext rule.Context, boundName *ast.Node) []*ast.Node {
	index := identifierIndexOf(ruleContext)
	span := spanNamed(index, boundName.Text())
	if span == nil {
		return nil
	}
	block := onlyBlockNaming(boundName)
	if block == nil || !isInSourceOrder(index, span) {
		return handOut(index, span.start, span.end)
	}
	count := span.end - span.start
	first := sort.Search(count, func(offset int) bool {
		return index.ordered[span.start+offset].Pos() >= block.Pos()
	})
	after := first + sort.Search(count-first, func(offset int) bool {
		return index.ordered[span.start+first+offset].End() > block.End()
	})
	return handOut(index, span.start+first, span.start+after)
}

// onlyBlockNaming is the block outside which nothing can name a binding, or nil when the whole file
// might.
func onlyBlockNaming(boundName *ast.Node) *ast.Node {
	if boundName.Parent == nil {
		return nil
	}
	if boundName.Parent.Kind == ast.KindClassExpression {
		return boundName.Parent
	}
	declaration := ast.GetRootDeclaration(boundName.Parent)
	if declaration.Kind != ast.KindClassDeclaration {
		list := declaration.Parent
		if list == nil || !ast.IsVariableDeclarationList(list) || list.Flags&ast.NodeFlagsBlockScoped == 0 {
			return nil
		}
	}
	block := ast.GetEnclosingBlockScopeContainer(declaration)
	if block == nil || block.Kind == ast.KindSourceFile || block.Kind == ast.KindModuleDeclaration {
		return nil
	}
	return block
}

// identifierIndexOf is the file's index, built the first time any rule asks, and an empty one for a
// context without a file.
func identifierIndexOf(ruleContext rule.Context) *identifierIndex {
	if ruleContext.SourceFile == nil {
		return &identifierIndex{}
	}
	return rule.Cached(ruleContext.FileCache, "reference.identifiersByName", func() *identifierIndex {
		return buildIdentifierIndex(ruleContext.SourceFile)
	})
}

// identifierIndex is a file's identifiers grouped by text: one slice holding every identifier, each
// name's run contiguous and in walk order, and the span of each name's run.
//
// One slice rather than a slice per name, because a file has hundreds of distinct names and each
// slice was its own allocation, grown by doubling. With four rules asking (#fcac58b) the index is
// built on nearly every file, and the per-name shape cost 21 MB and 220K objects on a cold run of a large project over
// the files prefer-const alone had asked about. This shape is a few objects per file.
type identifierIndex struct {
	ordered []*ast.Node
	// positions is each name's place in spans, so a name is hashed once while the index is built.
	positions map[string]int
	spans     []identifierSpan
	// isJavaScript is whether the parser may have built some of the identifiers from JSDoc.
	isJavaScript bool
	// handedOut counts the identifiers given to the rules, which is the work the rules' own loops do.
	// A test holds it to growing no faster than the file.
	handedOut int
}

// identifierSpan is one name's run in identifierIndex.ordered, start inclusive and end exclusive.
type identifierSpan struct {
	start int
	end   int
	order spanOrder
}

// spanOrder says whether a name's run can be searched by position. It is worked out the first time a
// block asks about the name, since most names in a file are never asked about by block.
type spanOrder uint8

const (
	orderUnknown spanOrder = iota
	orderOfSource
	orderOther
)

// spanNamed is a name's run, or nil when no identifier in the file is spelled that way.
func spanNamed(index *identifierIndex, name string) *identifierSpan {
	position, found := index.positions[name]
	if !found {
		return nil
	}
	return &index.spans[position]
}

// handOut is a stretch of ordered, capped at its length.
//
// Mutates: index the stretch is counted in handedOut
func handOut(index *identifierIndex, start int, end int) []*ast.Node {
	index.handedOut += end - start
	return index.ordered[start:end:end]
}

// isInSourceOrder reports whether a name's identifiers stand in the file in the order of its run, so
// that a block's own are one stretch of it.
//
// They do in TypeScript. In a JavaScript file the parser also builds nodes from JSDoc, and such a node
// keeps the comment's place while it hangs where the comment applies: the `deck` of
// `@returns {typeof deck}` stands above a function and names a `let` inside it. A name with one of
// those is never narrowed.
//
// Mutates: span its order keeps the answer
func isInSourceOrder(index *identifierIndex, span *identifierSpan) bool {
	if span.order == orderUnknown {
		span.order = orderOfSource
		previous := 0
		for _, identifier := range index.ordered[span.start:span.end] {
			if identifier.Pos() < previous || index.isJavaScript && isBuiltFromComment(identifier) {
				span.order = orderOther
				break
			}
			previous = identifier.Pos()
		}
	}
	return span.order == orderOfSource
}

// isBuiltFromComment reports whether the parser made an identifier out of JSDoc.
func isBuiltFromComment(identifier *ast.Node) bool {
	for current := identifier; current != nil; current = current.Parent {
		if current.Flags&ast.NodeFlagsReparsed != 0 {
			return true
		}
	}
	return false
}

// identifierScratchPool lends the walk buffers, one per build in flight.
var identifierScratchPool = sync.Pool{New: func() any { return &identifierScratch{} }}

// buildIdentifierIndex walks the file once, counting each name, then places each identifier in its
// name's run.
//
// Each identifier is hashed once, on the walk, which also records the name's place beside the
// identifier, so the placing pass reads that place rather than hashing again. While counting, a span's
// end holds its count; each span is then given its start, with end set to it as a cursor, and placing
// an identifier advances its name's end, which finishes at the run's end.
//
// The walk's two buffers are scratch, dropped once the identifiers are placed, so they come from a pool
// rather than being made per file. Only ordered, spans and positions outlive the build.
func buildIdentifierIndex(sourceFile *ast.SourceFile) *identifierIndex {
	scratch, isScratch := identifierScratchPool.Get().(*identifierScratch)
	if !isScratch {
		// The pool holds only what its New makes and release puts back, both this type, so this does
		// not happen; a fresh buffer is the harmless answer if it ever did.
		scratch = &identifierScratch{}
	}
	defer scratch.release()
	walked := scratch.walked[:0]
	walkedPositions := scratch.positions[:0]
	positions := map[string]int{}
	var spans []identifierSpan
	var visit func(*ast.Node)
	visit = func(current *ast.Node) {
		if current.Kind == ast.KindIdentifier {
			position, found := positions[current.Text()]
			if !found {
				position = len(spans)
				positions[current.Text()] = position
				spans = append(spans, identifierSpan{})
			}
			spans[position].end++
			walked = append(walked, current)
			walkedPositions = append(walkedPositions, int32(position))
		}
		current.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return false
		})
	}
	visit(sourceFile.AsNode())

	offset := 0
	for position := range spans {
		count := spans[position].end
		spans[position] = identifierSpan{start: offset, end: offset}
		offset += count
	}
	ordered := make([]*ast.Node, len(walked))
	for index, identifier := range walked {
		span := &spans[walkedPositions[index]]
		ordered[span.end] = identifier
		span.end++
	}
	// Handed back grown, so the next file starts from this one's capacity.
	scratch.walked = walked
	scratch.positions = walkedPositions
	return &identifierIndex{
		ordered:      ordered,
		positions:    positions,
		spans:        spans,
		isJavaScript: ast.IsSourceFileJS(sourceFile),
	}
}
