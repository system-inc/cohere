//go:build cohere_planted_panic

package driver

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// plantedPanicMarker is the text that makes the planted rule panic on a file.
const plantedPanicMarker = "cohere-test: panic here"

// plantedFixedPanicMarker is the text that makes the planted rule panic on a file once no `debugger` is left in it, so
// it judges the file as found and crashes on what no-debugger's fix makes of it.
const plantedFixedPanicMarker = "cohere-test: panic once fixed"

// plantedHeldPanicMarker is the text that makes the planted rule panic on a file with prefer-const's fix in it and
// prefer-object-has-own's left out, which it is only once the type guard holds the second.
const plantedHeldPanicMarker = "cohere-test: panic with one fix held"

// plantedBetweenPanicMarker is the text that makes the planted rule panic on a file whose last statement is a plain
// return, which uncoveredReturn's is after one round of fixes and no longer is after the next.
const plantedBetweenPanicMarker = "cohere-test: panic between two rounds"

// A rule that panics on any file holding plantedPanicMarker, or on what the fixes make of one holding
// plantedFixedPanicMarker, plantedHeldPanicMarker or plantedBetweenPanicMarker, so a test can watch a whole run survive
// a rule's crash and say so.
// Compiled only under the cohere_planted_panic tag, which only the binary buildPlantedPanicCohere makes carries: no
// shipped binary has it.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: rule.Rule[rule.NoOptions]{
		Name: "cohere-test/panics-on-marked-file",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			text := ruleContext.SourceFile.Text()
			if strings.Contains(text, plantedPanicMarker) ||
				strings.Contains(text, plantedFixedPanicMarker) && !strings.Contains(text, "debugger;") ||
				strings.Contains(text, plantedHeldPanicMarker) && strings.Contains(text, "const counter") &&
					strings.Contains(text, "hasOwnProperty") ||
				strings.Contains(text, plantedBetweenPanicMarker) && strings.Contains(text, "return;\n}") {
				//cohere:ignore correctness-require-invariant-reason this crash is the test's plant, meant to happen
				panic("planted: Unhandled case in Node.Text: *ast.ComputedPropertyName")
			}
			return nil
		},
	}})
}

// plantedPrinterExtension is a file type only this binary formats.
const plantedPrinterExtension = ".planted"

// A printer that panics on any file holding plantedPanicMarker and hands the panic back as an error, as every printer
// of cohere's does, and leaves any other file as it is, so a test can watch a whole run whose formatter crashes.
func init() {
	native.Register(plantedPrinterExtension, func(
		_ string,
		text string,
		_ format_options.Options,
	) (formatted string, printError error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				formatted, printError = "", fmt.Errorf("planted: %v", recovered)
			}
		}()
		if strings.Contains(text, plantedPanicMarker) {
			//cohere:ignore correctness-require-invariant-reason this crash is the test's plant, meant to happen
			panic("slice bounds out of range [8:7]")
		}
		return text, nil
	})
}
