//go:build cohere_rules

package driver

import (
	"strconv"
	"strings"
	"testing"
)

const (
	// draftPlacesPackage hands out drafts, and asks for its steps by a type parameter as Redux Toolkit does.
	draftPlacesPackage = "export type Draft<T> = { -readonly [K in keyof T]: T[K] };\n" +
		"export declare function slice<S, R extends Record<string, (state: Draft<S>) => void>>(\n" +
		"    state: S,\n    steps: R,\n): R;\n"

	// draftPlacesShared is what both sides read. held hands nobody a draft.
	draftPlacesShared = "export interface BoardType {\n    tasks: string[];\n}\n" +
		"export declare const board: BoardType;\nexport declare const flag: boolean;\n" +
		"export declare function held<T>(give: () => T): T;\n"

	draftPlacesTable = "export const table = {\n    added(state: Draft<BoardType>): void {\n" +
		"        state.tasks = [];\n    },\n};\n"

	// draftPlacesMade writes to a draft in a slice, which is let be, and to a caller's own state in held, which isn't.
	draftPlacesMade = "export function sliced() {\n" +
		"    return slice(board, flag ? { added(state: BoardType): void { state.tasks.push('a'); } } : table);\n}\n" +
		"export function kept() {\n" +
		"    return held(() => (flag ? { added(state: BoardType): void { state.tasks.push('b'); } } : table));\n}\n"

	draftPlacesImports = "import { type Draft, slice } from 'drafts';\n" +
		"import { type BoardType, board, flag, held } from './Shared';\n"
)

// Where a declaration stands doesn't move whether a reducer is handed a draft, in a cold run or a warm one (#90sahcq).
// TypeScript keeps one of two functions that could stand for each other, the one it finds first: the upper of two in a
// file, and of two files that import each other the one that a third file leads to last. So the table stands above the
// reducers and below them, and then in a file of its own beside a third that names one of the two.
func TestWhereADeclarationStandsMovesNoDraft(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("node_modules/drafts/package.json", `{"name":"drafts","version":"1.0.0","types":"index.d.ts"}`)
	fixture.write("node_modules/drafts/index.d.ts", draftPlacesPackage)
	fixture.write("source/Shared.ts", draftPlacesShared)
	fixture.write("source/nested/b.ts", "export const b = 1;\n")
	const own = "source/a.ts"
	const other = "source/c.ts"
	const first = "source/A0.ts"
	write := func(ownText, otherText, firstText string) {
		fixture.write(own, ownText)
		fixture.write(other, otherText)
		fixture.write(first, firstText)
	}
	const nothing = "export const nothing = 1;\n"
	write(draftPlacesImports+draftPlacesTable+draftPlacesMade, nothing, nothing)
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	apart := draftPlacesImports + "import { table } from './c';\n" + draftPlacesMade
	table := "import type { Draft } from 'drafts';\nimport { sliced } from './a';\n" +
		"import type { BoardType } from './Shared';\n" + draftPlacesTable + "export const again = () => sliced();\n"
	for _, step := range []struct{ name, own, other, first string }{
		{"the table stands above", draftPlacesImports + draftPlacesTable + draftPlacesMade, nothing, nothing},
		{"the table stands below", draftPlacesImports + draftPlacesMade + draftPlacesTable, nothing, nothing},
		{"the table has a file of its own", apart, table, nothing},
		{"a third file names the reducers' file", apart, table, "export { kept as it } from './a';\n"},
		{"a third file names the table's file", apart, table, "export { table as it } from './c';\n"},
	} {
		write(step.own, step.other, step.first)
		warm, _ := fixture.run(true, "--no-fix", "--json")
		cold, _ := fixture.run(false, "--no-fix", "--json")
		if !strings.Contains(cold, `"typeErrors":0`) {
			test.Errorf("where %s the types don't check, so no rule is heard:\n%s", step.name, cold)
		}
		keptAt := strings.Count(step.own[:strings.Index(step.own, "push('b')")], "\n") + 1
		for name, output := range map[string]string{"cold": cold, "warm": warm} {
			var lines []string
			for finding := range strings.SplitSeq(ruleSettingsCacheFindings(output), "\n") {
				if strings.Contains(finding, own+`"`) &&
					strings.Contains(finding, `"nexus/correctness-no-caller-data-mutation"`) {
					_, after, _ := strings.Cut(finding, `"line":`)
					line, _, _ := strings.Cut(after, ",")
					lines = append(lines, line)
				}
			}
			if want := strconv.Itoa(keptAt); strings.Join(lines, " ") != want {
				test.Errorf("where %s a %s run reports lines %v, want only %s, where held is called", step.name, name,
					lines, want)
			}
		}
	}
}
