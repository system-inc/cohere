package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// undeclaredKeyText and undeclaredSpreadKeyText are the rule's messages, for a key given through a property and
// through a spread, whose wording lives in `policy/messages/typescript/correctness-no-undeclared-component-key.json`.
var (
	undeclaredKeyText       = policy.MessageOf("nexus/correctness-no-undeclared-component-key", "undeclaredKey")
	undeclaredSpreadKeyText = policy.MessageOf("nexus/correctness-no-undeclared-component-key", "undeclaredSpreadKey")
)

// CorrectnessNoUndeclaredComponentKey refuses a key of an object given to a component whose type doesn't declare the
// key (#bpnrk8p). TypeScript refuses one in an object written in place, and only there: once the object is stored, or
// returned by a callback, an extra key passes in silence, and the component never reads it. So renaming a component's
// optional `label` to `title` leaves every such object writing `label`, with nothing to say so.
//
//	invalid: <Menu items={rows.map((row) => ({ id: row.id, selected: true }))} />    (the item declares isSelected)
//	invalid: const look = { size: 1, weight: 2 }; <Label look={look} />
//	invalid: const properties = { items: [], open: true }; <Menu {...properties} />
//	valid:   <Menu items={rows.map((row): MenuItemInterface => ({ id: row.id, isSelected: true }))} />
//	valid:   <Label look={{ size: 1, weight: 2 }} />       (the compiler refuses it already)
//	valid:   <Table rows={rows} />                         (Table's row type is inferred from these very rows)
//
// An inferred type's property still points at the key it was written at, through `map`, `useMemo`, a conditional or a
// function's return, where a written type's property points at the type. So each value a component is given is asked
// for its type, the keys of this file that type points at are looked for in the component's type, and the key itself is
// reported. Lists and nested objects are followed.
//
// The questions are the compiler's own, asked where it doesn't ask them: which types refuse an extra key
// (IsExcessPropertyCheckTarget), whether a type has a key (CheckerIsKnownProperty, which leaves a `data-` property
// alone), and whether it would take the object written in place, so `object` and `{}` take any.
//
// # What accounts for a key
//
// A key is left alone when the file shows it is meant: another component the object is given to declares it, the file
// reads that same key off the object, or the object is an argument whose written type declares it. The key is followed
// by its symbol and never by its name, so `other.selected` says nothing of this object's `selected`.
//
// # What it can't see
//
// An object made in another file is not judged: its key would be reported in a file that names no component. A key that
// another member of a union declares passes, as the compiler lets it. A component whose type is unknown is not judged,
// nor are its children, nor what a function given to it returns, nor an intersection such as Object.assign gives.
//
// No fix and no suggestion. Whether the key is a wrong name or the component's type lacks it is the author's to say.
var CorrectnessNoUndeclaredComponentKey = rule.Rule[rule.NoOptions]{
	Name:             "nexus/correctness-no-undeclared-component-key",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	NoListener:       rule.NoListenerDeclinesIrrelevantFiles,
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil ||
			ruleContext.SourceFile.LanguageVariant != core.LanguageVariantJSX {
			return nil
		}
		keys := newComponentKeys(ruleContext)
		gather := func(node *ast.Node) { keys.readers = append(keys.readers, node) }
		return rule.Listeners{
			ast.KindJsxAttribute: func(node *ast.Node) {
				initializer := node.AsJsxAttribute().Initializer
				if initializer != nil && initializer.Kind == ast.KindJsxExpression {
					keys.judge(node, initializer.AsJsxExpression().Expression)
				}
			},
			ast.KindJsxSpreadAttribute: func(node *ast.Node) {
				keys.judge(node, node.AsJsxSpreadAttribute().Expression)
			},
			ast.KindPropertyAccessExpression: gather,
			ast.KindElementAccessExpression:  gather,
			ast.KindObjectBindingPattern:     gather,
			ast.KindBinaryExpression: func(node *ast.Node) {
				if readsBinary(node.AsBinaryExpression()) {
					gather(node)
				}
			},
			ast.KindCallExpression: gather,
			ast.KindNewExpression:  gather,
			ast.KindEndOfFile:      func(_ *ast.Node) { keys.report() },
		}
	},
}
