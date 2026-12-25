package rule

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// languageLibraryNamesRunningOtherCode are the names the language's library files declare whose calls can run code
// that nothing at the call shows: a function kept somewhere else, a program's text, or a method of an object the
// program built to a shape the library only describes. Every other name those files declare is on the list
// TestEveryNameTheLanguageDeclaresIsSorted holds, which fails for a name on neither, so a library that grows can't
// add one unseen. Each is declared at the top of a library file, and speaks for everything declared inside it.
var languageLibraryNamesRunningOtherCode = map[string]bool{
	// Text run as a program.
	"eval": true, "Function": true, "FunctionConstructor": true,
	"GeneratorFunction": true, "GeneratorFunctionConstructor": true,
	"AsyncGeneratorFunction": true, "AsyncGeneratorFunctionConstructor": true,

	// `call`, `apply` and `bind` of a function held as a value, and what Reflect and a Proxy's handler do in its place.
	"CallableFunction": true, "NewableFunction": true, "Reflect": true,
	"Proxy": true, "ProxyConstructor": true, "ProxyHandler": true,

	// An iterator's or a generator's own body, run a step at a time by `next`, and the helpers that pull on one.
	"Iterator": true, "IteratorConstructor": true, "IteratorObject": true, "Iterable": true, "IterableIterator": true,
	"AsyncIterator": true, "AsyncIteratorObject": true, "AsyncIterable": true, "AsyncIterableIterator": true,
	"Generator": true, "AsyncGenerator": true,

	// What an object does when it's let go of.
	"Disposable": true, "DisposableStack": true, "DisposableStackConstructor": true,
	"AsyncDisposable": true, "AsyncDisposableStack": true, "AsyncDisposableStackConstructor": true,

	// Shapes the program fills with functions of its own: a `then`, a set's `has`, a getter, a decorator's initializer.
	"PromiseLike": true, "ReadonlySetLike": true,
	"PropertyDescriptor": true, "PropertyDescriptorMap": true, "TypedPropertyDescriptor": true,
	"ClassDecoratorContext": true, "ClassMethodDecoratorContext": true, "ClassGetterDecoratorContext": true,
	"ClassSetterDecoratorContext": true, "ClassAccessorDecoratorContext": true, "ClassFieldDecoratorContext": true,
	"ClassAccessorDecoratorTarget": true, "ClassAccessorDecoratorResult": true,

	// Memory another thread reads, and the calls that wake it.
	"Atomics": true,
}

// IsLanguageLibraryComputation reports whether symbol, the name a call or a `new` calls, is one the language itself
// declares, whose call only works out a value, changes what it's called on or handed, or runs a function it's handed
// there. `rows.push`, `Math.max`, `JSON.stringify` and `Date` are. `console.log`, `fetch` and `setTimeout` are not:
// lib.dom or an installed package declares them. Neither is a call that can run code of someone else's
// (languageLibraryNamesRunningOtherCode).
//
// It asks about the called name and never about the signature the call resolves to. `resolve` in
// `new Promise((resolve) => resolve())` is a parameter of the program's, though the library writes its type.
//
//   - Every declaration has to be the language's. A program that adds an overload of its own to `Map.set`, or a
//     `save` to `Array`, has made that name partly or wholly its own.
//   - Each has to declare something called by that name: a function, a method, or the variable, interface or class a
//     constructor goes by. A property that holds a function, `PromiseWithResolvers.resolve`, is whatever was put in it.
//
// The functions handed to the call are the caller's to read: `rows.sort(compare)` runs `compare`. So is the text a
// value turns itself into, as `String(order)` runs a `toString` of the program's.
//
// It hands back no syntax, which the type-reach guard trusts. The rule declares ReadsCompilerOptions |
// ReadsDefaultLibrary.
func IsLanguageLibraryComputation(program Program, symbol *ast.Symbol) bool {
	if !IsDeclaredByTheLanguage(program, symbol) {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if !isCalledByItsOwnName(declaration) || runsOtherCode(declaration) {
			return false
		}
	}
	return true
}

// IsLanguageTypeRunningOtherCode reports whether symbol, a value's type, is one the language declares and somebody else
// fills with code: an `Iterable`, a `Generator`, a `PromiseLike`, a `Function`. Whatever goes through such a value, or
// waits for it, runs that code. It hands back no syntax, which the type-reach guard trusts. The rule declares
// ReadsCompilerOptions | ReadsDefaultLibrary.
func IsLanguageTypeRunningOtherCode(program Program, symbol *ast.Symbol) bool {
	return IsDeclaredByTheLanguage(program, symbol) && slices.ContainsFunc(symbol.Declarations(), runsOtherCode)
}

// runsOtherCode reports whether a declaration in a library file is written under one of
// languageLibraryNamesRunningOtherCode.
func runsOtherCode(declaration *ast.Node) bool {
	return languageLibraryNamesRunningOtherCode[languageLibraryNameHolding(declaration)]
}

// IsDeclaredByTheLanguage reports whether symbol has declarations and the language itself makes every one, as it does
// for an array's `length`, and not for an element's `textContent`, which a host's library file declares. It hands back
// no syntax, which the type-reach guard trusts. The rule declares ReadsCompilerOptions | ReadsDefaultLibrary.
func IsDeclaredByTheLanguage(program Program, symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !isLanguageLibraryFile(program, file) {
			return false
		}
	}
	return true
}

// isLanguageLibraryFile reports whether file is a default library file that declares the language, `lib.es5.d.ts`,
// `lib.es2015.promise.d.ts` or `lib.decorators.d.ts`, rather than a host's: a browser's, a worker's or a script
// host's. The program says first that the file is the library's, so a file of the program's own that only has such a
// name answers false. A library a project replaces with a package's (`@typescript/lib-es5`) goes by another name and
// answers false too.
func isLanguageLibraryFile(program Program, file *ast.SourceFile) bool {
	return isLanguageLibraryFileName(tspath.GetBaseFileName(file.FileName().AsString())) &&
		IsSourceFileDefaultLibrary(program, file)
}

// isLanguageLibraryFileName reports whether a library file's own name is one of the language's.
func isLanguageLibraryFileName(baseName string) bool {
	return strings.HasPrefix(baseName, "lib.es") || strings.HasPrefix(baseName, "lib.decorators.")
}

// isCalledByItsOwnName reports whether a declaration is of something a call or a `new` runs by naming it, rather than
// a property or a parameter that holds a function.
func isCalledByItsOwnName(declaration *ast.Node) bool {
	switch declaration.Kind {
	case ast.KindFunctionDeclaration, ast.KindMethodSignature, ast.KindMethodDeclaration, ast.KindVariableDeclaration,
		ast.KindInterfaceDeclaration, ast.KindClassDeclaration, ast.KindModuleDeclaration:
		return true
	}
	return false
}

// languageLibraryNameHolding is the outermost name a declaration in a library file is written under: `Array` for
// `push`, `Reflect` for `apply`, and a function's own name.
func languageLibraryNameHolding(declaration *ast.Node) string {
	outermost := ""
	for holder := declaration; holder != nil && holder.Kind != ast.KindSourceFile; holder = holder.Parent {
		if ast.IsGlobalScopeAugmentation(holder) {
			// `declare global { ... }` in a library file that is a module: what is inside is declared at the top.
			break
		}
		if name, named := declarationOwnName(holder); named {
			outermost = name
		}
	}
	return outermost
}
