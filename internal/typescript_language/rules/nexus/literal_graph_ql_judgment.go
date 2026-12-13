package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// literalGraphQlJudgment is one file's state: where the program maps each of nexus's gql modules, the local names the
// file's imports could call the older tag through, and the symbols asked about so far.
type literalGraphQlJudgment struct {
	ruleContext rule.Context
	// clientPaths and documentPaths are where the program's `paths` map the older tag's module and the typed gql's,
	// each without an extension, and empty for a module they don't map. caseSensitive is whether the program's host
	// tells file names apart by case.
	clientPaths   []string
	documentPaths []string
	caseSensitive bool
	// functionNames are the local names of the file's named imports of gql, and namespaceNames those of its
	// namespace imports, from any module, since a re-export or a relative path can reach the older tag too.
	functionNames  map[string]bool
	namespaceNames map[string]bool
	// clientSymbols are the callee symbols asked about so far, and whether each is the older tag, and tagTypes the
	// symbols of callee types asked about so far, and whether each is the typed gql's interface.
	clientSymbols map[*ast.Symbol]bool
	tagTypes      map[*ast.Symbol]bool
}

// newLiteralGraphQlJudgment is a file's judgment, nil for a file the rule declines: one in a program whose `paths` map
// neither module, or one in a program that maps the older tag's alone whose imports bind neither gql nor a namespace.
// program is the rule's own, handed in by name so the rule declares what this reads of it: its compiler options.
func newLiteralGraphQlJudgment(ruleContext rule.Context, program rule.Program) *literalGraphQlJudgment {
	options := program.Options()
	currentDirectory := program.GetCurrentDirectory()
	judgment := &literalGraphQlJudgment{
		ruleContext:    ruleContext,
		clientPaths:    mapped_module.Paths(options, currentDirectory, literalGraphQlClientModule),
		documentPaths:  mapped_module.Paths(options, currentDirectory, literalGraphQlDocumentModule),
		caseSensitive:  program.UseCaseSensitiveFileNames(),
		functionNames:  map[string]bool{},
		namespaceNames: map[string]bool{},
		clientSymbols:  map[*ast.Symbol]bool{},
		tagTypes:       map[*ast.Symbol]bool{},
	}
	if len(judgment.clientPaths) > 0 {
		for _, statement := range ruleContext.SourceFile.Statements.Nodes {
			bindings := imports.BindingsOf(statement)
			if bindings.Namespace != nil && bindings.Namespace.Name() != nil {
				judgment.namespaceNames[bindings.Namespace.Name().Text()] = true
			}
			for _, specifier := range bindings.Named {
				if imports.ImportedNameOf(specifier) == literalGraphQlClientFunction && specifier.Name() != nil {
					judgment.functionNames[specifier.Name().Text()] = true
				}
			}
		}
	}
	if len(judgment.documentPaths) == 0 && len(judgment.functionNames) == 0 && len(judgment.namespaceNames) == 0 {
		return nil
	}
	return judgment
}

// checkCall reports a call of either gql whose first argument is not literal text, neither written as one nor typed
// as one.
func (judgment *literalGraphQlJudgment) checkCall(node *ast.Node) {
	call := node.AsCallExpression()
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
		return
	}
	argument := call.Arguments.Nodes[0]
	written := ast.SkipParentheses(argument)
	if isLiteralGraphQlText(written) {
		return
	}
	module := ""
	switch {
	case judgment.isClientFunction(call.Expression):
		module = literalGraphQlClientModule
	case judgment.isDocumentTag(call.Expression):
		module = literalGraphQlDocumentModule
	default:
		return
	}
	if judgment.hasOneStringLiteralType(written) {
		return
	}
	judgment.report(argument, module)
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

// checkTaggedTemplate reports the older tag's tagged template at its first substitution. The typed gql takes its text
// as a call alone, since a tagged template's strings are typed as TemplateStringsArray, never as their text.
func (judgment *literalGraphQlJudgment) checkTaggedTemplate(node *ast.Node) {
	tagged := node.AsTaggedTemplateExpression()
	if tagged.Template.Kind != ast.KindTemplateExpression || !judgment.isClientFunction(tagged.Tag) {
		return
	}
	spans := tagged.Template.AsTemplateExpression().TemplateSpans.Nodes
	judgment.report(spans[0].AsTemplateSpan().Expression, literalGraphQlClientModule)
}

// isLiteralGraphQlText says whether an argument is written as text the checker reads whole: a string literal or a
// template with no substitution.
func isLiteralGraphQlText(argument *ast.Node) bool {
	return argument.Kind == ast.KindStringLiteral || argument.Kind == ast.KindNoSubstitutionTemplateLiteral
}

// isDocumentTag says whether a callee, through parentheses, is a typed gql or its fragment member: an expression
// whose type, as the checker reads it, is the typed gql's interface, or `fragment` read off one. Its name is never
// read, since a project binds its gql under any name, `export const gql = graphQlFor(Schema)`, and hands it on.
func (judgment *literalGraphQlJudgment) isDocumentTag(callee *ast.Node) bool {
	if len(judgment.documentPaths) == 0 {
		return false
	}
	unwrapped := ast.SkipParentheses(callee)
	if unwrapped.Kind == ast.KindPropertyAccessExpression {
		name := unwrapped.Name()
		if name != nil && name.Kind == ast.KindIdentifier && name.Text() == literalGraphQlFragmentMember &&
			judgment.hasTagType(ast.SkipParentheses(unwrapped.Expression())) {
			return true
		}
	}
	return judgment.hasTagType(unwrapped)
}

// hasTagType says whether an expression's type is the typed gql's interface: a type whose symbol is named
// GraphQlTagInterface and declared in the file the program's `paths` map the typed gql's module to.
func (judgment *literalGraphQlJudgment) hasTagType(expression *ast.Node) bool {
	symbol := checker.SymbolOfType(judgment.ruleContext.TypeChecker.GetTypeAtLocation(expression))
	if symbol == nil {
		return false
	}
	isTag, asked := judgment.tagTypes[symbol]
	if !asked {
		isTag = symbol.Name() == literalGraphQlTagInterface && judgment.isDeclaredIn(judgment.documentPaths, symbol)
		judgment.tagTypes[symbol] = isTag
	}
	return isTag
}

// isClientFunction says whether a callee, through parentheses, is the older tag: a name one of the file's named
// imports of gql binds, or gql read off a name a namespace import binds, whose symbol the checker resolves to the
// older tag (isClientSymbol).
func (judgment *literalGraphQlJudgment) isClientFunction(callee *ast.Node) bool {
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
		if name != nil && name.Kind == ast.KindIdentifier && name.Text() == literalGraphQlClientFunction &&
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
	isClient, asked := judgment.clientSymbols[symbol]
	if !asked {
		isClient = judgment.isClientSymbol(symbol)
		judgment.clientSymbols[symbol] = isClient
	}
	return isClient
}

// literalGraphQlAliasSteps bounds the walk along an import's chain of aliases, which the compiler keeps acyclic, so
// the walk ends whatever the chain.
const literalGraphQlAliasSteps = 64

// isClientSymbol says whether a symbol, or one its chain of import and export aliases passes through, is named gql
// and declared in the file the program's `paths` map the older tag's module to: the module's own gql, or one it
// re-exports as gql from a file beside it.
func (judgment *literalGraphQlJudgment) isClientSymbol(symbol *ast.Symbol) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	chainSymbol := symbol
	for step := 0; chainSymbol != nil && step < literalGraphQlAliasSteps; step++ {
		if chainSymbol.Name() == literalGraphQlClientFunction &&
			judgment.isDeclaredIn(judgment.clientPaths, chainSymbol) {
			return true
		}
		if chainSymbol.Flags()&ast.SymbolFlagsAlias == 0 || len(chainSymbol.Declarations()) == 0 {
			return false
		}
		chainSymbol = checker.CheckerGetImmediateAliasedSymbol(typeChecker, chainSymbol)
	}
	return false
}

// isDeclaredIn says whether a symbol has a declaration and every one sits in the file a module's paths name.
func (judgment *literalGraphQlJudgment) isDeclaredIn(modulePaths []string, symbol *ast.Symbol) bool {
	if len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil ||
			!mapped_module.IsFile(modulePaths, judgment.caseSensitive, file.FileName().AsString()) {
			return false
		}
	}
	return true
}

// report reports text handed to the gql of module that isn't literal, with no fix: see CorrectnessRequireLiteralGraphql
// for why.
func (judgment *literalGraphQlJudgment) report(node *ast.Node, module string) {
	judgment.ruleContext.ReportNode(node, rule.Message{
		Id:          literalGraphQlText.Id,
		Description: literalGraphQlText.Render(map[string]string{"module": module}),
	})
}
