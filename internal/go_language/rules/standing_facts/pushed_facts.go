package standing_facts

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/analysis/facts/deprecated"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/fact_reach"
	"github.com/system-inc/cohere/internal/go_language/rules/vet/printf"
)

// deprecationReason is why an object was named for its deprecation, which takes out users of its own
// (deprecationUsers).
const deprecationReason fact_reach.Reason = "deprecation"

// pushedReasons are why an object was named for a pushed fact of the analyzer each is keyed by, which the build's
// fact differs from the host's in (#5vbs1np, must 2).
var pushedReasons = map[string]fact_reach.Reason{
	printf.Analyzer.Name:     "printf wrapper",
	deprecated.Analyzer.Name: deprecationReason,
}

// unknownReason is why an object was named for a pushed fact the build could not read, where reason is why it is named
// for one that differs.
func unknownReason(reason fact_reach.Reason) fact_reach.Reason { return "unknown " + reason }

// localWrapperReason is why a variable or a field of another package was named whatever its facts read: printf may
// hold a kind of it found in the package alone, which no fact carries (fact_reach.PushedObject.Local).
const localWrapperReason fact_reach.Reason = "local printf wrapper"

// pushedFacts are the build's own pushed facts the pass reads, beside ctrlflow's no-return, as the host's capture
// holds them (check.FactReachPackage.Pushed): printf's wrapper facts, its result on the package, which holds the facts
// of the package's own functions, interface methods and variables and those its imports exported that its pass looked
// up; and the deprecation facts, the deprecated facts analyzer's result on the package, which lists every deprecation
// of the package and its import closure. reads are the package's reads, where each deprecation asked of another
// package's object is recorded (deprecation), and home is the package. A wrapper fact needs no such record: printf's
// result is no listing, holding only the facts its pass imported, each read the checker records already.
//
// The deprecation facts were once left to the reach at body grain by a written argument: a deprecation is read from
// its declaration's doc comment, so it would differ between builds only where the declaration's text or file does,
// which the reach compares. It was false (#7v2bzvd): the analyzer carries a deprecation paragraph above an empty group,
// `var ()`, to the next declaration it meets, in that file or the next, so what a shared file declares is deprecated in
// exactly the builds that compile the paragraph's platform file, its text and file the same in each. So they are
// compared as the wrapper facts are, object by object, and of every kind of object, since the next declaration may be
// a constant's, a variable's or a type's as well as a function's (#wzrvyyh).
type pushedFacts struct {
	wrappers     *printf.Wrappers
	deprecations deprecated.Result
	reads        *build_reads.Reads
	home         *types.Package
}

// differing compares hosted, the host's pushed facts of the object under key by the name of the analyzer that learns
// them, with the build's own of own, the build's object for it, nil where the build has none, whose every fact then
// reads unknown. It is how many facts it compared, and the namings of key for each that differs from the host's or
// that the build cannot read, under its analyzer's reason, in the analyzers' order.
//
// ownUnlookedEmpty is whether an object of the package's own that the build's printf never looked up reads as holding
// no fact, rather than unknown, as an interface method, a variable or a field does (fact_reach.PushedObject). The
// pass's search is the one place a wrapper fact of its own package's object is made (wrapper_search.go's propagate),
// and every object it makes one of is among those Wrappers holds, so one it never looked up holds no fact in the
// build: a body that only takes it as a value, `_ = logger.Logf`, stands where the host's fact is empty too (seats'
// review-1, a should). A function's is left unknown, as #9y28qqr weighs.
func (pushed pushedFacts) differing(
	key fact_reach.Object,
	hosted map[string]string,
	own types.Object,
	ownUnlookedEmpty bool,
) (int, []fact_reach.Named) {
	compared := 0
	var named []fact_reach.Named
	for _, analyzer := range slices.Sorted(maps.Keys(hosted)) {
		words, isSeen, isRead := "", false, true
		if own != nil {
			words, isSeen, isRead = pushed.words(analyzer, own)
			isSeen = isSeen || ownUnlookedEmpty && own.Pkg() == pushed.home
		}
		if !isRead {
			continue
		}
		compared++
		switch {
		case !isSeen:
			named = append(named, fact_reach.Named{Object: key, Reason: unknownReason(pushedReasons[analyzer])})
		case words != hosted[analyzer]:
			named = append(named, fact_reach.Named{Object: key, Reason: pushedReasons[analyzer]})
		}
	}
	return compared, named
}

// words is the build's fact of object learned by the analyzer named analyzer, in the fact's words as the host's
// capture writes them (fmt.Sprint), empty for no fact; seen, whether the build's pass looked the fact up at all; and
// read, whether the pass reads the analyzer's facts for object. An object printf's pass never looked up is not seen:
// no call of the package names it, which holds of a callee only a stripped body calls once standing bodies are
// stripped, so its fact cannot be checked, and reads unknown (round 2's N2). A print function known by name is not
// read: its kind is its name's in every build, and no fact of it is. Every deprecation is seen, since the deprecated
// facts' result lists every one of the import closure.
func (pushed pushedFacts) words(analyzer string, object types.Object) (words string, seen bool, read bool) {
	switch {
	case analyzer == printf.Analyzer.Name && !pushed.wrappers.ByName(object):
		words, seen = pushed.wrappers.Of(object)
		return words, seen, true
	case analyzer == deprecated.Analyzer.Name:
		return pushed.deprecation(object), true, true
	}
	return "", false, false
}

// deprecation is the build's deprecation fact of object, a fact about the generic declaration, which is what the
// finder finds a field by (functionFinder.find), in the fact's words, empty for none. Where object is another
// package's, the question and its answer are recorded in the package's reads, as deprecated_use's deprecationOf
// records each it asks: the result is a listing of every fact of the import closure, which the checker lets be read
// only one recorded question at a time (check's listingsRead). The package's own object's deprecation is read off
// its own syntax, no read of another package.
func (pushed pushedFacts) deprecation(object types.Object) string {
	declared := object
	if function, isFunction := object.(*types.Func); isFunction {
		declared = function.Origin()
	}
	deprecation, isDeprecated := pushed.deprecations.Objects[declared]
	if declared.Pkg() != nil && declared.Pkg() != pushed.home {
		lookup := build_reads.Lookup{Query: build_reads.QueryDeprecated, Path: declared.Pkg().Path(), Subject: declared,
			Found: isDeprecated}
		if isDeprecated {
			lookup.Text = deprecation.Msg
		}
		pushed.reads.AddLookup(lookup)
	}
	if !isDeprecated {
		return ""
	}
	return fmt.Sprint(deprecation)
}

// unnamed compares the host's deprecation of each of declarations, the package's no identity names, with the build's
// own of the declaration at its place: a function with a body, named `_` or an init function, or a value spec whose
// every name is `_`. It is how many it compared, and the namings of each that differs, or that the build declares none
// of, which reads unknown.
func (pushed pushedFacts) unnamed(
	pass *analysis.Pass,
	declarations []fact_reach.UnnamedDeclaration,
) (int, []fact_reach.Named) {
	if len(declarations) == 0 {
		return 0, nil
	}
	own := map[fact_reach.Place]string{}
	keep := func(start token.Pos, name *ast.Ident) {
		position := pass.Fset.Position(start)
		if declared := pass.TypesInfo.Defs[name]; declared != nil {
			own[fact_reach.Place{File: position.Filename, Offset: position.Offset}] = pushed.deprecation(declared)
		}
	}
	for _, file := range pass.Files {
		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				// A method named init is kept for nothing: it has a name to be found by, so it's never asked about.
				if name := declaration.Name; name.Name == "_" || name.Name == "init" {
					keep(declaration.Pos(), name)
				}
			case *ast.GenDecl:
				for _, specification := range declaration.Specs {
					if value, isValue := specification.(*ast.ValueSpec); isValue && value.Names[0].Name == "_" {
						keep(value.Pos(), value.Names[0])
					}
				}
			}
		}
	}
	var named []fact_reach.Named
	for _, declaration := range declarations {
		words, isDeclared := own[declaration.Place]
		switch {
		case !isDeclared:
			named = append(named,
				fact_reach.Named{Object: declaration.Object, Reason: unknownReason(deprecationReason)})
		case words != declaration.Deprecation:
			named = append(named, fact_reach.Named{Object: declaration.Object, Reason: deprecationReason})
		}
	}
	return len(declarations), named
}
