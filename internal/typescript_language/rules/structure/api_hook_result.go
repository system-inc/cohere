package structure

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A page reads and writes through hooks that are each given one of an Api's functions:
//
//	const shelfLabelsApiRead = useApiRead(ShelfApi.Labels.Read);
//
// structure/consistency-require-api-hook-result-name names such a variable for the function, and
// structure/react-hook-require-result-naming names every other hook's result for the hook. No name satisfies both where
// a hook has more to its name, as useShelfApiWrite does, so whose a variable is gets answered here, once, and both ask.

// apiWord is what the first name of a function's path ends in, and where the part of a hook's name that a result
// repeats begins.
const apiWord = "Api"

// apiReadKey is the key of an Api's plain read, which a reading hook's own name already says.
const apiReadKey = "Read"

// apiSuspenseWord is the one word before Api in a hook's name that its result repeats, since it says how the page
// waits.
const apiSuspenseWord = "Suspense"

// The classes of Nexus's functions a hook reads or writes with. Its streaming ones, ApiReadStreamFunction and
// ApiWriteStreamFunction, are not among them, so a variable holding what a hook makes of one is let by.
const (
	apiReadFunctionClass  = "ApiReadFunction"
	apiWriteFunctionClass = "ApiWriteFunction"
)

// apiHookCall is a variable's initializer that has the shape of an Api hook's call: `<callee>(<path>, ...)`, the path a
// chain of plain names whose first ends in Api.
type apiHookCall struct {
	callee   *ast.Node
	argument *ast.Node
	path     []string
}

// apiHookResult is a variable that holds what an Api hook returns, whole.
type apiHookResult struct {
	// name is the variable's own name, where it is declared.
	name *ast.Node
	// hook is the name the hook is declared by, past whatever an import calls it.
	hook string
	// function is the path to the function it is given, as written.
	function string
	// expected is the name the variable should have, or end with.
	expected string
}

// isNamedForItsFunction says whether the variable has the name it should, alone or with more before it, the rest then
// opening with its capital: `shelfApiRead` and `parentShelfApiRead`.
func (result apiHookResult) isNamedForItsFunction() bool {
	name := result.name.Text()
	return name == result.expected || strings.HasSuffix(name, withFirstLetter(result.expected, unicode.ToUpper)) &&
		len(name) > len(result.expected)
}

// apiHookResultOf reads a variable's declaration, and answers whether it holds an Api hook's result.
//
// The syntax is asked first, so nearly every variable is answered without the checker. Then the hook has to be one by
// its declared name, and what it is given one of Nexus's functions by its type. The hook's own parameter would say
// less: a hook may take any function by an alias, with no type parameter to read a constraint of.
func apiHookResultOf(ruleContext rule.Context, declaration *ast.Node) (apiHookResult, bool) {
	call, isShaped := apiHookCallOf(ruleContext.SourceFile, declaration)
	if !isShaped || ruleContext.TypeChecker == nil {
		return apiHookResult{}, false
	}
	hook := declaredNameOf(ruleContext.TypeChecker, call.callee)
	ending, isHook := apiHookEnding(hook)
	if !isHook {
		return apiHookResult{}, false
	}
	class := apiFunctionClassOf(ruleContext, ruleContext.TypeChecker.GetTypeAtLocation(call.argument))
	if class == "" {
		return apiHookResult{}, false
	}
	return apiHookResult{
		name:     declaration.Name(),
		hook:     hook,
		function: strings.Join(call.path, "."),
		expected: apiHookResultName(call.path, ending, class == apiReadFunctionClass),
	}, true
}

// looksLikeApiHookResult is apiHookResultOf by the source alone, for a run with no checker to ask: the call has the
// shape, and the hook is called by an Api hook's name.
func looksLikeApiHookResult(ruleContext rule.Context, declaration *ast.Node) bool {
	call, isShaped := apiHookCallOf(ruleContext.SourceFile, declaration)
	if !isShaped {
		return false
	}
	written := call.callee
	if written.Kind == ast.KindPropertyAccessExpression {
		written = written.Name()
	}
	_, isHook := apiHookEnding(written.Text())
	return isHook
}

// apiHookCallOf reads the shape off a declaration. A destructured result, a call whose result goes straight on, as in
// `useApiRead(ShelfApi.Read).value`, and an argument with no path to read, a single name, a call or `properties.read`,
// have none. Neither has any variable of a JavaScript file, since the rule is TypeScript's.
func apiHookCallOf(sourceFile *ast.SourceFile, declaration *ast.Node) (apiHookCall, bool) {
	name, initializer := declaration.Name(), declaration.Initializer()
	if name == nil || name.Kind != ast.KindIdentifier || initializer == nil || ast.IsSourceFileJS(sourceFile) {
		return apiHookCall{}, false
	}
	call := ast.SkipOuterExpressions(initializer, ast.OEKParentheses|ast.OEKAssertions)
	if call.Kind != ast.KindCallExpression || len(call.Arguments()) == 0 {
		return apiHookCall{}, false
	}
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindIdentifier &&
		(callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier) {
		return apiHookCall{}, false
	}
	argument := call.Arguments()[0]
	path := apiFunctionPath(ast.SkipOuterExpressions(argument, ast.OEKParentheses|ast.OEKAssertions))
	if path == nil {
		return apiHookCall{}, false
	}
	return apiHookCall{callee: callee, argument: argument, path: path}, true
}

// apiFunctionPath is the names of `ShelfApi.Labels.Read` in order, or nil for any other expression, a path whose first
// name doesn't end in Api or is Api alone among them.
func apiFunctionPath(expression *ast.Node) []string {
	var path []string
	remaining := expression
	for remaining.Kind == ast.KindPropertyAccessExpression {
		if remaining.Name().Kind != ast.KindIdentifier {
			return nil
		}
		path = append(path, remaining.Name().Text())
		remaining = ast.SkipParentheses(remaining.Expression())
	}
	if remaining.Kind != ast.KindIdentifier || len(path) == 0 {
		return nil
	}
	first := remaining.Text()
	if !strings.HasSuffix(first, apiWord) || first == apiWord {
		return nil
	}
	path = append(path, first)
	slices.Reverse(path)
	return path
}

// declaredNameOf is the name a callee was declared by, followed through imports and re-exports, or "" for one the
// checker can't place.
func declaredNameOf(typeChecker *checker.Checker, callee *ast.Node) string {
	symbol := typeChecker.GetSymbolAtLocation(callee)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	if symbol == nil {
		return ""
	}
	// A default export's symbol is called `default`, so the name is the declaration's.
	for _, declaration := range symbol.Declarations() {
		if name := declaration.Name(); name != nil && name.Kind == ast.KindIdentifier {
			return name.Text()
		}
	}
	return ""
}

// apiHookEnding is what a hook's result repeats of its name, and whether the name is `use<More>Api<Kind>` at all: from
// the last Api that opens a word on, with Suspense before it where the hook says it. useShelfApiWrite's is ApiWrite and
// useSuspenseApiRead's is SuspenseApiRead.
func apiHookEnding(hook string) (string, bool) {
	more, isHook := strings.CutPrefix(hook, "use")
	if !isHook || !opensWithCapital(more) {
		return "", false
	}
	for end := len(more); ; {
		start := strings.LastIndex(more[:end], apiWord)
		if start < 0 {
			return "", false
		}
		if opensWithCapital(more[start+len(apiWord):]) {
			if slices.Contains(file_name_words.WordsOf(more[:start]), apiSuspenseWord) {
				return apiSuspenseWord + more[start:], true
			}
			return more[start:], true
		}
		end = start
	}
}

// apiFunctionClassOf is which of Nexus's function classes a type is: by the class's name, through what it extends and
// through each part of an intersection, and "" for any other type. Every member of a union has to be the same one.
//
// A class the judged file declares itself is a look-alike, since Nexus's is imported. A look-alike of the same name in
// another file is not told apart.
func apiFunctionClassOf(ruleContext rule.Context, given *checker.Type) string {
	switch {
	case given == nil:
		return ""
	case given.Flags()&checker.TypeFlagsUnion != 0:
		class := apiFunctionClassOf(ruleContext, given.Types()[0])
		for _, member := range given.Types()[1:] {
			if apiFunctionClassOf(ruleContext, member) != class {
				return ""
			}
		}
		return class
	case given.Flags()&checker.TypeFlagsIntersection != 0:
		for _, part := range given.Types() {
			if class := apiFunctionClassOf(ruleContext, part); class != "" {
				return class
			}
		}
		return ""
	}
	symbol := given.Symbol()
	if symbol == nil || symbol.Flags()&ast.SymbolFlagsClass == 0 {
		return ""
	}
	if name := symbol.Name(); (name == apiReadFunctionClass || name == apiWriteFunctionClass) &&
		!isDeclaredOnlyInThisFile(ruleContext, symbol) {
		return name
	}
	// The checker gives a class that extends itself no base, so this ends.
	for _, base := range ruleContext.TypeChecker.GetBaseTypes(ruleContext.TypeChecker.GetDeclaredTypeOfSymbol(symbol)) {
		if class := apiFunctionClassOf(ruleContext, base); class != "" {
			return class
		}
	}
	return ""
}

// apiHookResultName is the name a result should have: the path without its first name's Api, without a last Read where
// the hook reads, then the hook's ending.
//
// Each name of the path is spelled as nexus/consistency-no-uppercase-initialism spells one, SMSApi as Sms, and so is
// the whole, since a name that ends in a capital runs into the next, so that rule never refuses the name this one asks
// for.
func apiHookResultName(path []string, ending string, isRead bool) string {
	names := slices.Clone(path)
	names[0] = strings.TrimSuffix(names[0], apiWord)
	if isRead && names[len(names)-1] == apiReadKey {
		names = names[:len(names)-1]
	}
	var whole strings.Builder
	for _, name := range names {
		whole.WriteString(word_casing.WordCased(withFirstLetter(name, unicode.ToUpper)))
	}
	whole.WriteString(ending)
	return withFirstLetter(word_casing.WordCased(whole.String()), unicode.ToLower)
}

// withFirstLetter is a name with its first letter turned by turn.
func withFirstLetter(name string, turn func(rune) rune) string {
	first, size := utf8.DecodeRuneInString(name)
	if size == 0 {
		return name
	}
	return string(turn(first)) + name[size:]
}

// opensWithCapital says whether text opens with a capital, which opens a word of a name.
func opensWithCapital(text string) bool {
	first, _ := utf8.DecodeRuneInString(text)
	return unicode.IsUpper(first)
}
