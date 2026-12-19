package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// apiFunctionModule is the module Nexus declares its API function's base class in, as every file imports it.
const apiFunctionModule = "@nexus/source/api/ApiFunction"

// apiFunctionClassName is the name apiFunctionModule exports the base class under.
const apiFunctionClassName = "ApiFunction"

// apiFunctionIdentifierProperty is the declaration's property holding the function's identifier.
const apiFunctionIdentifierProperty = "identifier"

// apiFunctionExportNameId is the rule's one message id.
const apiFunctionExportNameId = "exportNotNamedForIdentifier"

// apiFunctionExportNameText is the rule's message, whose wording lives in
// `policy/messages/consistency-require-api-function-export-name.json`.
var apiFunctionExportNameText = policy.MessageOf(
	"nexus/consistency-require-api-function-export-name",
	apiFunctionExportNameId,
)

// apiFunctionBaseDepth bounds the walk up a class's `extends` chain, as constructsAContainer's is bounded, so a
// chain the checker can't break still ends.
const apiFunctionBaseDepth = 16

// ConsistencyRequireApiFunctionExportName reports an exported API function whose name isn't its identifier followed
// by its class's name (#9epwj86).
//
//	valid:   export const PostApiReadFunction = new ApiReadFunction({ identifier: 'Post', ... });
//	invalid: export const GetPostApiReadFunction = new ApiReadFunction({ identifier: 'Post', ... });
//	invalid: export const PostApiWriteFunction = new ApiReadFunction({ identifier: 'Post', ... });
//
// An API function is a value a module exports and every client imports, declared once with the identifier its
// projections derive from: its HTTP route, its command, its tool. The export's name says the same thing twice, the
// identifier and then the kind of function, so whoever reads `PostApiReadFunction` anywhere knows which request it
// is and that it only reads, and the two can't drift.
//
// # What it judges
//
// A `const` a module's top level exports with the `export` keyword, declared by a plain name and holding `new C(...)`
// directly, where C is Nexus's `ApiFunction` class or a class whose `extends` chain reaches it. The class is resolved
// by symbol through the checker, through any import alias or namespace import, and each base along the chain is
// resolved the same way, so a class of that name declared anywhere else is no API function. The expected name is the
// identifier, then C's own declared name: a subclass two levels down, `new ApiReadStreamFunction(...)`, is named for
// itself, `WatchApiReadStreamFunction`, never for a base.
//
// A local, a name exported through an `export { ... }` clause, and a construction wrapped in a cast or a call are not
// judged, nor is a class with no name of its own to read.
//
// # What it can't check
//
// The identifier must be a string literal in the first argument's object literal: `{ identifier: 'Post' }`. Where the
// first argument is no object literal, holds no such property, holds one of another value, or spreads another object
// after it that may carry its own, the rule can't tell what the identifier is and reports nothing. Nexus's own
// `apiFunctionsOf` checks a module's exports against their identifiers at run time, so a name this rule can't read is
// still checked there.
//
// # Which programs
//
// Only one whose `paths` map `@nexus/source/api/ApiFunction` to a file that exports a class named `ApiFunction`, read
// through the checker by name and kind. Nothing of the class's members is read. That file, by its path and its text,
// is the rule's program fingerprint.
//
// # No fix
//
// Renaming an export moves every file that imports it, so the message names the expected name and the rename is the
// author's.
var ConsistencyRequireApiFunctionExportName = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-api-function-export-name",

	// The class a construction names, and each base it extends, are resolved by symbol.
	NeedsTypeChecker: true,

	// The module's file is where the program's `paths` map its name, a compiler option, and what it exports is a read
	// of that other file, so its text is the program fingerprint. A class's declaration and its bases are read through
	// the checker in the file's import closure, which the findings cache keys on.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: apiFunctionExportNameFingerprint,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := &apiFunctionExportNameJudgment{ruleContext: ruleContext, program: ruleContext.Program}
		return rule.Listeners{
			ast.KindVariableStatement: judgment.checkVariables,
		}
	},
}

// apiFunctionExportNameFingerprint is the rule's program fingerprint: the path and text of each file the module's
// name maps to.
func apiFunctionExportNameFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{apiFunctionModule})
}

// apiFunctionExportNameJudgment is one file's state: Nexus's ApiFunction class, read of the program on the first
// construction the rule judges, since most files have none.
type apiFunctionExportNameJudgment struct {
	ruleContext rule.Context
	// program is the rule's own, handed in by name so the rule declares what this reads of it: its `paths`, a compiler
	// option, and the file the module's name maps to.
	program rule.Program
	// programRead is whether the program was read yet.
	programRead bool
	// base is the class the module exports as ApiFunction, nil when the program's Nexus exports none.
	base *ast.Symbol
}

// readProgram reads Nexus's ApiFunction class once for the file.
func (judgment *apiFunctionExportNameJudgment) readProgram() {
	if judgment.programRead {
		return
	}
	judgment.programRead = true
	judgment.base = mapped_module.Export(judgment.program, judgment.ruleContext.TypeChecker, apiFunctionModule,
		apiFunctionClassName, ast.SymbolFlagsClass)
}

// checkVariables judges each const an exported top-level statement declares by a plain name.
func (judgment *apiFunctionExportNameJudgment) checkVariables(node *ast.Node) {
	if node.Parent == nil || node.Parent.Kind != ast.KindSourceFile || !module.IsExported(node) {
		return
	}
	declarationList := node.AsVariableStatement().DeclarationList
	if declarationList == nil || declarationList.Flags&ast.NodeFlagsBlockScoped != ast.NodeFlagsConst {
		return
	}
	for _, declarationNode := range declarationList.AsVariableDeclarationList().Declarations.Nodes {
		declaration := declarationNode.AsVariableDeclaration()
		name := declaration.Name()
		if name == nil || name.Kind != ast.KindIdentifier || declaration.Initializer == nil ||
			declaration.Initializer.Kind != ast.KindNewExpression {
			continue
		}
		judgment.judgeConstruction(name, declaration.Initializer.AsNewExpression())
	}
}

// judgeConstruction reports a const holding `new C({ identifier: '...' })` whose name isn't the identifier followed
// by C's own name, where C is ApiFunction or extends it.
func (judgment *apiFunctionExportNameJudgment) judgeConstruction(name *ast.Node, construction *ast.NewExpression) {
	identifier, readable := apiFunctionIdentifierOf(construction)
	if !readable {
		return
	}
	judgment.readProgram()
	if judgment.base == nil {
		return
	}
	class := judgment.classOf(construction.Expression)
	if class == nil || class.Name() == nil || !judgment.extendsBase(class) {
		return
	}
	expected := identifier + class.Name().Text()
	if name.Text() == expected {
		return
	}
	judgment.ruleContext.ReportNode(name, rule.Message{
		Id: apiFunctionExportNameId,
		Description: apiFunctionExportNameText.Render(map[string]string{
			"name":       name.Text(),
			"expected":   expected,
			"identifier": identifier,
			"class":      class.Name().Text(),
		}),
	})
}

// apiFunctionIdentifierOf is the string literal a construction's first argument holds under `identifier`, and
// whether there is one to read: the first argument is an object literal whose last `identifier` property holds a
// string literal, with no spread after it that may carry another.
func apiFunctionIdentifierOf(construction *ast.NewExpression) (string, bool) {
	if construction.Arguments == nil || len(construction.Arguments.Nodes) == 0 {
		return "", false
	}
	declaration := construction.Arguments.Nodes[0]
	if declaration.Kind != ast.KindObjectLiteralExpression {
		return "", false
	}
	identifier, readable := "", false
	for _, property := range declaration.AsObjectLiteralExpression().Properties.Nodes {
		switch property.Kind {
		case ast.KindSpreadAssignment:
			identifier, readable = "", false
		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
			propertyName, named := ast.TryGetTextOfPropertyName(property.Name())
			if !named || propertyName != apiFunctionIdentifierProperty {
				continue
			}
			identifier, readable = "", false
			if property.Kind != ast.KindPropertyAssignment {
				continue
			}
			value := property.AsPropertyAssignment().Initializer
			if value != nil &&
				(value.Kind == ast.KindStringLiteral || value.Kind == ast.KindNoSubstitutionTemplateLiteral) {
				identifier, readable = value.Text(), true
			}
		}
	}
	return identifier, readable
}

// classOf is the class declaration an expression names, resolved by symbol through any alias, or nil.
func (judgment *apiFunctionExportNameJudgment) classOf(expression *ast.Node) *ast.Node {
	symbol := judgment.symbolOf(expression)
	if symbol == nil {
		return nil
	}
	for _, declaration := range symbol.Declarations() {
		if declaration.Kind == ast.KindClassDeclaration {
			return declaration
		}
	}
	return nil
}

// symbolOf is the symbol an expression names, followed through any alias.
func (judgment *apiFunctionExportNameJudgment) symbolOf(expression *ast.Node) *ast.Symbol {
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.GetSymbolAtLocation(expression)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	return symbol
}

// extendsBase says whether a class is Nexus's ApiFunction or reaches it through its `extends` chain, each step
// resolved by symbol, within apiFunctionBaseDepth steps.
func (judgment *apiFunctionExportNameJudgment) extendsBase(class *ast.Node) bool {
	for depth := 0; class != nil && depth < apiFunctionBaseDepth; depth++ {
		if judgment.ruleContext.TypeChecker.GetSymbolOfDeclaration(class) == judgment.base {
			return true
		}
		base := ast.GetClassExtendsHeritageElement(class)
		if base == nil {
			return false
		}
		class = judgment.classOf(base.AsExpressionWithTypeArguments().Expression)
	}
	return false
}
