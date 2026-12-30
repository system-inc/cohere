package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_types"
)

// tsDecisionsAllowed are the `.ts` decisions that are right to leave alone, by file (relative to the
// module) and the literal they name, each with why. A pinned file of ours or a framework's own file
// convention names one file or one tool's rule, and neither can be an Adamic `.a`. An entry marked
// pending is a decision its owner converts under that task; it leaves this list when it does.
var tsDecisionsAllowed = map[string]string{
	// A table keyed by extension, which its one reader looks up with the name source_name.TreatedAs gives.
	"internal/edit/write.go: .ts": "TypeScriptParsable reads its list with source_name.TreatedAs(fileName)",
	// The script extensions a test's `.Test` marker stands before, matched only against the name source_name.TreatedAs
	// gives, so `Dog.Test.a` reads as `Dog.Test.ts`.
	"internal/typescript_language/test_material/test_material.go: .ts": "IsTestFile and IsScenesFile match testFileExtensions against source_name.TreatedAs(name)",

	// A tool's disk walk with no program to ask, so it cannot tell Adamic source from a static library.
	"internal/typescript_language/rules/tailwind/collapse/readings_population.go: .ts":  "the readings oracle's corpus walk of a test tree, which readings.mjs repeats in Node and refuses unless the two agree, so it reads what that walk reads",
	"internal/typescript_language/rules/tailwind/tools/class_lists/class_lists.go: .ts": "the class list harvest's walk of a Tailwind consumer, which has no program",
	"internal/typescript_language/rules/tailwind/tsconfig_paths.go: .ts":                "tsconfig-paths-webpack-plugin's default extensions, which better-tailwindcss keeps; it resolves a stylesheet import and has never heard of .a",
	"internal/format/estree/tree_tests/tree_tests.go: .ts":                              "the kinds estree's gated format proof walks the tree for, which steward keys it by: its corpus is the TypeScript fixtures, and taking Adamic's .a sources into it is a change to what the proof judges, weighed on its own",
	"internal/format/native/tree_tests/tree_tests.go: .ts":                              "the kinds native's gated format proof walks the tree for, which steward keys it by: its corpus is the TypeScript fixtures, and taking Adamic's .a sources into it is a change to what the proof judges, weighed on its own",

	// Module resolution's extensions for an import written with none, which never reach an Adamic file: an import of
	// one names its `.a`.
	"internal/settings/settings_file/detection.go: .ts": "the extensions an extensionless import of a library's module is tried with, as module resolution tries them",

	// What Node loads by itself, which strips types from these endings alone and refuses any it doesn't know.
	"internal/typescript_language/rules/nexus/nexus_file_before_loader.go: .ts": "the endings Node resolves in an import with no loader, and Node loads no `.a` file",

	// One file, by its name in our trees: a pinned file is that file, never an Adamic one.
	"internal/typescript_language/rules/base/consistency_no_hand_built_declared_error.go: /BaseError.ts":        "Base's own BaseError.ts",
	"internal/typescript_language/rules/base/consistency_no_hand_built_declared_error.go: /CreateBaseErrors.ts": "Base's own CreateBaseErrors.ts",

	// A framework's own file convention: Next reads route.ts and its pageExtensions, which can't load .a.
	"internal/typescript_language/rules/structure/file_context.go: /route.ts": "Next's route handler file convention",
}

// tsDecision is one place cohere decides something on a name's `.ts` ending without asking
// source_name.TreatedAs.
type tsDecision struct {
	file    string
	line    int
	literal string
	how     string
}

func (decision tsDecision) key() string { return decision.file + ": " + decision.literal }

// endsLikeTypeScript reports whether a literal is a `.ts` ending a decision could hinge on: `.ts`
// itself or a name or suffix ending in it, but not a declaration-file ending, since an Adamic file is
// never a declaration.
func endsLikeTypeScript(literal string) bool {
	if !strings.HasSuffix(literal, ".ts") {
		return false
	}
	for _, declaration := range []string{".d.ts", ".d.cts", ".d.mts"} {
		if strings.HasSuffix(literal, declaration) {
			return false
		}
	}
	return true
}

// basicStringLiteral is a basic string literal's value, and whether the expression is one.
func basicStringLiteral(expression ast.Expr) (string, bool) {
	literal, isLiteral := expression.(*ast.BasicLit)
	if !isLiteral || literal.Kind != token.STRING {
		return "", false
	}
	value, unquoteError := strconv.Unquote(literal.Value)
	return value, unquoteError == nil
}

// callsSelector reports whether an expression is a call of package.function, by the names written.
func callsSelector(expression ast.Expr, packageName string, functions ...string) (*ast.CallExpr, bool) {
	call, isCall := expression.(*ast.CallExpr)
	if !isCall {
		return nil, false
	}
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector {
		return nil, false
	}
	identifier, isIdentifier := selector.X.(*ast.Ident)
	return call, isIdentifier && identifier.Name == packageName && slices.Contains(functions, selector.Sel.Name)
}

// treated reports whether an expression reads a name through source_name.TreatedAs anywhere inside it
// (filepath.Ext(source_name.TreatedAs(name)) included), or names the Adamic extension.
func treated(expression ast.Expr) bool {
	found := false
	ast.Inspect(expression, func(node ast.Node) bool {
		if call, isCall := node.(ast.Expr); isCall {
			if _, isTreated := callsSelector(call, "source_name", "TreatedAs"); isTreated {
				found = true
			}
		}
		return !found
	})
	if found {
		return true
	}
	if selector, isSelector := expression.(*ast.SelectorExpr); isSelector && selector.Sel.Name == "AdamicExtension" {
		return true
	}
	value, isLiteral := basicStringLiteral(expression)
	return isLiteral && value == ".a"
}

// tsDecisionsIn finds every `.ts` decision in a file that does not ask source_name.TreatedAs.
func tsDecisionsIn(fileSet *token.FileSet, file *ast.File, relative string) []tsDecision {
	var found []tsDecision
	add := func(node ast.Node, literal string, how string) {
		found = append(
			found,
			tsDecision{file: relative, line: fileSet.Position(node.Pos()).Line, literal: literal, how: how},
		)
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.CallExpr:
			if call, isSuffixCall := callsSelector(
				typed,
				"strings",
				"HasSuffix",
				"TrimSuffix",
				"CutSuffix",
			); isSuffixCall && len(call.Args) == 2 {
				if literal, isLiteral := basicStringLiteral(
					call.Args[1],
				); isLiteral && endsLikeTypeScript(literal) && !treated(call.Args[0]) {
					add(call, literal, "a suffix check on a name that is not source_name.TreatedAs")
				}
			}
			if call, isKind := callsSelector(
				typed,
				"core",
				"GetScriptKindFromFileName",
			); isKind && len(call.Args) == 1 && !treated(call.Args[0]) {
				add(
					call,
					"GetScriptKindFromFileName",
					"a script kind read from a name that is not source_name.TreatedAs, which is Unknown for `.a`",
				)
			}
			if call, isRegexp := callsSelector(
				typed,
				"regexp",
				"MustCompile",
				"Compile",
			); isRegexp && len(call.Args) == 1 {
				if literal, isLiteral := basicStringLiteral(
					call.Args[0],
				); isLiteral && strings.Contains(literal, `\.ts`) {
					add(
						call,
						literal,
						"a regexp on a `.ts` ending; check source_name.TreatedAs(name) with strings.HasSuffix instead",
					)
				}
			}
		case *ast.BinaryExpr:
			if typed.Op != token.EQL && typed.Op != token.NEQ {
				return true
			}
			for _, pair := range [][2]ast.Expr{{typed.X, typed.Y}, {typed.Y, typed.X}} {
				if literal, isLiteral := basicStringLiteral(
					pair[0],
				); isLiteral && literal == ".ts" && !treated(pair[1]) {
					add(typed, literal, "an extension compared with `.ts` that is not source_name.TreatedAs's")
				}
			}
		case *ast.SwitchStmt:
			if typed.Tag == nil || treated(typed.Tag) {
				return true
			}
			for _, statement := range typed.Body.List {
				clause, isClause := statement.(*ast.CaseClause)
				if !isClause {
					continue
				}
				for _, expression := range clause.List {
					if literal, isLiteral := basicStringLiteral(expression); isLiteral && literal == ".ts" {
						add(clause, literal, "a switch case on `.ts` over a value that is not source_name.TreatedAs's")
					}
				}
			}
		case *ast.CompositeLit:
			namesTypeScript, namesAdamic := false, false
			for _, element := range typed.Elts {
				value := element
				if keyValue, isKeyValue := element.(*ast.KeyValueExpr); isKeyValue {
					value = keyValue.Key
				}
				if literal, isLiteral := basicStringLiteral(value); isLiteral && literal == ".ts" {
					namesTypeScript = true
				}
				if treated(value) {
					namesAdamic = true
				}
			}
			if namesTypeScript && !namesAdamic {
				add(typed, ".ts", "an extension list or map that names `.ts` and not `.a`")
			}
		}
		return true
	})
	return found
}

// tsDecisions loads every package of the module and finds every `.ts` decision outside source_name, which is the one
// package allowed to decide on `.ts` directly, since it is where the answer lives.
//
// It reads the whole tree by design, so it reruns on every landing, as this package's other guards do. It moved here
// from internal/typescript_language/source_name (#0zdyk51), where it made that package rerun on every landing too.
func tsDecisions(test *testing.T) []tsDecision {
	test.Helper()
	moduleRoot, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	// Syntax alone, which reads every file go list selects and compiles nothing (#qnnnkbf).
	loaded, parseError := go_types.Parse(go_types.Configuration{Directory: moduleRoot}, "./...")
	if parseError != nil {
		test.Fatalf("loading the module: %v", parseError)
	}
	count := 0
	for _, loadedPackage := range loaded {
		for _, problem := range loadedPackage.Errors {
			test.Log(problem)
			count++
		}
	}
	if count > 0 {
		test.Fatalf("%d errors loading the module, so the walk would read a partial tree", count)
	}
	var found []tsDecision
	for _, loadedPackage := range loaded {
		if strings.HasSuffix(loadedPackage.ImportPath, "/internal/typescript_language/source_name") {
			continue
		}
		for index, file := range loadedPackage.Syntax {
			relative, relativePathError := filepath.Rel(moduleRoot, loadedPackage.Files[index])
			if relativePathError != nil {
				test.Fatal(relativePathError)
			}
			found = append(found, tsDecisionsIn(loadedPackage.FileSet, file, filepath.ToSlash(relative))...)
		}
	}
	sort.Slice(found, func(left, right int) bool {
		return found[left].file < found[right].file ||
			found[left].file == found[right].file && found[left].line < found[right].line
	})
	return found
}

// Every decision cohere makes on a name's `.ts` ending asks source_name.TreatedAs, so an Adamic `.a` file
// is decided as the same file named `.ts` would be (#6mhafvb). One that doesn't fails here by file and
// line, unless it is on the allowed list with its reason. And every allowed entry still exists, so the
// list can't keep a reason for a decision that has gone.
func TestEveryTypeScriptExtensionDecisionTreatsAdamicAsTypeScript(test *testing.T) {
	test.Parallel()
	seen := map[string]bool{}
	for _, decision := range tsDecisions(test) {
		seen[decision.key()] = true
		if _, isAllowed := tsDecisionsAllowed[decision.key()]; !isAllowed {
			test.Errorf(
				"%s:%d: %s (%q): ask source_name.TreatedAs, or add %q to tsDecisionsAllowed with why it can't be an Adamic file",
				decision.file,
				decision.line,
				decision.how,
				decision.literal,
				decision.key(),
			)
		}
	}
	for key := range tsDecisionsAllowed {
		if !seen[key] {
			test.Errorf("tsDecisionsAllowed names %q, which no longer exists: remove it", key)
		}
	}
}

// The guard sees each kind of decision it exists for, and passes each once it asks TreatedAs: the control
// that the module-wide pass above is a walk that could have failed.
func TestTheTypeScriptExtensionGuardSeesEachKindOfDecision(test *testing.T) {
	test.Parallel()
	source := `package probe
func probe(name, extension string) {
	_ = strings.HasSuffix(name, ".test.ts")
	_ = strings.HasSuffix(source_name.TreatedAs(name), ".test.ts")
	_ = extension == ".ts"
	_ = filepath.Ext(source_name.TreatedAs(name)) == ".ts"
	_ = []string{".ts", ".tsx"}
	_ = []string{".ts", ".tsx", ".a"}
	_ = map[string]bool{".ts": true}
	_ = regexp.MustCompile(` + "`" + `\.ts$` + "`" + `)
	_ = strings.HasSuffix(name, ".d.ts")
	switch filepath.Ext(name) {
	case ".ts", ".mts":
	}
	switch filepath.Ext(source_name.TreatedAs(name)) {
	case ".ts":
	}
	_ = core.GetScriptKindFromFileName(name)
	_ = core.GetScriptKindFromFileName(source_name.TreatedAs(name))
}`
	fileSet := token.NewFileSet()
	file, parseFileError := parser.ParseFile(fileSet, "probe.go", source, 0)
	if parseFileError != nil {
		test.Fatal(parseFileError)
	}
	var lines []string
	for _, decision := range tsDecisionsIn(fileSet, file, "probe.go") {
		lines = append(lines, fmt.Sprintf("%d %s", decision.line, decision.literal))
	}
	want := []string{"3 .test.ts", "5 .ts", "7 .ts", "9 .ts", "10 \\.ts$", "13 .ts", "18 GetScriptKindFromFileName"}
	if !slices.Equal(lines, want) {
		test.Fatalf("the guard found %v, want %v", lines, want)
	}
}
