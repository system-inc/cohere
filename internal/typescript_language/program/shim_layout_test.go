package program_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

const layoutDriftAdvice = "\n" +
	"The mirror in shim/checker/shim.go has drifted from upstream's layout, so this accessor is " +
	"reading a different field.\n" +
	"Two causes are worth separating. If `go run ./internal/typescript_language/tools/generate_shims` now refuses, " +
	"a substitution in shim/checker/extra-shim.json no longer matches the size or alignment of the upstream type it " +
	"replaces, and its message names which one.\n" +
	"If the generator is happy and this still fails, the drift is one size alone cannot see: a " +
	"stand-in of the right width in the wrong field order, or an upstream reordering that left the " +
	"struct the same size. Compare the mirror against upstream's struct field by field."

// TestShimFieldAccessorsReadTheFieldsTheyName guards every shim accessor that is reached through an
// unsafe pointer cast rather than through a method.
//
// `shim/checker/shim.go` mirrors five upstream structs and reads sixteen of their fields by casting
// the real struct to that mirror. Those sixteen are the whole unsafe surface: every other accessor in
// the file is a `//go:linkname` to an upstream method and reads nothing by offset. The cast is only
// correct while the mirror reproduces upstream's field offsets exactly, and nothing about it fails
// loudly when it does not: the read returns whatever value happens to sit at the wrong offset, which
// is a perfectly valid value of the right Go type that simply is not the field asked for.
//
// That is not hypothetical. The mirror substitutes stand-in types for upstream's unexported ones,
// configured in `shim/checker/extra-shim.json`, and `checker.symbolArenaLinkStore` was substituted
// with `core.PagedLinkStore`. Upstream's type is a PagedLinkStore of pointers and an Arena of
// values, so the stand-in was 24 bytes short at field 99 of 319 and every field after it read at
// the wrong offset. `NumberTypeOfChecker` returned the `null` type and `BooleanTypeOfChecker`
// returned `false`.
//
// Nothing in the tree noticed. Every package compiled, every test passed, and the only symptom was
// that `no-for-in-array` reported nothing on any input, because its whole predicate asks whether a
// type has an index signature keyed by `NumberTypeOfChecker`. It asked for a `null` index, got nil
// for every input in existence, and declined the entire corpus. A rule that is present and blind is
// the exact failure this project exists to prevent, and it arrived from a layout drift two packages
// away from any rule.
//
// Two properties of that defect set the standard every assertion here has to meet. The field names
// aligned at all 319 positions and only a type was wrong, so a name-by-name comparison would have
// called the mirror correct. And `numberType` returning the `null` type is non-nil, so a nil check
// passes straight through it. Every case below therefore asserts what the value is (the checker's
// own name for a type, a specific flag set, the actual parameter names), never merely that it is
// present. Where a field's correct value cannot be pinned that way, this says so rather than
// spending a weak assertion that reads as coverage.
//
// The generator refuses a substitution whose size or alignment does not match upstream, which is a
// stronger and earlier check than this one: it fails before the wrong code exists, and it covers
// substitutions no accessor reads today. This test covers what that check cannot see. A stand-in of
// the right size in the wrong order, or an upstream field reordering that keeps the struct the same
// size, moves these fields without changing any size the generator compares.
func TestShimFieldAccessorsReadTheFieldsTheyName(test *testing.T) {
	test.Parallel()
	fileChecker, sourceFile, release := buildLayoutSubject(test)
	defer release()

	declaredTypes, valueTypes := layoutSubjectTypes(test, fileChecker, sourceFile)

	// --- Checker: numberType, stringType, booleanType, globalRegExpType, undefinedType ----------
	//
	// TypeToString is the checker's own name for a type, so this compares what the accessor
	// returned against what the checker calls it rather than against another shim read.
	checkerCases := []struct {
		accessor string
		actual   *checker.Type
		want     string
	}{
		{"NumberTypeOfChecker", checker.NumberTypeOfChecker(fileChecker), "number"},
		{"StringTypeOfChecker", checker.StringTypeOfChecker(fileChecker), "string"},
		{"BooleanTypeOfChecker", checker.BooleanTypeOfChecker(fileChecker), "boolean"},
		{"GlobalRegExpTypeOfChecker", checker.GlobalRegExpTypeOfChecker(fileChecker), "RegExp"},
		{"UndefinedTypeOfChecker", checker.UndefinedTypeOfChecker(fileChecker), "undefined"},
	}
	for _, testCase := range checkerCases {
		if testCase.actual == nil {
			test.Fatalf("%s returned nil, so the struct mirror in shim/checker no longer matches "+
				"upstream's Checker layout", testCase.accessor)
		}
		if got := fileChecker.TypeToString(testCase.actual); got != testCase.want {
			test.Fatalf("%s returned the %q type rather than %q.%s", testCase.accessor, got,
				testCase.want, layoutDriftAdvice)
		}
	}

	// --- Checker: globals --------------------------------------------------------------------------
	//
	// The global symbol table is asserted through the entry it must hold under a known name: lib's
	// RegExp, an interface whose declared type is the very type the checker keeps in globalRegExpType.
	// A shifted read lands on some other table or map, which either has no `RegExp` entry or holds one
	// whose declared type is not that same type. The fixture is a module, so its own `Box` must be absent.
	globals := checker.GlobalsOfChecker(fileChecker)
	if globals == nil || globals.Len() == 0 {
		test.Fatalf("GlobalsOfChecker returned an empty table.%s", layoutDriftAdvice)
	}
	regExpGlobal := globals.Get("RegExp")
	if regExpGlobal == nil {
		test.Fatalf("GlobalsOfChecker returned a table of %d entries with no `RegExp`.%s", globals.Len(),
			layoutDriftAdvice)
	}
	if regExpGlobal.Flags()&ast.SymbolFlagsInterface == 0 {
		test.Fatalf("GlobalsOfChecker's `RegExp` has flags %v, which do not include SymbolFlagsInterface.%s",
			regExpGlobal.Flags(), layoutDriftAdvice)
	}
	if checker.CheckerGetDeclaredTypeOfSymbol(fileChecker, regExpGlobal) !=
		checker.GlobalRegExpTypeOfChecker(fileChecker) {
		test.Fatalf("GlobalsOfChecker's `RegExp` declares a type other than the checker's globalRegExpType.%s",
			layoutDriftAdvice)
	}
	if boxGlobal := globals.Get("Box"); boxGlobal != nil {
		test.Fatalf("GlobalsOfChecker holds the module's own `Box`, so the table read is not the globals.%s",
			layoutDriftAdvice)
	}

	// --- Checker: diagnostics, DiagnosticsCollection: count -----------------------------------------
	//
	// Upstream keeps two collections side by side, its errors and its suggestions, and answers for the errors alone in
	// GetGlobalDiagnostics. So an error put in the one read here has to come back from there, and one more is counted.
	raised := checker.DiagnosticsOfChecker(fileChecker)
	held := ast.CountOfDiagnosticsCollection(raised)
	if listed := len(raised.GetDiagnostics()); held != listed {
		test.Fatalf("CountOfDiagnosticsCollection returned %d for a collection of %d.%s", held, listed,
			layoutDriftAdvice)
	}
	planted := raised.Add(ast.NewExternalDiagnostic(nil, core.UndefinedTextRange(), "layout", 1, 1, "planted"))
	if !slices.Contains(fileChecker.GetGlobalDiagnostics(), planted) {
		test.Fatalf("DiagnosticsOfChecker returned a collection that is not the checker's errors.%s", layoutDriftAdvice)
	}
	if got := ast.CountOfDiagnosticsCollection(raised); got != held+1 {
		test.Fatalf("CountOfDiagnosticsCollection returned %d after one more error than %d.%s", got, held,
			layoutDriftAdvice)
	}

	// --- Checker: flowAnalysisDisabled ---------------------------------------------------------------
	//
	// Read by its address, for a walk that clears it. Set, the checker answers `any` for a reference before it looks at
	// one. Clear, a node it holds no flow for has the type it was declared with, so both answers are the field's.
	isDisabled := checker.FlowAnalysisDisabledOfChecker(fileChecker)
	declared := checker.StringTypeOfChecker(fileChecker)
	for value, want := range map[bool]string{true: "any", false: "string"} {
		*isDisabled = value
		answer := checker.CheckerGetFlowTypeOfReferenceEx(fileChecker, sourceFile.EndOfFileToken, declared, declared,
			nil, nil)
		if got := fileChecker.TypeToString(answer); got != want {
			test.Fatalf("with FlowAnalysisDisabledOfChecker set to %t a reference is %q, not %q.%s", value, got, want,
				layoutDriftAdvice)
		}
	}
	*isDisabled = false

	// --- Checker: currentNode ------------------------------------------------------------------------
	//
	// Set by a walk, for an error to have the place of the file a rule is about. Upstream puts one there that it raises
	// for whoever asks, a type too deep among them, so the node set here is the place such an error has.
	current := checker.CurrentNodeOfChecker(fileChecker)
	if *current != nil {
		test.Fatalf("CurrentNodeOfChecker is %v between two questions, not nothing.%s", *current, layoutDriftAdvice)
	}
	*current = sourceFile.EndOfFileToken
	checker.CheckerCheckDeferredNode(fileChecker, sourceFile.EndOfFileToken)
	if *current != sourceFile.EndOfFileToken {
		test.Fatalf("CurrentNodeOfChecker was not put back by a check of another node.%s", layoutDriftAdvice)
	}
	*current = nil

	// --- Type: flags, objectFlags, symbol, alias -------------------------------------------------
	//
	// `flags` and `objectFlags` are checked against a type whose name the checker states
	// independently, so a wrong offset has to produce the exactly right flag set to pass. A literal
	// and an object type are both used because they occupy different flag bits: a single subject
	// would let a stuck value satisfy the assertion.
	numberLiteral := valueTypes["numberLiteralValue"]
	if numberLiteral == nil {
		test.Fatal("the fixture produced no type for numberLiteralValue, so nothing below is measured")
	}
	if got := fileChecker.TypeToString(numberLiteral); got != "1" {
		test.Fatalf("the fixture subject numberLiteralValue is the %q type, not the number literal "+
			"this test was written against", got)
	}
	if flags := checker.FlagsOfType(numberLiteral); flags&checker.TypeFlagsNumberLiteral == 0 {
		test.Fatalf("FlagsOfType on the `1` literal returned %v, which does not include "+
			"TypeFlagsNumberLiteral.%s", flags, layoutDriftAdvice)
	}
	if flags := checker.FlagsOfType(numberLiteral); flags&checker.TypeFlagsObject != 0 {
		test.Fatalf("FlagsOfType on the `1` literal returned %v, which wrongly includes "+
			"TypeFlagsObject.%s", flags, layoutDriftAdvice)
	}

	boxInstance := valueTypes["boxValue"]
	if boxInstance == nil {
		test.Fatal("the fixture produced no type for boxValue")
	}
	if flags := checker.FlagsOfType(boxInstance); flags&checker.TypeFlagsObject == 0 {
		test.Fatalf("FlagsOfType on an interface instance returned %v, which does not include "+
			"TypeFlagsObject.%s", flags, layoutDriftAdvice)
	}
	// `Box` is a declared interface, so its instance carries ObjectFlagsReference; a plain object
	// literal type does not. Asserting one flag present and one absent means a stuck or shifted
	// read cannot satisfy both.
	boxObjectFlags := checker.ObjectFlagsOfType(boxInstance)
	if boxObjectFlags&checker.ObjectFlagsReference == 0 {
		test.Fatalf("ObjectFlagsOfType on the Box<string> instance returned %v, which does not include "+
			"ObjectFlagsReference.%s", boxObjectFlags, layoutDriftAdvice)
	}
	if boxObjectFlags&checker.ObjectFlagsTuple != 0 {
		test.Fatalf("ObjectFlagsOfType on the Box<string> instance returned %v, which wrongly includes "+
			"ObjectFlagsTuple.%s", boxObjectFlags, layoutDriftAdvice)
	}

	// `symbol` is asserted by its name, which is the check the historical defect would have failed:
	// a shifted read yields some other valid *ast.Symbol, and only its name distinguishes them.
	boxSymbol := checker.SymbolOfType(boxInstance)
	if boxSymbol == nil {
		test.Fatalf("SymbolOfType on the Box<string> instance returned nil.%s", layoutDriftAdvice)
	}
	if boxSymbol.Name() != "Box" {
		test.Fatalf("SymbolOfType on the Box<string> instance named %q rather than \"Box\".%s",
			boxSymbol.Name(), layoutDriftAdvice)
	}

	// `alias` is asserted in both directions. A type written through an alias carries one and
	// names it; a type that was never aliased carries nil. A read stuck on either answer fails one
	// of the two.
	aliasedTuple := valueTypes["pairValue"]
	if aliasedTuple == nil {
		test.Fatal("the fixture produced no type for pairValue")
	}
	tupleAlias := checker.AliasOfType(aliasedTuple)
	if tupleAlias == nil {
		test.Fatalf("AliasOfType on a value declared as the alias `Pair` returned nil.%s",
			layoutDriftAdvice)
	}
	if symbol := tupleAlias.Symbol(); symbol == nil || symbol.Name() != "Pair" {
		test.Fatalf("AliasOfType on a value declared as `Pair` named %v rather than \"Pair\".%s",
			aliasSymbolName(tupleAlias), layoutDriftAdvice)
	}
	if unaliased := checker.AliasOfType(numberLiteral); unaliased != nil {
		test.Fatalf("AliasOfType on the `1` literal, which was never written through an alias, "+
			"returned %v rather than nil.%s", aliasSymbolName(unaliased), layoutDriftAdvice)
	}

	// --- TupleType: combinedFlags ----------------------------------------------------------------
	//
	// Three tuple shapes that differ only in their element flags. Each expected value is distinct,
	// so no single stuck read satisfies more than one, and each is spelled with the upstream
	// constants rather than a magic number.
	tupleCases := []struct {
		subject string
		want    checker.ElementFlags
	}{
		{"pairValue", checker.ElementFlagsRequired},
		{"optionalValue", checker.ElementFlagsRequired | checker.ElementFlagsOptional},
		{"restValue", checker.ElementFlagsRequired | checker.ElementFlagsRest},
	}
	for _, testCase := range tupleCases {
		subjectType := valueTypes[testCase.subject]
		if subjectType == nil {
			test.Fatalf("the fixture produced no type for %s", testCase.subject)
		}
		if !checker.IsTupleType(subjectType) {
			test.Fatalf("the fixture subject %s is not a tuple type, so this case measures nothing",
				testCase.subject)
		}
		target := subjectType.Target()
		if target == nil {
			test.Fatalf("the tuple %s has no target type", testCase.subject)
		}
		tupleType := target.AsTupleType()
		if tupleType == nil {
			test.Fatalf("the tuple %s did not resolve to a TupleType", testCase.subject)
		}
		if got := checker.CombinedFlagsOfTupleType(tupleType); got != testCase.want {
			test.Fatalf("CombinedFlagsOfTupleType on %s returned %v rather than %v.%s",
				testCase.subject, got, testCase.want, layoutDriftAdvice)
		}
	}

	// --- InterfaceType: thisType -----------------------------------------------------------------
	//
	// An interface with a polymorphic `this` return has a thisType; the checker names it "this" and
	// classifies it as a type parameter. Both are asserted, because the name alone would also match
	// a shifted read that happened to land on another type the checker prints the same way.
	boxDeclared := declaredTypes["Box"]
	if boxDeclared == nil {
		test.Fatal("the fixture produced no declared type for the interface Box")
	}
	interfaceType := boxDeclared.AsInterfaceType()
	if interfaceType == nil {
		test.Fatal("the declared type of the interface Box did not resolve to an InterfaceType")
	}
	thisType := checker.ThisTypeOfInterfaceType(interfaceType)
	if thisType == nil {
		test.Fatalf("ThisTypeOfInterfaceType on an interface with a polymorphic `this` returned nil.%s",
			layoutDriftAdvice)
	}
	if got := fileChecker.TypeToString(thisType); got != "this" {
		test.Fatalf("ThisTypeOfInterfaceType returned the %q type rather than \"this\".%s",
			got, layoutDriftAdvice)
	}
	if flags := checker.FlagsOfType(thisType); flags&checker.TypeFlagsTypeParameter == 0 {
		test.Fatalf("ThisTypeOfInterfaceType returned a type whose flags are %v, which does not "+
			"include TypeFlagsTypeParameter as a `this` type must.%s", flags, layoutDriftAdvice)
	}

	// --- Signature: parameters, declaration -------------------------------------------------------
	//
	// The parameter names are asserted in order. That is the strongest available statement about
	// this field: a shifted read returns some other slice, and both its length and its contents
	// would have to coincide with `[first second third]` to pass.
	functionType := valueTypes["twoParams"]
	if functionType == nil {
		test.Fatal("the fixture produced no type for twoParams")
	}
	signatures := checker.CheckerGetSignaturesOfType(fileChecker, functionType, checker.SignatureKindCall)
	if len(signatures) != 1 {
		test.Fatalf("the fixture subject twoParams has %d call signatures rather than 1",
			len(signatures))
	}
	parameterNames := []string{}
	for _, parameter := range checker.ParametersOfSignature(signatures[0]) {
		parameterNames = append(parameterNames, parameter.Name())
	}
	wantParameterNames := []string{"first", "second", "third"}
	if len(parameterNames) != len(wantParameterNames) {
		test.Fatalf("ParametersOfSignature returned %d parameters (%v) rather than %d.%s",
			len(parameterNames), parameterNames, len(wantParameterNames), layoutDriftAdvice)
	}
	for index, want := range wantParameterNames {
		if parameterNames[index] != want {
			test.Fatalf("ParametersOfSignature returned %v rather than %v.%s",
				parameterNames, wantParameterNames, layoutDriftAdvice)
		}
	}

	// `declaration` is asserted by node kind and by the name at that node as well, so a shifted read
	// has to land on a function declaration that is also named `twoParams`.
	declaration := checker.DeclarationOfSignature(signatures[0])
	if declaration == nil {
		test.Fatalf("DeclarationOfSignature on a declared function returned nil.%s", layoutDriftAdvice)
	}
	if declaration.Kind != ast.KindFunctionDeclaration {
		test.Fatalf("DeclarationOfSignature returned a %v node rather than a function declaration.%s",
			declaration.Kind, layoutDriftAdvice)
	}
	if name := declaration.Name(); name == nil || name.Text() != "twoParams" {
		test.Fatalf("DeclarationOfSignature returned a function declaration named %q rather than "+
			"\"twoParams\".%s", declarationName(declaration), layoutDriftAdvice)
	}

	// --- Signature: mapper ------------------------------------------------------------------------
	//
	// A signature nothing instantiated has no mapper, so twoParams's reads nil; a shifted read would land on
	// the resolved return type or the extra, which twoParams has. The call `pick(boxValue)` resolves to pick's
	// signature instantiated with Choice inferred as Box<string>, so its mapper takes Choice there, which the
	// checker names independently; a shifted read hands over no mapper or one that maps nothing to Box<string>.
	if mapper := checker.MapperOfSignature(signatures[0]); mapper != nil {
		test.Fatalf("MapperOfSignature on a signature nothing instantiated returned a mapper.%s", layoutDriftAdvice)
	}
	var pickCall *ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindVariableStatement {
			continue
		}
		for _, variable := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().
			Declarations.Nodes {
			if declarationName(variable) == "pickedValue" {
				pickCall = variable.Initializer()
			}
		}
	}
	if pickCall == nil || pickCall.Kind != ast.KindCallExpression {
		test.Fatal("the fixture has no `const pickedValue = pick(boxValue)` call, so nothing below is measured")
	}
	instantiated := fileChecker.GetResolvedSignature(pickCall)
	if instantiated == nil || instantiated.Target() == nil || len(instantiated.Target().TypeParameters()) != 1 {
		test.Fatal("the call pick(boxValue) did not resolve to an instantiation of pick's one-parameter signature")
	}
	mapper := checker.MapperOfSignature(instantiated)
	if mapper == nil {
		test.Fatalf("MapperOfSignature on pick's instantiated signature returned nil.%s", layoutDriftAdvice)
	}
	inferred := checker.CheckerInstantiateType(fileChecker, instantiated.Target().TypeParameters()[0], mapper)
	if got := fileChecker.TypeToString(inferred); got != "Box<string>" {
		test.Fatalf("MapperOfSignature's mapper took Choice to %q rather than \"Box<string>\".%s", got,
			layoutDriftAdvice)
	}
}

// TestShimFlowTypeOfReferenceNarrowsAlongTheChainItIsHanded guards the linkname to upstream's unexported
// getFlowTypeOfReferenceEx, which adamic/no-type-predicate's flow proof asks at every return.
//
// A linkname reads nothing by offset, but it is trusted to be upstream's own signature, its receiver first,
// and a declaration that drifted from it would hand the checker a flow node where it reads a type. So this
// hands it the three chains the proof builds: a bare start, and the true and the false branch of a `typeof`
// test, each a synthetic node holding the subject's own comparison. Each answer is distinct, and asserted by
// the checker's own name for it, so no stuck or shuffled argument satisfies all three.
func TestShimFlowTypeOfReferenceNarrowsAlongTheChainItIsHanded(test *testing.T) {
	test.Parallel()
	fileChecker, sourceFile, release := buildLayoutSubject(test)
	defer release()

	var function *ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindFunctionDeclaration && declarationName(statement) == "narrowed" {
			function = statement
		}
	}
	if function == nil || len(function.Parameters()) != 1 || len(function.Body().AsBlock().Statements.Nodes) != 1 {
		test.Fatal("the fixture has no function narrowed(value) returning one comparison, so nothing below is measured")
	}
	reference := function.Parameters()[0].Name()
	declared := fileChecker.GetTypeAtLocation(reference)
	comparison := function.Body().AsBlock().Statements.Nodes[0].AsReturnStatement().Expression
	start := &ast.FlowNode{Flags: ast.FlowFlagsStart}
	for _, chain := range []struct {
		name string
		flow *ast.FlowNode
		want string
	}{
		{"a bare start", start, "string | number"},
		{
			"the true branch",
			&ast.FlowNode{Flags: ast.FlowFlagsTrueCondition, Node: comparison, Antecedent: start},
			"string",
		},
		{
			"the false branch",
			&ast.FlowNode{Flags: ast.FlowFlagsFalseCondition, Node: comparison, Antecedent: start},
			"number",
		},
	} {
		got := checker.CheckerGetFlowTypeOfReferenceEx(fileChecker, reference, declared, declared, function, chain.flow)
		if got == nil || fileChecker.TypeToString(got) != chain.want {
			test.Fatalf("CheckerGetFlowTypeOfReferenceEx along %s narrowed `value` to %q, want %q. The linkname in "+
				"shim/checker/shim.go no longer matches upstream's getFlowTypeOfReferenceEx; regenerate it with "+
				"`go run ./internal/typescript_language/tools/generate_shims`", chain.name, typeName(fileChecker, got),
				chain.want)
		}
	}
}

// typeName is the checker's name for a type, or "<nil>".
func typeName(fileChecker *checker.Checker, subject *checker.Type) string {
	if subject == nil {
		return "<nil>"
	}
	return fileChecker.TypeToString(subject)
}

func aliasSymbolName(alias *checker.TypeAlias) string {
	if alias == nil {
		return "<nil>"
	}
	if symbol := alias.Symbol(); symbol != nil {
		return symbol.Name()
	}
	return "<alias with no symbol>"
}

func declarationName(node *ast.Node) string {
	if node == nil {
		return "<nil>"
	}
	if name := node.Name(); name != nil {
		return name.Text()
	}
	return "<unnamed>"
}

// layoutSubjectSource is written so that every one of the fifteen unsafe reads has a subject whose
// correct value is something the checker will state independently.
const layoutSubjectSource = `
export type Pair = [string, number];
export type Rest = [string, ...number[]];
export type Optional = [string, number?];
export interface Box<T> { value: T; self(): this; }
export function twoParams(first: string, second: number, third: boolean): boolean {
	return first.length > second && third;
}
export function narrowed(value: string | number): boolean {
	return typeof value === "string";
}
export const pairValue: Pair = ["a", 1];
export const restValue: Rest = ["a", 1, 2];
export const optionalValue: Optional = ["a"];
export const boxValue: Box<string> = { value: "v", self() { return this; } };
export const numberLiteralValue = 1;
export function pick<Choice>(value: Choice): Choice {
	return value;
}
export const pickedValue = pick(boxValue);
`

func buildLayoutSubject(test *testing.T) (*checker.Checker, *ast.SourceFile, func()) {
	test.Helper()
	directory := test.TempDir()
	sourcePath := filepath.Join(directory, "Subject.ts")
	if writeError := os.WriteFile(sourcePath, []byte(layoutSubjectSource), 0o644); writeError != nil {
		test.Fatalf("writing the fixture: %v", writeError)
	}
	configurationPath := filepath.Join(directory, "tsconfig.json")
	configuration := `{"compilerOptions":{"strict":true,"target":"ES2022","lib":["ES2022"],"types":[]},"include":["*.ts"]}`
	if writeError := os.WriteFile(configurationPath, []byte(configuration), 0o644); writeError != nil {
		test.Fatalf("writing the tsconfig: %v", writeError)
	}

	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: configurationPath,
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the type graph: %v", buildError)
	}
	files := graph.ProjectFiles()
	if len(files) == 0 {
		test.Fatal("the program contains no project files, so this test would prove nothing")
	}
	fileChecker, release := graph.CheckerForFile(context.Background(), files[0])
	return fileChecker, files[0], release
}

// layoutSubjectTypes returns the declared types of the fixture's type and interface declarations,
// and the value types of its variables and functions, both keyed by name.
func layoutSubjectTypes(
	test *testing.T,
	fileChecker *checker.Checker,
	sourceFile *ast.SourceFile,
) (declared map[string]*checker.Type, values map[string]*checker.Type) {
	test.Helper()
	declared = map[string]*checker.Type{}
	values = map[string]*checker.Type{}

	var walk func(node *ast.Node) bool
	walk = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration:
			if name := node.Name(); name != nil {
				if symbol := fileChecker.GetSymbolAtLocation(name); symbol != nil {
					declared[name.Text()] = checker.CheckerGetDeclaredTypeOfSymbol(fileChecker, symbol)
				}
			}
		case ast.KindVariableDeclaration, ast.KindFunctionDeclaration:
			if name := node.Name(); name != nil {
				if symbol := fileChecker.GetSymbolAtLocation(name); symbol != nil {
					values[name.Text()] = checker.CheckerGetTypeOfSymbol(fileChecker, symbol)
				}
			}
		}
		node.ForEachChild(walk)
		return false
	}
	sourceFile.AsNode().ForEachChild(walk)

	if len(declared) == 0 || len(values) == 0 {
		test.Fatal("the fixture yielded no types, so every assertion below would pass vacuously")
	}
	return declared, values
}
