package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// testMaterialReach is one place a file names another file or a folder: an import the program resolved, or a path
// written in the file and resolved against the file's own directory.
type testMaterialReach struct {
	// node is the import specifier or the path expression, where a finding about the reach sits.
	node *ast.Node
	// target is the absolute path reached, without a trailing separator.
	target string
	// resolvedImport is an import the program's module resolution resolved, so target is a file that exists.
	resolvedImport bool
	// baseOnly is a path held in a `const` that the file only builds longer paths on, `const text = join(__dirname,
	// 'text')` read as `join(text, 'a.md')`: a folder named that way is where paths start, never a folder read whole.
	baseOnly bool
}

// testMaterialPathDepth bounds how far a path is followed through the constants that hold it, so a constant defined
// from itself ends rather than recursing.
const testMaterialPathDepth = 8

// testMaterialReachesOf is every reach a file makes, in source order, from its resolved imports
// (testMaterialImportReachesOf) and the paths it writes.
//
// An import is the program's own module resolution, never a guess at extensions or aliases: `import()`, `require`,
// and `export from` are in the binder's list as an `import` is, and an import that lands in node_modules is a
// package's, never the project's. A path is a string the file resolves against its own directory:
//
//   - a literal starting `./` or `../`, anywhere it is written (`readFileSync('./fixtures/a.json')`,
//     `new URL('./fixtures/a.json', import.meta.url)`, an import nothing resolved);
//   - `join` or `resolve` of `__dirname` or `import.meta.dirname` and literal segments, and `dirname` of
//     `__filename`, `import.meta.filename` or `fileURLToPath(import.meta.url)`, followed through the `const` that
//     holds one, so `join(fixtures, 'a.json')` with `const fixtures = join(__dirname, 'fixtures')` reaches the file;
//   - a template that starts with one of those, `${__dirname}/fixtures`.
//
// A glob, `./fixtures/*.json`, reaches the folder before its first wildcard. A path the file computes from anything
// else, a variable or a call, reaches nothing, so a folder read only that way has files no reach names. A path held in
// a `const` that is only built on is marked baseOnly, since the longer paths are the reaches.
//
// projectRoot is the root a glob's wildcard is looked for from, so a folder above it is never read as the glob.
func testMaterialReachesOf(
	projectRoot string,
	sourceFile *ast.SourceFile,
	importReaches []testMaterialReach,
) []testMaterialReach {
	resolvedSpecifiers := make(map[*ast.Node]bool, len(importReaches))
	for _, reach := range importReaches {
		resolvedSpecifiers[reach.node] = true
	}
	reaches := append(
		slices.Clone(importReaches),
		testMaterialPathReachesOf(projectRoot, sourceFile, resolvedSpecifiers)...,
	)
	slices.SortStableFunc(reaches, func(left testMaterialReach, right testMaterialReach) int {
		return left.node.Pos() - right.node.Pos()
	})
	return reaches
}

// testMaterialImportReachesOf is a file's imports the program resolved into the project, as reaches: the half of
// testMaterialReachesOf the build reads for every file, since it is what tells test support from the product.
func testMaterialImportReachesOf(program rule.Program, sourceFile *ast.SourceFile) []testMaterialReach {
	var reaches []testMaterialReach
	for _, specifier := range sourceFile.Imports() {
		if specifier == nil || !ast.IsStringLiteralLike(specifier) {
			continue
		}
		resolved := program.ResolveModule(sourceFile, specifier)
		if !resolved.IsResolved() || resolved.IsExternalLibraryImport ||
			strings.Contains(resolved.ResolvedFileName, "/node_modules/") {
			continue
		}
		reaches = append(reaches, testMaterialReach{
			node: specifier,
			// The compiler names a resolved file by its normalized absolute path already.
			target:         resolved.ResolvedFileName,
			resolvedImport: true,
		})
	}
	return reaches
}

// testMaterialPathReachesOf is every path a file writes, by the forms testMaterialReachesOf lists, leaving out the
// import specifiers the program already resolved.
func testMaterialPathReachesOf(
	projectRoot string,
	sourceFile *ast.SourceFile,
	resolvedSpecifiers map[*ast.Node]bool,
) []testMaterialReach {
	fileName := sourceFile.FileName().AsString()
	reader := testMaterialReader{
		projectRoot: projectRoot,
		fileName:    fileName,
		directory:   tspath.GetDirectoryPath(fileName),
	}
	var reaches []testMaterialReach
	var identifiers map[string][]*ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
			if resolvedSpecifiers[node] || testMaterialIsPathSegment(node) {
				return false
			}
			if target, relative := reader.relativeLiteral(node.Text()); relative {
				reaches = append(reaches, testMaterialReach{node: node, target: target})
			}
			return false
		case ast.KindCallExpression, ast.KindNewExpression, ast.KindTemplateExpression:
			if testMaterialIsPathArgument(node) {
				// The path it builds is its caller's, judged whole there.
				break
			}
			if target, built := reader.path(node, 0); built && tspath.IsRootedDiskPath(target) {
				if identifiers == nil {
					identifiers = testMaterialIdentifiersOf(sourceFile)
				}
				reaches = append(reaches, testMaterialReach{
					node:     node,
					target:   testMaterialGlobFree(reader.projectRoot, target),
					baseOnly: testMaterialIsOnlyBuiltOn(node, identifiers),
				})
				return false
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return reaches
}

// testMaterialIdentifiersOf is every identifier in a file, by its name.
func testMaterialIdentifiersOf(sourceFile *ast.SourceFile) map[string][]*ast.Node {
	identifiers := map[string][]*ast.Node{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier {
			identifiers[node.Text()] = append(identifiers[node.Text()], node)
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return identifiers
}

// testMaterialIsOnlyBuiltOn reports whether a path is a `const`'s initializer and every reference to the constant
// starts a longer path: the first argument of a `join` or `resolve`, or a template's first piece.
func testMaterialIsOnlyBuiltOn(path *ast.Node, identifiers map[string][]*ast.Node) bool {
	declaration := path.Parent
	for declaration != nil && declaration.Kind == ast.KindParenthesizedExpression {
		declaration = declaration.Parent
	}
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) {
		return false
	}
	name := declaration.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		return false
	}
	references := 0
	for _, identifier := range identifiers[name.Text()] {
		if identifier == name || testMaterialConstantInitializer(identifier) != declaration.Initializer() {
			continue
		}
		references++
		parent := identifier.Parent
		for parent.Kind == ast.KindParenthesizedExpression {
			parent = parent.Parent
		}
		switch {
		case parent.Kind == ast.KindCallExpression && (testMaterialCalleeName(parent) == "join" ||
			testMaterialCalleeName(parent) == "resolve") && len(parent.Arguments()) > 1 &&
			ast.SkipParentheses(parent.Arguments()[0]) == identifier:
		case parent.Kind == ast.KindTemplateSpan && parent.Parent.AsTemplateExpression().Head.Text() == "" &&
			parent.Parent.AsTemplateExpression().TemplateSpans.Nodes[0] == parent:
		default:
			return false
		}
	}
	return references > 0
}

// testMaterialCalleeName is the name a call is made under: `join` for `join(...)` and `path.join(...)`.
func testMaterialCalleeName(call *ast.Node) string {
	callee := ast.SkipParentheses(call.Expression())
	switch callee.Kind {
	case ast.KindIdentifier:
		return callee.Text()
	case ast.KindPropertyAccessExpression:
		return callee.AsPropertyAccessExpression().Name().Text()
	}
	return ""
}

// testMaterialPathBuilders are the calls whose arguments are pieces of one path, judged whole at the call.
var testMaterialPathBuilders = map[string]bool{"join": true, "resolve": true, "dirname": true, "fileURLToPath": true}

// testMaterialIsPathArgument reports whether node is an argument of a call that builds a path, or of `new URL`, so
// the path is the outer call's and the piece reaches nothing alone.
func testMaterialIsPathArgument(node *ast.Node) bool {
	parent := node.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindCallExpression:
		return testMaterialPathBuilders[testMaterialCalleeName(parent)] && parent.Expression() != node
	case ast.KindNewExpression:
		expression := parent.AsNewExpression().Expression
		return expression.Kind == ast.KindIdentifier && expression.Text() == "URL" && expression != node
	case ast.KindTemplateSpan:
		return true
	}
	return false
}

// testMaterialIsPathSegment reports whether a literal is a later piece of a path a call builds, `'a.json'` in
// `join(fixtures, 'a.json')`, which is relative to the path before it and never to the reader. The first argument is
// where a path starts, so a relative literal there is resolved against the reader like any other.
func testMaterialIsPathSegment(literal *ast.Node) bool {
	if !testMaterialIsPathArgument(literal) {
		return false
	}
	parent := literal.Parent
	for parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent.Kind == ast.KindTemplateSpan {
		return true
	}
	arguments := parent.Arguments()
	return len(arguments) == 0 || ast.SkipParentheses(arguments[0]) != literal
}

// testMaterialConstantInitializer is the initializer of the `const` an identifier names, found by scope from the
// identifier outward, and nil when the name is a parameter, a `let`, or declared nowhere this can see. Read by syntax
// rather than the checker, which this rule never takes: a nearer parameter of the same name hides the constant, as
// it would at runtime.
func testMaterialConstantInitializer(identifier *ast.Node) *ast.Node {
	name := identifier.Text()
	for scope := identifier.Parent; scope != nil; scope = scope.Parent {
		if ast.IsFunctionLike(scope) {
			for _, parameter := range scope.Parameters() {
				if parameterName := parameter.Name(); parameterName != nil &&
					parameterName.Kind == ast.KindIdentifier && parameterName.Text() == name {
					return nil
				}
			}
		}
		if !scope.CanHaveStatements() {
			continue
		}
		for _, statement := range scope.Statements() {
			if statement.Kind != ast.KindVariableStatement {
				continue
			}
			list := statement.AsVariableStatement().DeclarationList
			for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
				declarationName := declaration.Name()
				if declarationName == nil || declarationName.Kind != ast.KindIdentifier ||
					declarationName.Text() != name {
					continue
				}
				if !ast.IsVarConst(declaration) {
					return nil
				}
				return declaration.Initializer()
			}
		}
	}
	return nil
}

// testMaterialGlobFree is a path cut before its first segment holding a wildcard, so a glob reaches the folder it
// reads: `/m/fixtures/*.json` is `/m/fixtures`. The wildcard is looked for in the path relative to projectRoot, climbs
// out of it kept, so a folder above the root whose name holds `[` or `{` is never read as a glob (#cqzwpnc).
func testMaterialGlobFree(projectRoot string, target string) string {
	relative := rule.RelativePathFromRoot(projectRoot, target)
	wildcard := strings.IndexAny(relative, "*?{[")
	if wildcard < 0 {
		return target
	}
	return tspath.RemoveTrailingDirectorySeparator(tspath.GetDirectoryPath(
		tspath.NormalizePath(tspath.CombinePaths(projectRoot, relative[:wildcard+1]))))
}
