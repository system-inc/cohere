package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

func TestNoVoidWidening(test *testing.T) {
	test.Parallel()
	files, globError := filepath.Glob("testdata/void-widening/*.ts")
	if globError != nil {
		test.Fatal(globError)
	}
	if len(files) != 86 {
		test.Fatalf("got %d fixtures, want 86", len(files))
	}
	for _, file := range files {
		test.Run(filepath.Base(file), func(test *testing.T) {
			test.Parallel()
			contents, readError := os.ReadFile(file)
			if readError != nil {
				test.Fatal(readError)
			}
			source := string(contents)
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("type diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, NoVoidWidening, source)
			if strings.HasPrefix(filepath.Base(file), "legal-") {
				rule_testing.ExpectClean(test, result)
				// Plant the same runtime hole in every quiet fixture. Its assertion must detect it.
				source += "\n{ const make: () => void = () => 'x'; const wider: () => number | void = make; " +
					"const next = wider(); if (next) console.log(next.toFixed(1)); }\n"
				rule_testing.ExpectFindings(test, runAdamic(test, NoVoidWidening, source), "voidWidening")
				return
			}
			rule_testing.ExpectFindings(test, result, "voidWidening")
			span := "make"
			switch filepath.Base(file) {
			case "array.ts", "object.ts", "tuple.ts", "map.ts", "promise-any.ts", "promise-union.ts",
				"mutable-promise.ts", "promise-union-origin.ts":
				span = "narrow"
			case "promise-body-call.ts":
				span = "make()"
			case "call-result.ts":
				span = "makeCallback()"
			case "returned.ts":
				span = "wrap"
			case "received.ts":
				span = "consume"
			case "method-body.ts":
				span = "object.make"
			case "arrow-origin.ts":
				span = "(): void => hidden()"
			}
			expectSpans(test, source, result, span)
			if len(result.Diagnostics) == 1 {
				text := result.Diagnostics[0].Message.Description
				for _, part := range []string{span, "void", "return"} {
					if !strings.Contains(text, part) {
						test.Errorf("message %q lacks %q", text, part)
					}
				}
			}
		})
	}
}

// TestNoVoidWideningProvesAnImportedFunctionByItsDeclaration: an imported name is followed through its alias to what
// the other module declares, so a function declaration there is proven by its body, and a const annotated void there
// is not.
func TestNoVoidWideningProvesAnImportedFunctionByItsDeclaration(test *testing.T) {
	test.Parallel()
	exporting := "export function onFrame(): void {}\nexport const hidden: () => void = () => 'x';\n"
	for _, importCase := range []struct {
		name     string
		imported string
		wantIds  []string
	}{
		{"a function declaration, proven", "onFrame", nil},
		{"a const annotated void, unproven", "hidden", []string{"voidWidening"}},
	} {
		test.Run(importCase.name, func(test *testing.T) {
			test.Parallel()
			source := "import { " + importCase.imported + " as make } from './Frames.ts';\n" +
				"const wider: () => number | void = make;\nwider();\n"
			result := rule_testing.RunTypedFilesWithSetup(
				test,
				NoVoidWidening,
				map[string]string{"Case.ts": source, "Frames.ts": exporting},
				"Case.ts",
				writeAdamicSupport(test),
			)
			rule_testing.ExpectFindings(test, result, importCase.wantIds...)
		})
	}
}

// TestNoVoidWideningReadsAListenersCallSignature: a value whose interface carries a void call signature is judged as
// a void function type is, handed to a DOM listener that returns any, beside the property of a function type, and
// both are quiet handed to a callback that returns void, ResizeObserver's.
func TestNoVoidWideningReadsAListenersCallSignature(test *testing.T) {
	test.Parallel()
	declarations := "interface CallType { (): void }\ndeclare const a: CallType;\n" +
		"declare const b: { run: () => void };\n"
	widened := declarations + "window.addEventListener('resize', a);\nwindow.addEventListener('resize', b.run);\n"
	result := runAdamicWithDom(test, NoVoidWidening, widened)
	rule_testing.ExpectFindings(test, result, "voidWidening", "voidWidening")
	expectSpans(test, widened, result, "a", "b.run")

	kept := declarations + "const first = new ResizeObserver(a);\nconst second = new ResizeObserver(b.run);\n" +
		"first.disconnect();\nsecond.disconnect();\n"
	rule_testing.ExpectClean(test, runAdamicWithDom(test, NoVoidWidening, kept))
}
