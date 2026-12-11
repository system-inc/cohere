package rule

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/text"
)

// JsxPragma is the binding every JSX element and fragment reads as a value, resolved from the program's
// compiler options as typescript-eslint's parser resolves it, and false when JSX reads none.
//
// ESLint's scope manager makes each JSX element and fragment a reference to this name, so an import of
// it is used wherever the file holds JSX. Which name it is, if any, is decided once per program in
// @typescript-eslint/parser 8.74.0's dist/parser.js:120-137, when no `jsxPragma` parser option is given
// (cohere takes its configuration from the tsconfig alone, so none ever is). Quoted with its lint
// directives and debug logging left out:
//
//	if (analyzeOptions.jsxPragma === undefined && compilerOptions.jsxFactory != null) {
//	    // in case the user has specified something like "preact.h"
//	    const factory = compilerOptions.jsxFactory.split('.')[0].trim();
//	    analyzeOptions.jsxPragma = factory;
//	} else if (analyzeOptions.jsxPragma === undefined &&
//	    (compilerOptions.jsx === typescript_1.JsxEmit.ReactJSX ||
//	        compilerOptions.jsx === typescript_1.JsxEmit.ReactJSXDev)) {
//	    // the automatic JSX runtime imports its own factory, so JSX doesn't reference a variable in scope
//	    analyzeOptions.jsxPragma = null;
//	}
//
// and otherwise scope-manager's analyze defaults it to `React` (dist/analyze.js:14). So `jsxFactory`
// wins over the mode, the automatic runtime (`react-jsx`, `react-jsxdev`) has no pragma, and every other
// mode, `react`, `preserve`, `react-native` or none, reads `React`. The automatic runtime is the branch
// 8.74.0 added (upstream #13129): under it TypeScript compiles JSX to calls it imports from
// `react/jsx-runtime`, so an `import React` that only JSX touched is unused, or used only as a type.
//
// Options are nil only where a rule runs with no program, which reads as no options at all.
func JsxPragma(options *core.CompilerOptions) (string, bool) {
	if options != nil && options.JsxFactory != "" {
		return jsxFactoryRoot(options.JsxFactory), true
	}
	if options != nil && (options.Jsx == core.JsxEmitReactJSX || options.Jsx == core.JsxEmitReactJSXDev) {
		return "", false
	}
	return "React", true
}

// JsxFragmentName is the binding every JSX fragment reads as a value besides the pragma, and false when
// fragments read none. The same parser.js resolves it at :138-147 from `jsxFragmentFactory` alone,
// whatever the mode, and scope-manager defaults it to none.
func JsxFragmentName(options *core.CompilerOptions) (string, bool) {
	if options != nil && options.JsxFragmentFactory != "" {
		return jsxFactoryRoot(options.JsxFragmentFactory), true
	}
	return "", false
}

// jsxFactoryRoot is a factory's first identifier, `preact` for `preact.h`, as the parser's
// `split('.')[0].trim()` takes it.
func jsxFactoryRoot(factory string) string {
	return text.TrimWhitespace(strings.SplitN(factory, ".", 2)[0])
}
