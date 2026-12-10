package nexus

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// adapterInterfaceSuffix closes the name of every interface an adapter fills, after the capability's name:
// ClockAdapterInterface is what an adapter of nexus's Clock fills.
const adapterInterfaceSuffix = "AdapterInterface"

// consistencyRequireAdapterNameId is the rule's one message.
const consistencyRequireAdapterNameId = "adapterNotNamedForCapability"

// consistencyRequireAdapterNameText is the rule's message, whose wording lives in
// `policy/messages/consistency-require-adapter-name.json`.
var consistencyRequireAdapterNameText = policy.MessageOf(
	"nexus/consistency-require-adapter-name",
	consistencyRequireAdapterNameId,
)

// ConsistencyRequireAdapterName reports an adapter whose name doesn't say which capability it fills (#xj8b04y).
// nexus gives every capability two interfaces: `<Capability>Interface`, what code calls, and
// `<Capability>AdapterInterface`, what an adapter fills, the thing plugged in behind it. An adapter is named
// `<Capability><Variant>Adapter`, the capability, then one or more words that say which adapter it is, then
// `Adapter`: ClockNativeAdapter, FileSystemMemoryAdapter, and the house's own families, MindRuntimeCodexAdapter and
// FinanceMercuryAdapter. Whoever meets the name anywhere knows what it plugs into and that it is the plug.
//
//	invalid: class ManualClock implements ClockAdapterInterface {}
//	invalid: export const NativeClock: ClockAdapterInterface = { ... };
//	invalid: const fakeClock = { ... } satisfies ClockAdapterInterface;
//	invalid: class ClockAdapter implements ClockAdapterInterface {}             (no variant)
//	valid:   class ClockManualAdapter implements ClockAdapterInterface {}
//	valid:   export const ClockNativeAdapter: ClockAdapterInterface = { ... };
//	valid:   const clockFakeAdapter = { ... } satisfies ClockAdapterInterface;
//	valid:   export const Clock: ClockInterface = { ... };                      (the capability object)
//
// # What it judges
//
// A declaration declared as filling an adapter interface: a class whose `implements` clause names one, wherever the
// class is declared, and a const or let at a module's top level whose annotation is one or whose initializer is
// `satisfies` one. Each defines an adapter. A parameter, a property, a local inside a function and a destructured
// binding hold one, so none is judged, and neither is an interface or a type alias, which describe one.
//
// A class inherits the contracts of the classes it extends, so it is judged by the adapter interfaces its own
// `implements` names and by those each class up its `extends` chain names, read from their declarations through the
// checker. An abstract class is not judged: one that implements an adapter interface is a template its subclasses
// fill, not an adapter, so `abstract class DrizzleAdapterBase implements OrmAdapterInterface` passes and its concrete
// subclass is the one named for the capability.
//
// A function is not judged, though a factory makes an adapter: its return type says what it hands back, not that it
// makes one, and every capability module's accessor, `currentClock(): ClockAdapterInterface`, hands back the adapter
// in effect. A name can't tell the accessor from the factory, `clockMemoryAdapter()`, so the rule leaves both alone.
//
// It judges what is declared, never a shape: a value that would fill the interface but says nothing of it, an
// unannotated `const wallClock = ClockNativeAdapter` among them, is left alone, and so is an annotation the interface
// is one member of, `FileSystemAdapterInterface | undefined`, which holds an adapter or none.
//
// # Which interface
//
// Read by the checker, never by the local name: the name the clause or annotation writes resolves, through any
// import or export alias, to an interface, or a type alias, whose own name ends in `AdapterInterface` after at least
// one letter, and the capability is that name without the suffix. So an import under another local name, a namespace
// import's member and a generic instance, `CacheAdapterInterface<Entry>`, all count, while an interface named
// `AdapterInterface` alone names no capability and is never one.
//
// A type alias of another name is not followed to what it names, since an alias is a name of its own: nexus writes
// `type PosixInterface = PosixAdapterInterface` where a capability's callers get the very members its adapter fills,
// and `export const Posix: PosixInterface` is the capability object, which the alias names as such.
//
// # The name
//
// The capability's name, then a variant that opens with a capital, then `Adapter`. The capability's first letter may
// be either case, since a value's casing is the casing rules' to judge: an exported const is PascalCase,
// `ClockNativeAdapter`, and a file's own is camelCase, `clockFakeAdapter`. A class filling two adapter interfaces is
// named for one of them.
//
// # No fix
//
// The variant is a person's choice: only the author knows whether the clock is native, manual or a test's stand-in.
// The message gives the shape, `Clock<Variant>Adapter`.
var ConsistencyRequireAdapterName = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-adapter-name",

	// The interface a clause or an annotation names is read through the checker, so an alias or a renamed import
	// still counts.
	NeedsTypeChecker: true,

	// Reads other files only for the name of the interface a type resolves to, which a declaration's shape holds.
	TypeReach: rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		return rule.Listeners{
			ast.KindClassDeclaration: func(node *ast.Node) {
				consistencyRequireAdapterNameCheckClass(ruleContext, node)
			},
			ast.KindVariableStatement: func(node *ast.Node) {
				consistencyRequireAdapterNameCheckVariables(ruleContext, node)
			},
		}
	},
}

// filledCapability is one adapter interface a declaration is declared as filling: the interface's own name, and the
// capability's, the name without its suffix.
type filledCapability struct {
	interfaceName  string
	capabilityName string
}

// consistencyRequireAdapterNameCheckClass judges a named concrete class by every adapter interface it implements,
// itself or through a class it extends.
func consistencyRequireAdapterNameCheckClass(ruleContext rule.Context, node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		// `export default class implements ...` has no name to judge.
		return
	}
	if ast.HasSyntacticModifier(node, ast.ModifierFlagsAbstract) {
		// A template its subclasses fill, not an adapter.
		return
	}
	filled := implementedAdapterInterfaces(ruleContext.TypeChecker, node)
	consistencyRequireAdapterNameJudge(ruleContext, name, filled)
}

// implementedAdapterInterfaces are the adapter interfaces a class declaration's `implements` clauses name, and those
// of each class its `extends` clause resolves to, up the chain. An `extends` names a class to inherit, not a
// contract, so its own name is never read as an interface; only the classes it resolves to are. Each declaration is
// read once, so a chain the checker can't break, a class extending itself through an error, ends.
func implementedAdapterInterfaces(typeChecker *checker.Checker, class *ast.Node) []filledCapability {
	var filled []filledCapability
	visited := map[*ast.Node]bool{}
	var readClass func(declaration *ast.Node)
	readClass = func(declaration *ast.Node) {
		if visited[declaration] || declaration.Kind != ast.KindClassDeclaration {
			return
		}
		visited[declaration] = true
		heritageClauses := declaration.AsClassDeclaration().HeritageClauses
		if heritageClauses == nil {
			return
		}
		for _, clause := range heritageClauses.Nodes {
			for _, typeNode := range clause.AsHeritageClause().Types.Nodes {
				if clause.AsHeritageClause().Token == ast.KindImplementsKeyword {
					filled = appendAdapterInterface(filled, typeChecker, typeNode)
					continue
				}
				base := typeChecker.GetSymbolAtLocation(typeNode.AsExpressionWithTypeArguments().Expression)
				if base != nil && base.Flags()&ast.SymbolFlagsAlias != 0 {
					base = checker.SkipAlias(base, typeChecker)
				}
				if base == nil {
					continue
				}
				for _, baseDeclaration := range base.Declarations() {
					readClass(baseDeclaration)
				}
			}
		}
	}
	readClass(class)
	return filled
}

// consistencyRequireAdapterNameCheckVariables judges each const or let a module's top-level statement declares by a
// plain name, by the adapter interface its annotation names, and the one its initializer `satisfies`.
func consistencyRequireAdapterNameCheckVariables(ruleContext rule.Context, node *ast.Node) {
	if node.Parent == nil || node.Parent.Kind != ast.KindSourceFile {
		// A variable inside a function or a block holds an adapter for the code around it, and defines none.
		return
	}
	declarationList := node.AsVariableStatement().DeclarationList
	if declarationList == nil {
		return
	}
	for _, declarationNode := range declarationList.AsVariableDeclarationList().Declarations.Nodes {
		declaration := declarationNode.AsVariableDeclaration()
		name := declaration.Name()
		if name == nil || name.Kind != ast.KindIdentifier {
			// A destructured binding takes members of an adapter, and is none.
			continue
		}
		filled := appendAdapterInterface(nil, ruleContext.TypeChecker, declaration.Type)
		if declaration.Initializer != nil {
			initializer := ast.SkipParentheses(declaration.Initializer)
			if initializer.Kind == ast.KindSatisfiesExpression {
				satisfied := initializer.AsSatisfiesExpression().Type
				filled = appendAdapterInterface(filled, ruleContext.TypeChecker, satisfied)
			}
		}
		consistencyRequireAdapterNameJudge(ruleContext, name, filled)
	}
}

// appendAdapterInterface appends the capability a type node names the adapter interface of to filled, and gives
// filled back as it was when the node names none or is nil. The node, inside any parentheses, must name a type, and
// the checker resolves the name, through any import or export alias, to its declaration, an interface or a type
// alias, whose own name ends in `AdapterInterface` after at least one letter. A type alias of another name is a name
// of its own, so it is not followed: `type PosixInterface = PosixAdapterInterface` names what callers of the
// capability get, and the capability object declared with it is no adapter. A union, an array, or any type the node
// spells by its shape is no one interface, so it is not one, and the checker is never asked about it, and neither is
// `typeof` a value, which names the value rather than the interface it fills.
func appendAdapterInterface(
	filled []filledCapability,
	typeChecker *checker.Checker,
	typeNode *ast.Node,
) []filledCapability {
	if typeNode == nil {
		return filled
	}
	reference := ast.SkipTypeParentheses(typeNode)
	var written *ast.Node
	switch reference.Kind {
	case ast.KindTypeReference:
		written = reference.AsTypeReferenceNode().TypeName
	case ast.KindExpressionWithTypeArguments:
		written = reference.AsExpressionWithTypeArguments().Expression
	default:
		return filled
	}
	symbol := typeChecker.GetSymbolAtLocation(written)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	if symbol == nil {
		return filled
	}
	capabilityName, isAdapterInterface := strings.CutSuffix(symbol.Name(), adapterInterfaceSuffix)
	if !isAdapterInterface || capabilityName == "" {
		return filled
	}
	return append(filled, filledCapability{interfaceName: symbol.Name(), capabilityName: capabilityName})
}

// consistencyRequireAdapterNameJudge reports name unless it is named for one of the capabilities filled, saying the
// shape each would take. A declaration filling none is no adapter and is passed over.
func consistencyRequireAdapterNameJudge(ruleContext rule.Context, name *ast.Node, filled []filledCapability) {
	if len(filled) == 0 {
		return
	}
	declared := name.Text()
	interfaceNames := make([]string, 0, len(filled))
	shapes := make([]string, 0, len(filled))
	// A class and the class it extends can both implement one interface, which the message names once.
	named := map[string]bool{}
	for _, capability := range filled {
		if isNamedForCapability(declared, capability.capabilityName) {
			return
		}
		if named[capability.interfaceName] {
			continue
		}
		named[capability.interfaceName] = true
		interfaceNames = append(interfaceNames, "`"+capability.interfaceName+"`")
		shapes = append(shapes, "`"+adapterNameShape(declared, capability.capabilityName)+"`")
	}
	ruleContext.ReportNode(name, rule.Message{
		Id: consistencyRequireAdapterNameId,
		Description: consistencyRequireAdapterNameText.Render(map[string]string{
			"name":       declared,
			"interfaces": strings.Join(interfaceNames, " and "),
			"shapes":     strings.Join(shapes, " or "),
		}),
	})
}

// adapterSuffixWord closes every adapter's name.
const adapterSuffixWord = "Adapter"

// isNamedForCapability says whether a declared name is `<Capability><Variant>Adapter` for a capability: the
// capability's name, its first letter in either case, then a variant that opens with a capital, then `Adapter`.
func isNamedForCapability(declared string, capabilityName string) bool {
	variantAndSuffix, opensWithCapability := cutCapabilityPrefix(declared, capabilityName)
	if !opensWithCapability {
		return false
	}
	variant, endsInAdapter := strings.CutSuffix(variantAndSuffix, adapterSuffixWord)
	if !endsInAdapter {
		return false
	}
	// An empty variant decodes to no letter, so a name with none, `ClockAdapter`, is not one.
	first, _ := utf8.DecodeRuneInString(variant)
	return unicode.IsUpper(first)
}

// cutCapabilityPrefix cuts the capability's name off the front of a declared name, matching its first letter in
// either case and the rest exactly, and says whether it was there.
func cutCapabilityPrefix(declared string, capabilityName string) (string, bool) {
	capabilityFirst, capabilityFirstSize := utf8.DecodeRuneInString(capabilityName)
	declaredFirst, declaredFirstSize := utf8.DecodeRuneInString(declared)
	if unicode.ToLower(capabilityFirst) != unicode.ToLower(declaredFirst) {
		return "", false
	}
	return strings.CutPrefix(declared[declaredFirstSize:], capabilityName[capabilityFirstSize:])
}

// adapterNameShape is the shape a declared name would take for a capability, `Clock<Variant>Adapter`, its first
// letter in the declared name's case, so a camelCase value is shown a camelCase shape.
func adapterNameShape(declared string, capabilityName string) string {
	declaredFirst, _ := utf8.DecodeRuneInString(declared)
	capabilityFirst, capabilityFirstSize := utf8.DecodeRuneInString(capabilityName)
	if unicode.IsLower(declaredFirst) {
		capabilityFirst = unicode.ToLower(capabilityFirst)
	}
	return string(capabilityFirst) + capabilityName[capabilityFirstSize:] + "<Variant>" + adapterSuffixWord
}
