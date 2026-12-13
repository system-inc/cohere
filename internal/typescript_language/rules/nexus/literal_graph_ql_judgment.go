package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// literalGraphQlJudgment is one file's state: where the program maps the module, and the local names the file's
// imports could call gql through.
type literalGraphQlJudgment struct {
	ruleContext rule.Context
	// modulePaths are where the program's `paths` map the module's name, each without an extension, and
	// caseSensitive whether its host tells file names apart by case.
	modulePaths   []string
	caseSensitive bool
	// functionNames are the local names of the file's named imports of gql, and namespaceNames those of its
	// namespace imports, from any module, since a re-export or a relative path can reach the module too.
	functionNames  map[string]bool
	namespaceNames map[string]bool
	// symbols are the callee symbols asked about so far, and whether each is the module's gql.
	symbols map[*ast.Symbol]bool
}

// newLiteralGraphQlJudgment is a file's judgment, nil for a file the rule declines: one in a program whose `paths`
// don't map the module, or one whose imports bind neither gql nor a namespace. program is the rule's own, handed in by
// name so the rule declares what this reads of it: its compiler options.
func newLiteralGraphQlJudgment(ruleContext rule.Context, program rule.Program) *literalGraphQlJudgment {
	modulePaths := mappedModulePaths(program.Options(), program.GetCurrentDirectory(), literalGraphQlModule)
	if len(modulePaths) == 0 {
		return nil
	}
	judgment := &literalGraphQlJudgment{
		ruleContext:    ruleContext,
		modulePaths:    modulePaths,
		caseSensitive:  program.UseCaseSensitiveFileNames(),
		functionNames:  map[string]bool{},
		namespaceNames: map[string]bool{},
		symbols:        map[*ast.Symbol]bool{},
	}
	for _, statement := range ruleContext.SourceFile.Statements.Nodes {
		bindings := imports.BindingsOf(statement)
		if bindings.Namespace != nil && bindings.Namespace.Name() != nil {
			judgment.namespaceNames[bindings.Namespace.Name().Text()] = true
		}
		for _, specifier := range bindings.Named {
			if imports.ImportedNameOf(specifier) == literalGraphQlFunction && specifier.Name() != nil {
				judgment.functionNames[specifier.Name().Text()] = true
			}
		}
	}
	if len(judgment.functionNames) == 0 && len(judgment.namespaceNames) == 0 {
		return nil
	}
	return judgment
}

// checkCall reports a call of gql whose first argument is not literal text, neither written as one nor typed as one.
func (judgment *literalGraphQlJudgment) checkCall(node *ast.Node) {
	call := node.AsCallExpression()
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
		return
	}
	argument := call.Arguments.Nodes[0]
	written := ast.SkipParentheses(argument)
	if isLiteralGraphQlText(written) || !judgment.isModuleFunction(call.Expression) ||
		judgment.hasOneStringLiteralType(written) {
		return
	}
	judgment.report(argument)
}

// hasOneStringLiteralType says whether an argument's type, as the checker reads it, is one string literal type, the
// type the parser reads its text from: a `const` bound to a string, or a template whose substitutions are all
// constants, which the checker folds into one string. A spread is never one, since its type is the array's. A
// `string`, a union of literals and a template literal type each leave the text unknown to the parser.
func (judgment *literalGraphQlJudgment) hasOneStringLiteralType(written *ast.Node) bool {
	if written.Kind == ast.KindSpreadElement {
		return false
	}
	// A union carries the flag of no member, so a union of literals is never one.
	argumentType := judgment.ruleContext.TypeChecker.GetTypeAtLocation(written)
	return type_checking.IsTypeFlagSet(argumentType, checker.TypeFlagsStringLiteral)
}

// checkTaggedTemplate reports a gql tagged template at its first substitution.
func (judgment *literalGraphQlJudgment) checkTaggedTemplate(node *ast.Node) {
	tagged := node.AsTaggedTemplateExpression()
	if tagged.Template.Kind != ast.KindTemplateExpression || !judgment.isModuleFunction(tagged.Tag) {
		return
	}
	spans := tagged.Template.AsTemplateExpression().TemplateSpans.Nodes
	judgment.report(spans[0].AsTemplateSpan().Expression)
}

// isLiteralGraphQlText says whether an argument is written as text the checker reads whole: a string literal or a
// template with no substitution.
func isLiteralGraphQlText(argument *ast.Node) bool {
	return argument.Kind == ast.KindStringLiteral || argument.Kind == ast.KindNoSubstitutionTemplateLiteral
}

// isModuleFunction says whether a callee, through parentheses, is the module's gql: a name one of the file's named
// imports of gql binds, or gql read off a name a namespace import binds, whose symbol the checker resolves to the
// module's gql (isModuleSymbol).
func (judgment *literalGraphQlJudgment) isModuleFunction(callee *ast.Node) bool {
	unwrapped := ast.SkipParentheses(callee)
	var nameNode *ast.Node
	switch unwrapped.Kind {
	case ast.KindIdentifier:
		if judgment.functionNames[unwrapped.Text()] {
			nameNode = unwrapped
		}
	case ast.KindPropertyAccessExpression:
		name := unwrapped.Name()
		receiver := ast.SkipParentheses(unwrapped.Expression())
		if name != nil && name.Kind == ast.KindIdentifier && name.Text() == literalGraphQlFunction &&
			receiver.Kind == ast.KindIdentifier && judgment.namespaceNames[receiver.Text()] {
			nameNode = name
		}
	}
	if nameNode == nil {
		return false
	}
	symbol := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(nameNode)
	if symbol == nil {
		return false
	}
	isModule, asked := judgment.symbols[symbol]
	if !asked {
		isModule = judgment.isModuleSymbol(symbol)
		judgment.symbols[symbol] = isModule
	}
	return isModule
}

// literalGraphQlAliasSteps bounds the walk along an import's chain of aliases, which the compiler keeps acyclic, so
// the walk ends whatever the chain.
const literalGraphQlAliasSteps = 64

// isModuleSymbol says whether a symbol, or one its chain of import and export aliases passes through, is named gql
// and declared in the file the program's `paths` map the module to: the module's own gql, or one it re-exports as gql
// from a file beside it.
func (judgment *literalGraphQlJudgment) isModuleSymbol(symbol *ast.Symbol) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	chainSymbol := symbol
	for step := 0; chainSymbol != nil && step < literalGraphQlAliasSteps; step++ {
		if chainSymbol.Name() == literalGraphQlFunction && judgment.isDeclaredInModule(chainSymbol) {
			return true
		}
		if chainSymbol.Flags()&ast.SymbolFlagsAlias == 0 || len(chainSymbol.Declarations()) == 0 {
			return false
		}
		chainSymbol = checker.CheckerGetImmediateAliasedSymbol(typeChecker, chainSymbol)
	}
	return false
}

// isDeclaredInModule says whether a symbol has a declaration and every one sits in the file the program's `paths`
// map the module to.
func (judgment *literalGraphQlJudgment) isDeclaredInModule(symbol *ast.Symbol) bool {
	if len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil ||
			!isMappedModuleFile(judgment.modulePaths, judgment.caseSensitive, file.FileName().AsString()) {
			return false
		}
	}
	return true
}

// report reports text handed to gql that isn't literal, with no fix: see CorrectnessRequireLiteralGraphql for why.
func (judgment *literalGraphQlJudgment) report(node *ast.Node) {
	judgment.ruleContext.ReportNode(node, rule.Message{
		Id:          literalGraphQlText.Id,
		Description: literalGraphQlText.Render(map[string]string{"module": literalGraphQlModule}),
	})
}
