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
	// interfacePrefixGivenUpText is for a name whose plain name the file has on a type that is to be renamed first.
	interfacePrefixGivenUpText = policy.MessageOf("nexus/consistency-no-interface-prefix", "interfacePrefixGivenUp")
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
// A name whose own file shows the I is a letter of its own: `ITerm` beside `PTerm`, `IChord` beside `IVChord`, and
// `IAgreeCheckboxProps` beside the component `IAgreeCheckbox` (isLetterOfItsOwn). And a name that goes on from one of
// those, `IBeamConnection` where `IBeam` and `HBeam` are (continuesLetterOfItsOwn).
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
// or it is a global's, as `Map` is for `class IMap` (useOfName), it asks for one that says how the two differ. Where
// the file has it on a type that is to take another, as `interface Order` is, it says to rename that one first. And it
// says what to do where the I belongs to the word, as an index node's does: spelled as one word, `InodeInterface`, the
// name passes.
//
// # What it misses
//
// `IMessageInterface` may say iMessage, or may be a message with the prefix on. The name alone can't tell, so the rule
// says nothing of it, and nothing of a `Phone`, a `Pad`, a `Cloud`, a `Pod` or a `Robot` with the prefix on. Nor of a
// short word or an initialism policy/Initialisms.json doesn't list, `ITvShow`, of a single letter or a digit, `IXAxis`,
// nor of the spellings `_IOrder`, `I_Order` and `Iorder`. And a prefix beside a word whose first letter comes off the
// same way, `IWindow` beside `XWindow`, reads as a letter of its own.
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

// messageInterfacePrefix is the finding for name, the prefixed name of node: the name to take, after a type that gives
// it up where one does, or that the file or a global has it already, or that its words split at a guess.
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
	first, size := utf8.DecodeRuneInString(plainName.text)
	oneWord := interfacePrefix + string(unicode.ToLower(first)) + plainName.text[size:]
	values := map[string]string{
		"name":          name,
		"suggestedName": suggestedName,
		"oneWordName":   nameWithTypeSuffix(node, oneWord),
	}
	text := interfacePrefixText
	use, newName := useOfName(ruleContext, ruleContext.Program, node, suggestedName)
	switch use {
	case nameInFile:
		text = interfacePrefixTakenText
	case nameGivenUp:
		text = interfacePrefixGivenUpText
		values["newName"] = newName
	case nameOfGlobal:
		text = interfacePrefixGlobalText
	case nameFree:
	}
	return rule.Message{Id: text.Id, Description: text.Render(values)}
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
