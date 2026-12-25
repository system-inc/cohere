package typescript

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/doc_tags"
	esregexp "github.com/system-inc/cohere/internal/typescript_language/ecmascript/regexp"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/semicolon_insertion"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

var messageEmptyInterface = rule.Message{
	Id: "noEmptyInterface",
	Description: "An interface with no members allows any non-nullish value, so it constrains " +
		"nothing: every object, every string, every number satisfies it. It reads like a type and " +
		"behaves like `unknown` with better manners. Give it members, or use the type it actually " +
		"means.",
}

var messageEmptyInterfaceWithSuper = rule.Message{
	Id: "noEmptyInterfaceWithSuper",
	Description: "An interface that declares no members and extends one type is that type under a " +
		"second name: every value of the supertype satisfies it, and it asks nothing more. It reads " +
		"like a new shape and adds none. Use a type alias for the supertype, or give the interface " +
		"members of its own.",
}

var messageContractTag = rule.Message{
	Id: "contractTag",
	Description: "This `@augmentationTarget` tag is no longer read, so it changes nothing. Its contract is written " +
		"in the type now, as `extends AugmentationTargetInterface` on the interface, where TypeScript sees it and a " +
		"rename carries it along. Write the marker instead, and keep the tag's reason as an ordinary comment beside " +
		"the declaration.",
}

// contractTagName is the doc tag an augmentation target was once written with, `@augmentationTarget`, refused
// wherever a doc comment carries it.
const contractTagName = "augmentationTarget"

var messageEmptyObject = rule.Message{
	Id: "noEmptyObject",
	Description: "`{}` does not mean an empty object. It means any value that is not null or " +
		"undefined, so a string and a number both satisfy it. That is almost never what the author " +
		"intended, and the two readings are impossible to tell apart at a glance. Use `object` for " +
		"any non-primitive, or `unknown` for genuinely any value.",
}

// NoEmptyObjectTypeOptions are upstream's three options, under upstream's names.
//
// AllowInterfaces is "always", "never" or "with-single-extends", and AllowObjectTypes "always" or
// "never"; the config layer checks both against upstream's schema before the decoder sees them.
// AllowWithName is a JavaScript regular expression, compiled with the `u` flag as upstream's
// `new RegExp(allowWithName, 'u')` is, and tested as a search: `Base` exempts `XBaseY`.
type NoEmptyObjectTypeOptions struct {
	AllowInterfaces  string `json:"allowInterfaces"`
	AllowObjectTypes string `json:"allowObjectTypes"`
	AllowWithName    string `json:"allowWithName,omitempty"`

	allowWithNameTester *esregexp.RegExp
}

// DefaultNoEmptyObjectTypeOptions is the configuration upstream applies when the rule is written bare.
func DefaultNoEmptyObjectTypeOptions() NoEmptyObjectTypeOptions {
	return NoEmptyObjectTypeOptions{AllowInterfaces: "never", AllowObjectTypes: "never"}
}

// noEmptyObjectTypeWire is the shape the config layer delivers, before defaults are applied.
type noEmptyObjectTypeWire struct {
	AllowInterfaces  *string `json:"allowInterfaces"`
	AllowObjectTypes *string `json:"allowObjectTypes"`
	AllowWithName    *string `json:"allowWithName"`
}

// DecodeNoEmptyObjectTypeOptions reads this rule's configuration from the config layer.
//
// An allowWithName JavaScript will not compile is an error, as upstream's `new RegExp` throws when
// the rule is created. An empty one is no pattern at all, as upstream's falsy test reads it.
func DecodeNoEmptyObjectTypeOptions(raw []byte) (NoEmptyObjectTypeOptions, error) {
	options := DefaultNoEmptyObjectTypeOptions()
	if len(raw) == 0 {
		return options, nil
	}
	var wire noEmptyObjectTypeWire
	if unmarshalOptionsError := rule.UnmarshalOptions(raw, &wire); unmarshalOptionsError != nil {
		return options, unmarshalOptionsError
	}
	if wire.AllowInterfaces != nil {
		switch *wire.AllowInterfaces {
		case "always", "never", "with-single-extends":
			options.AllowInterfaces = *wire.AllowInterfaces
		default:
			return options, fmt.Errorf(
				"allowInterfaces is %q, and upstream takes always, never or with-single-extends",
				*wire.AllowInterfaces,
			)
		}
	}
	if wire.AllowObjectTypes != nil {
		switch *wire.AllowObjectTypes {
		case "always", "never":
			options.AllowObjectTypes = *wire.AllowObjectTypes
		default:
			return options, fmt.Errorf(
				"allowObjectTypes is %q, and upstream takes always or never",
				*wire.AllowObjectTypes,
			)
		}
	}
	if wire.AllowWithName != nil && *wire.AllowWithName != "" {
		tester, compileError := esregexp.Compile(*wire.AllowWithName, "u")
		if compileError != nil {
			return options, fmt.Errorf(
				"allowWithName %q is not a JavaScript regular expression under the u flag: %w",
				*wire.AllowWithName,
				compileError,
			)
		}
		options.AllowWithName = *wire.AllowWithName
		options.allowWithNameTester = tester
	}
	return options, nil
}

// NoEmptyObjectType flags an interface with no members and the `{}` type literal.
//
//	valid:   interface Thing { name: string }
//	valid:   interface Both extends Base, Derived {}
//	valid:   type Thing = Base & {}
//	invalid: interface Thing {}                   noEmptyInterface
//	invalid: interface Thing extends Base {}      noEmptyInterfaceWithSuper
//	invalid: type Thing = {}                      noEmptyObject
//	invalid: let value: {}                        noEmptyObject
//
// Ported from typescript-eslint 8.71.0, whose rows and edge rows TestNoEmptyObjectTypeUpstreamCorpus
// replays; no_empty_object_type_corpus_data_test.go says how. It began as a port of oxc's rule, which
// diverged from upstream in how a finding looks though never in what it reports: the whole declaration
// as the span, one message for both interface shapes, no interface suggestions, and its own ids.
// Ruled on #e1zk9s0 to take upstream's.
//
// Two boundaries decide what reports. An interface extending two or more types is allowed even when
// empty, because that is how a reader names an intersection of interfaces; one extending exactly one is
// the supertype under a second name. And `{}` directly inside an intersection is allowed: `T & {}` is
// the idiom that strips null and undefined from T, and the empty half is doing real work there.
//
// The repairs are suggestions, never fixes, since `object` and `unknown` mean different things and
// only the author knows which was meant. An empty interface is rewritten as a type alias of `object`
// or `unknown`, or of its one supertype. Upstream withholds that rewrite in two places, and so does
// this: from `export default interface`, which a type alias cannot spell, and from an interface that
// merges with a class or another interface of its name, where the alias would collide. The report
// itself still stands in both.
//
// "Merges" is upstream's scope question, a same-named class or interface among the declarations of
// the scope the interface sits in, so it is read from syntax: the statement list holding the
// interface. Not from the checker, whose merged symbol also holds the lib's declarations and other
// files', which upstream never sees. An interface with type parameters has a scope of its own to
// upstream, the type scope its parameters live in, so its question finds nothing and it is always
// offered the rewrite; kept as upstream's, and measured.
//
// # An augmentation target: `extends AugmentationTargetInterface`
//
// One empty interface is not a mistake: the one a library declares so that projects can add members to it by
// declaration merging, as Structure's ProductIdentifiersInterface is, which each project fills from its own
// `declare module` block. It has to be an interface, since a type alias cannot be merged into, and the library
// has nothing to put in it. It says so in its type, by extending the marker, with the reason in an ordinary comment:
//
//	// Each project adds its product identifiers by module augmentation.
//	export interface ProductIdentifiersInterface extends AugmentationTargetInterface {}
//
// An empty interface whose one supertype resolves, through any import alias, to AugmentationTargetInterface is then
// not reported. The marker is recognized by its declaration's name and shape, an exported interface of that name with
// no type parameters, no supertype and no members (type_checking.IsContractMarkerDeclaration), never by the file
// declaring it, and every declaration of its symbol has to be that empty interface, so a same-named interface holding
// anything, or the marker merged with a declaration that adds a member, is no marker and its extender reports as
// before. The marker's own declaration is the one empty interface it needs, and is not reported either, decided by the
// same identity. Reading either takes the checker, so without one the marker exempts nothing and the interface reports
// as upstream's rule does.
//
// The contract was a doc tag first, `@augmentationTarget <why>`, which TypeScript can't see. It is read nowhere now
// (#6bjfem3): a doc comment carrying it, on an interface or anywhere else in the file, is reported (`contractTag`),
// whatever the options, naming the marker that replaced it, and the tag exempts nothing, so its empty interface reports
// as any other does. Upstream reads no marker and no tag, so this is where cohere and typescript-eslint part:
// no_empty_object_type.md says how.
//
// # The declaration marker: `DeclarationInterface`
//
// The other empty interface a library needs is the declaration marker itself, `export interface DeclarationInterface
// {}`, which a class implements so nexus/consistency-require-constant-casing judges its instances as exported data
// (type_checking.DeclarationMarker). Its own declaration is not reported, decided by the same identity as
// AugmentationTargetInterface's: every declaration of its symbol is that empty exported interface. Only the marker
// itself: an empty interface extending DeclarationInterface exempts nothing, and reports as an empty interface with
// a supertype does under the options in force.
//
// # The transport outcome marker: `TransportOutcomeInterface`
//
// The third is the marker the type of what a transport's request came back as carries, `export interface
// TransportOutcomeInterface {}`, which nexus/consistency-no-answer-in-outcome-name reads
// (type_checking.TransportOutcomeMarker). It is empty so that no value holds or sends anything for it. Its own
// declaration stands by the same identity as DeclarationInterface's, and an empty interface extending it reports as
// one extending any other type does. The rule asks for the interface markers as a kind
// (ContractMarkers.NamesInterfaceMarker) and names none of them, so a marker is added where the markers are defined.
var NoEmptyObjectType = rule.Rule[NoEmptyObjectTypeOptions]{
	Name: "@typescript-eslint/no-empty-object-type",

	// To resolve an interface's one supertype to the AugmentationTargetInterface marker's declaration, through
	// imports, and to tell each marker's own declaration by its symbol.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[NoEmptyObjectTypeOptions]) rule.Listeners {
		settings, ok := options.Read()
		if !ok {
			settings = DefaultNoEmptyObjectTypeOptions()
		}

		listeners := rule.Listeners{
			// The contract tag exempts nothing, so it is refused wherever a doc comment carries it rather than left to
			// look like it does.
			ast.KindSourceFile: func(node *ast.Node) {
				for _, tag := range doc_tags.InFile(ruleContext.SourceFile, contractTagName) {
					ruleContext.ReportNode(tag, messageContractTag)
				}
			},
		}
		if settings.AllowInterfaces != "always" {
			markers := type_checking.NewContractMarkers(ruleContext.TypeChecker)
			listeners[ast.KindInterfaceDeclaration] = func(node *ast.Node) {
				checkEmptyInterface(ruleContext, settings, markers, node)
			}
		}
		if settings.AllowObjectTypes != "always" {
			listeners[ast.KindTypeLiteral] = func(node *ast.Node) {
				checkEmptyTypeLiteral(ruleContext, settings, node)
			}
		}
		return listeners
	},
}

// checkEmptyInterface reports an interface with no members, unless its extends clause, its name or its
// AugmentationTargetInterface supertype exempts it, or it is the declaration of an interface marker itself.
func checkEmptyInterface(
	ruleContext rule.Context,
	settings NoEmptyObjectTypeOptions,
	markers *type_checking.ContractMarkers,
	node *ast.Node,
) {
	declaration := node.AsInterfaceDeclaration()
	name := declaration.Name()
	if name == nil {
		return
	}
	// An allow pattern: a match that overruns the time bound allows too, since no answer here is a report, and the
	// run names the overrun as a gap.
	if settings.allowWithNameTester != nil &&
		settings.allowWithNameTester.TestOrTimeout(name.Text(), ruleContext.PatternTimedOut) {
		return
	}
	if declaration.Members != nil && len(declaration.Members.Nodes) != 0 {
		return
	}
	extended := heritageTypes(declaration.HeritageClauses)
	if len(extended) > 1 || (len(extended) == 1 && settings.AllowInterfaces == "with-single-extends") {
		return
	}
	// A marker's own declaration, by identity: every declaration of its symbol is the empty marker, so one another
	// declaration merges members into reports, and without a checker nothing is a marker.
	if markers.NamesInterfaceMarker(name) {
		return
	}
	if len(extended) == 1 && len(extended[0].TypeArguments()) == 0 &&
		markers.Names(heritageName(extended[0]), type_checking.AugmentationTargetMarker) {
		ruleContext.Note("extends " + type_checking.AugmentationTargetMarker.Name + " " + name.Text())
		return
	}

	shouldSuggest := !ast.HasSyntacticModifier(node, ast.ModifierFlagsDefault) && !emptyInterfaceMergesInItsScope(node)

	if len(extended) == 0 {
		if !shouldSuggest {
			ruleContext.ReportNode(name, messageEmptyInterface)
			return
		}
		ruleContext.ReportNodeWithSuggestions(name, messageEmptyInterface,
			emptyInterfaceRewrite(ruleContext, node, "object", rule.Message{
				Id:          "replaceEmptyInterface",
				Description: "Replace the empty interface with `object`, which means any non-primitive.",
			}),
			emptyInterfaceRewrite(ruleContext, node, "unknown", rule.Message{
				Id:          "replaceEmptyInterface",
				Description: "Replace the empty interface with `unknown`, which means any value at all.",
			}),
		)
		return
	}

	if !shouldSuggest {
		ruleContext.ReportNode(name, messageEmptyInterfaceWithSuper)
		return
	}
	ruleContext.ReportNodeWithSuggestions(name, messageEmptyInterfaceWithSuper,
		emptyInterfaceRewrite(
			ruleContext,
			node,
			heritageTypeText(ruleContext, extended[0]),
			rule.Message{
				Id:          "replaceEmptyInterfaceWithSuper",
				Description: "Replace the empty interface with a type alias of the type it extends.",
			},
		),
	)
}

// emptyInterfaceRewrite is the suggestion that rewrites an empty interface as `type Name<T> = target`.
//
// Upstream replaces its TSInterfaceDeclaration node, which an `export` wraps rather than starts, so an
// `export` stays in front of the alias. A `declare` is part of the node and goes with it: `export declare
// interface X {}` becomes `export type X = object`. Measured on the installed rule.
//
// An alias has no brace to end it, so one with more code behind it on its line gets a semicolon, which upstream
// leaves out.
func emptyInterfaceRewrite(
	ruleContext rule.Context,
	node *ast.Node,
	target string,
	message rule.Message,
) rule.Suggestion {
	text := ruleContext.SourceFile.Text()
	declaration := node.AsInterfaceDeclaration()
	name := declaration.Name()
	typeParameters := ""
	if declaration.TypeParameters != nil {
		// The list's own range sits inside the angle brackets, and upstream's text includes them. A list not closed yet
		// can end where the file does.
		opening := scanner.SkipTrivia(text, name.End())
		closing := scanner.SkipTrivia(text, declaration.TypeParameters.End())
		typeParameters = text[opening:min(closing+1, len(text))]
	}
	replacement := core.NewTextRange(emptyInterfaceRewriteStart(ruleContext, node), node.End())
	written := "type " + name.Text() + typeParameters + " = " + target
	if semicolon_insertion.NeededBehind(text, node.End(), false) {
		written += ";"
	}
	return rule.Suggestion{Message: message, Fixes: []rule.Fix{rule.ReplaceRange(replacement, written)}}
}

// emptyInterfaceRewriteStart is where upstream's interface node begins: its first modifier that is not
// `export` or `default`, else the `interface` keyword.
func emptyInterfaceRewriteStart(ruleContext rule.Context, node *ast.Node) int {
	modifiers := node.Modifiers()
	if modifiers == nil || len(modifiers.Nodes) == 0 {
		return rule.TokenRange(ruleContext.SourceFile, node).Pos()
	}
	for _, modifier := range modifiers.Nodes {
		if modifier.Kind != ast.KindExportKeyword && modifier.Kind != ast.KindDefaultKeyword {
			return rule.TokenRange(ruleContext.SourceFile, modifier).Pos()
		}
	}
	return scanner.SkipTrivia(ruleContext.SourceFile.Text(), modifiers.Nodes[len(modifiers.Nodes)-1].End())
}

// emptyInterfaceMergesInItsScope answers upstream's mergedWithOtherDeclaration: whether a class or
// another interface of the same name is declared in the scope the interface sits in.
//
// That scope's declarations are the statement list holding the interface, a `case` clause's being the
// whole `switch`'s. An interface with type parameters is its own scope to upstream, where nothing else is
// declared, so it never merges; see the rule's doc comment.
func emptyInterfaceMergesInItsScope(node *ast.Node) bool {
	declaration := node.AsInterfaceDeclaration()
	if declaration.TypeParameters != nil && len(declaration.TypeParameters.Nodes) > 0 {
		return false
	}
	name := declaration.Name().Text()
	for _, statement := range scopeStatementsOf(node) {
		if statement == node {
			continue
		}
		if statement.Kind != ast.KindClassDeclaration && statement.Kind != ast.KindInterfaceDeclaration {
			continue
		}
		if other := statement.Name(); other != nil && other.Kind == ast.KindIdentifier && other.Text() == name {
			return true
		}
	}
	return false
}

// scopeStatementsOf returns the statements declared in the same scope as a statement.
func scopeStatementsOf(statement *ast.Node) []*ast.Node {
	parent := statement.Parent
	if parent == nil {
		return nil
	}
	switch parent.Kind {
	case ast.KindSourceFile:
		return parent.AsSourceFile().Statements.Nodes
	case ast.KindBlock:
		return parent.AsBlock().Statements.Nodes
	case ast.KindModuleBlock:
		return parent.AsModuleBlock().Statements.Nodes
	case ast.KindCaseClause, ast.KindDefaultClause:
		var statements []*ast.Node
		if parent.Parent != nil && parent.Parent.Kind == ast.KindCaseBlock {
			for _, clause := range parent.Parent.AsCaseBlock().Clauses.Nodes {
				statements = append(statements, clause.Statements()...)
			}
		}
		return statements
	}
	return nil
}

// checkEmptyTypeLiteral reports a `{}` type literal, unless it sits in an intersection or names a type
// alias allowWithName exempts.
//
// Our parser keeps a parenthesized type, which upstream's folds away, so `T & ({})` is still in an
// intersection and `type BaseProps = ({})` still names the alias; the parentheses are looked through.
func checkEmptyTypeLiteral(ruleContext rule.Context, settings NoEmptyObjectTypeOptions, node *ast.Node) {
	typeLiteral := node.AsTypeLiteralNode()
	if typeLiteral.Members != nil && len(typeLiteral.Members.Nodes) != 0 {
		return
	}
	parent := node.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedType {
		parent = parent.Parent
	}
	if parent != nil && parent.Kind == ast.KindIntersectionType {
		return
	}
	if settings.allowWithNameTester != nil && parent != nil && parent.Kind == ast.KindTypeAliasDeclaration &&
		settings.allowWithNameTester.TestOrTimeout(parent.Name().Text(), ruleContext.PatternTimedOut) {
		return
	}

	ruleContext.ReportNodeWithSuggestions(node, messageEmptyObject,
		rule.Suggestion{
			Message: rule.Message{
				Id:          "replaceEmptyObjectType",
				Description: "Replace `{}` with `object`, which means any non-primitive.",
			},
			Fixes: []rule.Fix{ruleContext.ReplaceApart(node, "object")},
		},
		rule.Suggestion{
			Message: rule.Message{
				Id:          "replaceEmptyObjectType",
				Description: "Replace `{}` with `unknown`, which means any value at all.",
			},
			Fixes: []rule.Fix{ruleContext.ReplaceApart(node, "unknown")},
		},
	)
}

// heritageName is the name a heritage clause's type is written with: an expression with type arguments' expression,
// or a type reference's name.
func heritageName(heritage *ast.Node) *ast.Node {
	if heritage.Kind == ast.KindTypeReference {
		return heritage.AsTypeReferenceNode().TypeName
	}
	if heritage.Kind == ast.KindExpressionWithTypeArguments {
		return heritage.Expression()
	}
	return nil
}

// heritageTypeText is a heritage clause's type as a type alias writes it: with its type arguments on the line its name
// ends on, since an alias reads no type arguments over a line break.
func heritageTypeText(ruleContext rule.Context, heritage *ast.Node) string {
	written := ruleContext.NodeText(heritage)
	name := heritageName(heritage)
	if name == nil || len(heritage.TypeArguments()) == 0 {
		return written
	}
	text, span := ruleContext.SourceFile.Text(), rule.TokenRange(ruleContext.SourceFile, heritage)
	opening := scanner.SkipTrivia(text, name.End())
	if !strings.ContainsAny(text[name.End():opening], "\n\r\u2028\u2029") {
		return written
	}
	return text[span.Pos():name.End()] + text[opening:span.End()]
}

// heritageTypes returns the types an interface extends, across every heritage clause.
//
// The count is of types rather than clauses: an interface has one `extends` clause holding a list, so
// counting clauses would answer one for `extends Base, Derived` and miss the distinction the rule turns
// on.
func heritageTypes(clauses *ast.NodeList) []*ast.Node {
	if clauses == nil {
		return nil
	}
	var types []*ast.Node
	for _, clause := range clauses.Nodes {
		heritage := clause.AsHeritageClause()
		if heritage == nil || heritage.Types == nil {
			continue
		}
		types = append(types, heritage.Types.Nodes...)
	}
	return types
}
