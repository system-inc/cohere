package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// interfacePrefixText is the rule's one message, whose wording lives in
// `policy/messages/typescript/consistency-no-interface-prefix.json`.
var interfacePrefixText = policy.MessageOf("nexus/consistency-no-interface-prefix", "interfacePrefix")

// ConsistencyNoInterfacePrefix refuses a type's name that opens with an `I` that only says interface.
//
//	valid:   interface OrderInterface { id: string }
//	valid:   interface IdentifierInterface { id: string }
//	valid:   type IpAddressType = string
//	valid:   interface IPhoneModelInterface { name: string }  (iPhone, a brand policy/Brands.json lists)
//	valid:   interface IFrameProperties { source: string }    (HTML's iframe)
//	invalid: interface IOrderInterface { id: string }
//	invalid: type IOrderType = { id: string }
//	invalid: class IOrder {}
//	invalid: enum IStatus { Open }
//
// The suffix nexus/consistency-require-type-suffix asks for says already what kind of type a name is, and the prefix
// puts a letter in front of the word a reader looks for. The two rules read a name's two ends, so `interface IOrder` is
// reported by both, and both messages name `OrderInterface`.
//
// # What it reports
//
// An interface, a type alias, a class or an enum, declared or a class expression's name, exported or not, whose name
// opens with an `I`, then a capital, then two small letters (withoutInterfacePrefix). `Identifier`, `IpAddress`, `IDs`
// and `IOStream` don't. A variable's name, a type parameter's and a function's are not read.
//
// # What it leaves
//
// A name that opens with a brand policy/Brands.json lists, the brand's small i written as the capital a type opens
// with: `IMessageThreadInterface`, `IPhoneModelType`. A name that opens with `IFrame`, HTML's iframe, whose I is a word
// of the element's name. The brand or the frame has to end there, so `IPadding` and `IFramework` are reported.
//
// A name someone else gave (isNamedElsewhere), as nexus/consistency-require-type-suffix leaves it: a declaration that
// merges with a library's, one that restates TypeScript's own `IArguments`, and an export of a module the program does
// not implement.
//
// # What it misses
//
// `IMessageInterface` may say iMessage, or may be a message with the prefix on. The name alone can't tell, so the rule
// says nothing of it, and nothing of a `Phone`, a `Pad`, a `Cloud` or a `Tunes` with the prefix on.
//
// # No fix
//
// A rename moves every use, across files the rule doesn't see, and the plain name may be taken.
var ConsistencyNoInterfacePrefix = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-no-interface-prefix",
	// The checker and the library reads answer whether a name is someone else's, and only for a name that has the
	// prefix.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		judge := func(node *ast.Node) {
			name := node.Name()
			if name == nil {
				return
			}
			plainName := withoutInterfacePrefix(name.Text())
			if plainName == name.Text() || isNamedElsewhere(ruleContext, node) {
				return
			}
			ruleContext.ReportNode(name, rule.Message{
				Id: interfacePrefixText.Id,
				Description: interfacePrefixText.Render(map[string]string{
					"name":          name.Text(),
					"suggestedName": nameWithTypeSuffix(node, plainName),
				}),
			})
		}
		return rule.Listeners{
			ast.KindInterfaceDeclaration: judge,
			ast.KindTypeAliasDeclaration: judge,
			ast.KindClassDeclaration:     judge,
			ast.KindClassExpression:      judge,
			ast.KindEnumDeclaration:      judge,
		}
	},
}
