package nexus

import (
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/consistency-no-interface-prefix.json`.
var (
	interfacePrefixText = policy.MessageOf("nexus/consistency-no-interface-prefix", "interfacePrefix")
	// interfacePrefixTakenText is for a name whose plain name the file already has.
	interfacePrefixTakenText = policy.MessageOf("nexus/consistency-no-interface-prefix", "interfacePrefixTaken")
	// interfacePrefixGlobalText is for a name whose plain name is a global's.
	interfacePrefixGlobalText = policy.MessageOf("nexus/consistency-no-interface-prefix", "interfacePrefixGlobal")
	// interfacePrefixUnspelledText is for a name whose words split at a guess, so no plain name is suggested.
	interfacePrefixUnspelledText = policy.MessageOf("nexus/consistency-no-interface-prefix", "interfacePrefixUnspelled")
)

// ConsistencyNoInterfacePrefix refuses a type's name that opens with an `I` that only says interface.
//
//	valid:   interface OrderInterface { id: string }
//	valid:   interface IdentifierInterface { id: string }
//	valid:   type IpAddressType = string
//	valid:   interface IPhoneModelInterface { name: string }  (iPhone, a brand policy/Brands.json lists)
//	valid:   interface IFrameProperties { source: string }    (HTML's iframe)
//	valid:   interface ITerm {}, beside interface PTerm {}    (a letter of its own)
//	invalid: interface IOrderInterface { id: string }
//	invalid: type IOrderType = { id: string }
//	invalid: type IUiState = { busy: boolean }                (`UI`, which policy/Initialisms.json lists)
//	invalid: class IOrder {}
//	invalid: enum IStatus { Open }
//	invalid: export type { Account as IAccount }
//
// The suffix nexus/consistency-require-type-suffix asks for says already what kind of type a name is, and the prefix
// puts a letter in front of the word a reader looks for. The two rules read a name's two ends, so `interface IOrder` is
// reported by both, and both messages name `OrderInterface`.
//
// # What it reports
//
// An interface, a type alias, a class or an enum, declared or a class expression's name, exported or not, whose name
// opens with an `I` before a word or before a listed initialism (withoutInterfacePrefix). `Identifier`, `IpAddress`,
// `IDsType` and `IOStream` don't. An export that gives a type such a name, `export type { Account as IAccount }`, is
// reported too, where the export says it is a type or the file declares it as one. A variable's name, a type
// parameter's, a function's and an import's local name are not read.
//
// # What it leaves
//
// A name that opens with a brand policy/Brands.json lists, the brand's small i written as the capital a type opens
// with: `IMessageThreadInterface`, `IPhoneModelType`. A name that opens with `IFrame`, HTML's iframe, whose I is a word
// of the element's name. The brand or the frame has to end there, so `IPadding` and `IFramework` are reported.
//
// A name whose own file shows the I is a letter of its own: `ITerm` beside `PTerm`, and `IAgreeCheckboxProps` beside
// the component `IAgreeCheckbox` (isLetterOfItsOwn).
//
// A name in screaming snake case, `IHTTP_STATUS`, which most often copies another system's spelling.
//
// A name someone else gave (isNamedElsewhere), as nexus/consistency-require-type-suffix leaves it: a declaration that
// merges with a library's, one that restates TypeScript's own `IArguments`, and an export of a module the program does
// not implement.
//
// # What it says
//
// The plain name, with the suffix and the casing the two rules beside it ask for. Where the file has that name already,
// or it is a global's, as `Map` is for `class IMap` (isNameOfGlobal), it asks for one that says how the two differ. And
// it says what to do where the I belongs to the word, as an index node's does: spelled as one word, `InodeInterface`,
// the name passes.
//
// # What it misses
//
// `IMessageInterface` may say iMessage, or may be a message with the prefix on. The name alone can't tell, so the rule
// says nothing of it, and nothing of a `Phone`, a `Pad`, a `Cloud`, a `Pod` or a `Robot` with the prefix on. Nor of a
// short word or an initialism policy/Initialisms.json doesn't list, `ITvShow`.
//
// # No fix
//
// A rename moves every use, across files the rule doesn't see, and the plain name may be taken.
var ConsistencyNoInterfacePrefix = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-no-interface-prefix",
	// The checker and the library reads answer whether a name is someone else's, and whether the one to suggest is a
	// global's, and only for a name that has the prefix.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		judge := func(node *ast.Node) {
			name := node.Name()
			if name == nil {
				return
			}
			plainName, hasPrefix := withoutInterfacePrefix(node, name.Text())
			if !hasPrefix || isNamedElsewhere(ruleContext, node) {
				return
			}
			ruleContext.ReportNode(name, messageInterfacePrefix(ruleContext, node, name.Text(), plainName))
		}
		return rule.Listeners{
			ast.KindInterfaceDeclaration: judge,
			ast.KindTypeAliasDeclaration: judge,
			ast.KindClassDeclaration:     judge,
			ast.KindClassExpression:      judge,
			ast.KindEnumDeclaration:      judge,
			ast.KindExportSpecifier: func(node *ast.Node) {
				if isTypeRenamedAtExport(node) {
					judge(node)
				}
			},
		}
	},
}

// messageInterfacePrefix is the finding for name, the prefixed name of node: the name to take, or that the file or a
// global has it already, or that its words split at a guess.
func messageInterfacePrefix(
	ruleContext rule.Context,
	node *ast.Node,
	name string,
	plainName plainTypeName,
) rule.Message {
	if !plainName.isCertain {
		return rule.Message{
			Id:          interfacePrefixUnspelledText.Id,
			Description: interfacePrefixUnspelledText.Render(map[string]string{"name": name}),
		}
	}
	suggestedName := nameWithTypeSuffix(node, plainName.text)
	text := interfacePrefixText
	switch {
	case isNameTaken(node, suggestedName):
		text = interfacePrefixTakenText
	case isNameOfGlobal(ruleContext, suggestedName):
		text = interfacePrefixGlobalText
	}
	first, size := utf8.DecodeRuneInString(plainName.text)
	oneWord := interfacePrefix + string(unicode.ToLower(first)) + plainName.text[size:]
	return rule.Message{
		Id: text.Id,
		Description: text.Render(map[string]string{
			"name":          name,
			"suggestedName": suggestedName,
			"oneWordName":   nameWithTypeSuffix(node, oneWord),
		}),
	}
}

// isTypeRenamedAtExport is whether specifier gives a type a name of its own as it leaves the file,
// `export type { Account as IAccount }`. It is a type where the export says `type`, or where the file declares what it
// names as one. `export { Account as IAccount } from './Account'` says neither, and another file would have to be read
// to know. An export with no `as` keeps the name its declaration gave, judged there. An export list inside
// `declare module` tells another module's names, not ours.
func isTypeRenamedAtExport(specifier *ast.Node) bool {
	original := specifier.PropertyName()
	declaration := specifier.Parent.Parent
	if original == nil || declaration.Parent.Kind != ast.KindSourceFile {
		return false
	}
	if specifier.AsExportSpecifier().IsTypeOnly || declaration.AsExportDeclaration().IsTypeOnly {
		return true
	}
	if declaration.AsExportDeclaration().ModuleSpecifier != nil {
		return false
	}
	const typeKinds = ast.SymbolFlagsClass | ast.SymbolFlagsInterface | ast.SymbolFlagsTypeAlias | ast.SymbolFlagsEnum
	symbol := symbolInFile(declaration, original.Text())
	return symbol != nil && symbol.Flags()&typeKinds != 0
}

// isNameOfGlobal is whether name is a global's that a default library or an installed package declares: the language's
// `Map`, the platform's `Event`, a type or a value. A type that took the name would hide the global from the code
// around it, a class expression's from its own body. A global the program declares itself is not asked about.
func isNameOfGlobal(ruleContext rule.Context, name string) bool {
	if ruleContext.TypeChecker == nil || ruleContext.Program == nil {
		return false
	}
	return rule.IsDeclaredByLibrary(ruleContext.Program,
		ruleContext.TypeChecker.GetGlobalSymbol(name, ast.SymbolFlagsAll, nil))
}

// isNameTaken is whether node, renamed name, would meet something else of that name in its file. A class expression's
// name is seen only inside it, so it meets nothing. An export can take the name of what it exports, unless the file
// exports that already.
func isNameTaken(node *ast.Node, name string) bool {
	if node.Kind == ast.KindClassExpression {
		return false
	}
	if node.Kind == ast.KindExportSpecifier && node.PropertyName().Text() == name {
		module := ast.GetSourceFileOfNode(node).AsNode().Symbol()
		return module != nil && module.Exports().Get(name) != nil
	}
	return symbolInFile(node, name) != nil
}
