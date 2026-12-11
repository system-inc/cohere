package rule_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// TestJsxPragmaResolvesAsTheParser holds each branch of typescript-eslint 8.74's parser.js:120-147: the
// factory's first identifier wins over the mode, the automatic runtime has no pragma, and every other
// mode, or no program at all, reads `React`. A fragment name comes from jsxFragmentFactory alone.
func TestJsxPragmaResolvesAsTheParser(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name                 string
		options              *core.CompilerOptions
		pragma               string
		isReferenced         bool
		fragmentName         string
		isFragmentReferenced bool
	}{
		{"jsxFactory names its root", &core.CompilerOptions{Jsx: core.JsxEmitReact, JsxFactory: " preact .h"},
			"preact", true, "", false},
		{"jsxFactory wins over react-jsx", &core.CompilerOptions{Jsx: core.JsxEmitReactJSX, JsxFactory: "h"},
			"h", true, "", false},
		{"react-jsx has no pragma", &core.CompilerOptions{Jsx: core.JsxEmitReactJSX}, "", false, "", false},
		{"react-jsxdev has no pragma", &core.CompilerOptions{Jsx: core.JsxEmitReactJSXDev}, "", false, "", false},
		{"classic react reads React", &core.CompilerOptions{Jsx: core.JsxEmitReact}, "React", true, "", false},
		{"preserve reads React", &core.CompilerOptions{Jsx: core.JsxEmitPreserve}, "React", true, "", false},
		{"react-native reads React", &core.CompilerOptions{Jsx: core.JsxEmitReactNative}, "React", true, "", false},
		{"no jsx option reads React", &core.CompilerOptions{}, "React", true, "", false},
		{"no program reads React", nil, "React", true, "", false},
		{"jsxFragmentFactory names its root, under any mode",
			&core.CompilerOptions{Jsx: core.JsxEmitReactJSX, JsxFragmentFactory: "Preact.Fragment"},
			"", false, "Preact", true},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			pragma, isReferenced := rule.JsxPragma(testCase.options)
			if pragma != testCase.pragma || isReferenced != testCase.isReferenced {
				test.Errorf("JsxPragma = %q, %v; want %q, %v", pragma, isReferenced, testCase.pragma,
					testCase.isReferenced)
			}
			fragmentName, isFragmentReferenced := rule.JsxFragmentName(testCase.options)
			if fragmentName != testCase.fragmentName || isFragmentReferenced != testCase.isFragmentReferenced {
				test.Errorf("JsxFragmentName = %q, %v; want %q, %v", fragmentName, isFragmentReferenced,
					testCase.fragmentName, testCase.isFragmentReferenced)
			}
		})
	}
}
