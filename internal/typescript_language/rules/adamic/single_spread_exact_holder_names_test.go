package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A holder is found by the marker's name in its file, and a re-export may give the marker a longer one. A comment that
// says the name makes no holder of a file.
func TestAHolderOfARenamedMarkerIsFound(test *testing.T) {
	test.Parallel()
	const reflects = `export function names(value: { readonly facts: { a: number } }): string[] {
	return Object.keys(value);
}
`
	const renamed = `import type { ExactTypeOf } from './Barrel.ts';
export interface Holder { readonly facts: ExactTypeOf<{ a: number }> }
`
	files := func(holder string) map[string]string {
		return map[string]string{
			"Markers.ts": exactMarkerHome,
			"Barrel.ts":  "export type { ExactType as ExactTypeOf } from './Markers.ts';\n",
			"Holder.ts":  holder,
			"Case.ts":    reflects,
		}
	}
	rule_testing.ExpectFindings(test, runGuarded(test, files(renamed), heldGuardsOn), "reflectedHolder")
	rule_testing.ExpectClean(test, runGuarded(test,
		files("// An ExactType would be held here.\nexport interface Holder { readonly facts: { a: number } }\n"),
		heldGuardsOn))
}
