//go:build cohere_rules

package driver

import (
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// overloadedRow is a file whose one call chooses its overload by what stands around it. Checked from the top,
// `gather(...)` is handed pairs and takes the first. Asked about alone, it is handed plain lists and takes the second.
// So what `values` is rests on whether the file was checked before a rule asked.
func overloadedRow(overloads string) string {
	return "type StoredRowType = Readonly<Record<string, unknown>> & { readonly history: string | undefined };\n" +
		overloads + `
export function rowsByName(
    columns: readonly string[],
    rows: readonly (readonly (string | null)[])[],
): ReadonlyMap<string, StoredRowType> {
    return new Map(
        rows.map(function(row) {
            const values = gather(columns.map((column, place) => [column, row[place]]));
            const history = typeof values.history === 'string' ? values.history : undefined;
            return [String(values.id), { ...values, history }];
        }),
    );
}
`
}

// overloadedRows are the two ways round: the one where a call asked about alone reads `any`, so a rule reports good
// code, and the one where it reads a type, so a rule is silent about code that is wrong.
var overloadedRows = map[string]struct {
	overloads string
	unsafe    int
}{
	"asked alone it is any": {
		"declare function gather<Value>(pairs: Iterable<readonly [PropertyKey, Value]>): { [key: string]: Value };\n" +
			"declare function gather(lists: Iterable<readonly any[]>): any;\n", 0,
	},
	"asked alone it has a type": {
		"declare function gather<Value>(pairs: Iterable<readonly [PropertyKey, Value]>): any;\n" +
			"declare function gather(lists: Iterable<readonly any[]>): { [key: string]: unknown };\n", 6,
	},
}

// newOverloadedFixture is a project of one overloaded row, a file beside it to edit, and others nothing imports, so
// most of its types replay whatever is edited.
func newOverloadedFixture(test *testing.T, overloads string) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler","noUncheckedIndexedAccess":true},"include":["source"]}`)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
		`"@typescript-eslint/no-unsafe-assignment":"error","@typescript-eslint/no-unsafe-return":"error",`+
		`"@typescript-eslint/no-unsafe-member-access":"error"}}`))
	fixture.write("source/Row.ts", overloadedRow(overloads))
	for index := range 8 {
		fixture.write("source/Still"+strconv.Itoa(index)+".ts", "export const still = 1;\n")
	}
	fixture.commit()
	return fixture
}

// unsafeCount is how many findings a run printed of the rules that ask whether a value is `any`.
func unsafeCount(output string) int {
	count := 0
	for line := range strings.Lines(output) {
		if strings.Contains(line, "source/Row.ts:") && strings.Contains(line, "no-unsafe-") {
			count++
		}
	}
	return count
}

// TestARuleIsToldWhatTheTypeCheckFinds holds every kind of run to a cold one's answer: one that checks no types, one
// whose types replay, one that says more of itself and so replays no findings, and one that walks each file on a
// checker that doesn't own it (#ff74s5n).
func TestARuleIsToldWhatTheTypeCheckFinds(test *testing.T) {
	test.Parallel()
	for name, row := range overloadedRows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newOverloadedFixture(test, row.overloads)
			for _, step := range []struct {
				about       string
				environment []string
				arguments   []string
			}{
				{"cold", nil, []string{"--no-fix", "--no-cache"}},
				{"lint alone, cold", nil, []string{"--lint", "--no-cache"}},
				{"every file on another's checker", []string{testForeignCheckersVariable + "=1"},
					[]string{"--no-fix", "--no-cache"}},
				{"the file named, with nothing saved", nil, []string{"--no-fix", "source/Row.ts"}},
				{"the file named again", nil, []string{"--no-fix", "source/Row.ts"}},
				{"the whole, its types saved", nil, []string{"--no-fix"}},
				{"the whole again", nil, []string{"--no-fix"}},
				{"timed, its types saved", nil, []string{"--no-fix", "--timing"}},
				{"with its coverage, its types saved", nil, []string{"--no-fix", "--coverage"}},
				{"lint alone, its types saved", nil, []string{"--lint"}},
			} {
				output, _ := fixture.runAs(inProcessRun{}, fixture.root,
					append([]string{testCheckersVariable + "=4"}, step.environment...),
					append([]string{"--no-format", "--verbose"}, step.arguments...)...)
				if found := unsafeCount(output); found != row.unsafe {
					test.Errorf("%s: %d findings of `any`, want %d:\n%s", step.about, found, row.unsafe, output)
				}
			}
		})
	}
}
