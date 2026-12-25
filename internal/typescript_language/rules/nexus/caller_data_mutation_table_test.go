package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationTableTypes are tables and reshaped types under names of the project's, some of the project's data
// and some of a host's.
var callerDataMutationTableTypes = strings.Join([]string{
	"type ScoresType = Record<string, number>;",
	"type AgainType = ScoresType;",
	"type TableType<Item> = Record<string, Item>;",
	"type AgesType = TableType<number>;",
	"type SidesType = Record<'left' | 'right', number>;",
	"type SomeType = Partial<Record<string, number>>;",
	"type WrittenType = { [name: string]: number };",
	"interface OpenInterface { [name: string]: number }",
	"type DraftType = Partial<EntryInterface>;",
	"type SlimType = Pick<EntryInterface, 'status'>;",
	"type RestType = Omit<EntryInterface, 'child'>;",
	"type FixedType = Readonly<Record<string, EntryInterface>>;",
	"type ColumnsType = Record<string, string[]>;",
	"interface BoardInterface { columns: ColumnsType }",
	"interface BadgeInterface extends HostElementInterface { label: string }",
	"type HostDraftType = Partial<HostElementInterface>;",
	"type HostSlimType = Pick<HostElementInterface, 'classNames'>;",
	"type HostEnvironmentType = Partial<HostEnvironmentInterface>;",
	"type HeadersType = HostHeadersType;",
	"type PartType = HostPartType<EntryInterface>;",
	"",
}, "\n")

// callerDataMutationShape is a parameter's type, a statement that writes into the parameter, held, and the text the
// finding covers, empty where there's none. generic is a type parameter list where the type has one.
type callerDataMutationShape struct {
	name      string
	generic   string
	held      string
	statement string
	want      string
}

// callerDataMutationRunShapes runs each shape in a function that gives an answer, handed the value and two keys.
func callerDataMutationRunShapes(test *testing.T, shapes []callerDataMutationShape) {
	test.Helper()
	for _, shape := range shapes {
		test.Run(shape.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoCallerDataMutationRunMarked(test, correctnessNoCallerDataMutationHelperSource(
				callerDataMutationTableTypes,
				"export function changed"+shape.generic+"(",
				"    held: "+shape.held+", key: string, status: 'status', names: 'classNames',",
				"): number {",
				"    "+shape.statement,
				"    use([key, status, names]);",
				"    return 1;",
				"}",
			))
			if shape.want == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			correctnessNoCallerDataMutationExpect(test, result, shape.want)
		})
	}
}

// A table is the project's data whatever name its type has, or none: a member set by a key, by a name, deleted, or put
// there by `Object.assign`.
func TestATableIsKnownByWhatItIs(test *testing.T) {
	test.Parallel()

	const member = "held['ada']"
	const set = member + " = 1;"
	callerDataMutationRunShapes(test, []callerDataMutationShape{
		{"a `Record`", "", "Record<string, number>", set, member},
		{"a `Record` with a name", "", "ScoresType", set, member},
		{"a `Record` with a name for its name", "", "AgainType", set, member},
		{"a `Record` by a name that takes its members' type", "", "TableType<number>", set, member},
		{"a `Record` with a name for one of those", "", "AgesType", set, member},
		{"a part of a `Record`", "", "Partial<Record<string, number>>", set, member},
		{"a part of a `Record`, with a name", "", "SomeType", set, member},
		{"written out", "", "{ [name: string]: number }", set, member},
		{"written out, with a name", "", "WrittenType", set, member},
		{"an interface", "", "OpenInterface", set, member},
		{"a `Record` of a few names", "", "Record<'left' | 'right', number>", "held['left'] = 1;", "held['left']"},
		{"a `Record` of a few names, with a name", "", "SidesType", "held.left = 1;", "held.left"},

		{"set by a key worked out as it runs", "", "ScoresType", "held[key] = 1;", "held[key]"},
		{"set by a dot", "", "ScoresType", "held.ada = 1;", "held.ada"},
		{"a member deleted", "", "ScoresType", "delete held['ada'];", "held['ada']"},
		{"a member put there by `Object.assign`", "", "ScoresType", "Object.assign(held, { ada: 1 });", "held"},
		{"a member put there by `Reflect.set`", "", "ScoresType", "Reflect.set(held, 'ada', 1);", "held"},

		{"a table in the parameter", "", "BoardInterface", "held.columns[key] = [];", "held.columns[key]"},
		{"a list in a table", "", "BoardInterface", "held.columns[key].push('a');", "held.columns[key].push"},
		{"a list in a table, by a dot", "", "ColumnsType", "held.ada.push('a');", "held.ada.push"},
		{"a list taken from a table by a pattern", "", "BoardInterface",
			"const { ada } = held.columns; ada.push('a');", "ada.push"},
		{"a list taken from a table by a pattern's key", "", "BoardInterface",
			"const { [key]: list } = held.columns; list.push('a');", "list.push"},
		{"an entry of a readonly table", "", "FixedType", "held.ada.status = '';", "held.ada.status"},
		{"an entry of a readonly table, by a pattern", "", "FixedType",
			"const { ada } = held; ada.status = '';", "ada.status"},
		{"an entry of a readonly table, by a pattern's key", "", "FixedType",
			"const { [key]: entry } = held; entry.status = '';", "entry.status"},
	})
}

// A type that keeps another's properties is whose they are, by its name or not. One that a package names, or an
// interface a host declares, is the package's or the host's.
func TestAReshapedTypeIsWhoseItsPropertiesAre(test *testing.T) {
	test.Parallel()

	const setStatus = "held[status] = '';"
	const setNames = "held[names] = [];"
	const set = "held['ada'] = '';"
	callerDataMutationRunShapes(test, []callerDataMutationShape{
		{"a part of the project's", "", "Partial<EntryInterface>", setStatus, "held[status]"},
		{"a part of the project's, with a name", "", "DraftType", setStatus, "held[status]"},
		{"some of the project's properties, with a name", "", "SlimType", setStatus, "held[status]"},
		{"all but some of the project's, with a name", "", "RestType", setStatus, "held[status]"},
		{"a part of the project's that adds to a host's", "", "Partial<BadgeInterface>", setNames, "held[names]"},
		{"a table of a project's few names, whatever a host has by them", "",
			"Record<keyof HostElementInterface, string[]>", setNames, "held[names]"},

		{"a part of a host's", "", "Partial<HostElementInterface>", setNames, ""},
		{"a part of a host's, with a name", "", "HostDraftType", setNames, ""},
		{"a part of a host's, with a name, by a dot", "", "HostDraftType", "held.classNames = [];", ""},
		{"some of a host's properties, with a name", "", "HostSlimType", setNames, ""},
		{"a host's own", "", "HostElementInterface", setNames, ""},
		{"a host's environment", "", "HostEnvironmentInterface", set, ""},
		{"a part of a host's environment", "", "Partial<HostEnvironmentInterface>", set, ""},
		{"a part of a host's environment, with a name", "", "HostEnvironmentType", set, ""},
		{"a host's table", "", "HostTableInterface", set, ""},
		{"a table the library declares", "", "ImportAttributes", set, ""},
		{"a part of the project's by a package's own helper", "", "HostPartType<EntryInterface>", setStatus, ""},
		{"a part of the project's by a package's own helper, with a name", "", "PartType", setStatus, ""},
		{"a table a package names", "", "HostHeadersType", set, ""},
		{"a table a package names, with a name for it", "", "HeadersType", set, ""},
		{"a host's table in a host's object", "", "HostElementInterface", "held.dataset['ada'] = '';", ""},
	})
}

// A member written into one of several types, or into a type made of several, may be any one's, so each has to be the
// project's. A type parameter is what it extends.
func TestEachPartOfATypeHasToBeTheProjects(test *testing.T) {
	test.Parallel()

	const member = "held['ada']"
	const set = member + " = 1;"
	callerDataMutationRunShapes(test, []callerDataMutationShape{
		{"one of two tables", "", "ScoresType | Record<string, 0 | 1>", set, member},
		{"a table or a list", "", "Record<number, number> | number[]", "held[0] = 1;", "held[0]"},
		{"a table or nothing, once it's known", "", "ScoresType | undefined", "if(held) held['ada'] = 1;", member},
		{"a table and a property of its own", "", "ScoresType & { total: number }", set, member},
		{"two of the project's types together", "", "EntryInterface & { total: number }",
			"held[status] = '';", "held[status]"},
		{"a type parameter that extends a table", "<Held extends ScoresType>", "Held",
			"Object.assign(held, { ada: 1 });", "held"},

		{"a table or a host's object", "", "Record<string, string[]> | HostElementInterface", "held[names] = [];", ""},
		{"a host's object and a property of the project's", "", "HostElementInterface & { label: string }",
			"held[names] = [];", ""},
		{"a type parameter that extends a host's", "<Held extends HostElementInterface>", "Held",
			"Object.assign(held, { ada: 1 });", ""},
	})
}

// A table with a name is judged wherever another is: a helper that changes one is quiet and the call that hands it the
// caller's own is reported, and one that the function makes, or a recursion or a reduce owns, is quiet.
func TestATableWithANameIsJudgedAsAnyOther(test *testing.T) {
	test.Parallel()

	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"handed to a helper, the caller's own and a copy", []string{
			callerDataMutationTableTypes,
			"function give(scores: ScoresType): void { scores['ada'] = 1; }",
			"export function given(scores: ScoresType): ScoresType { give(scores); give({ ...scores }); return scores; }",
		}, []string{"call give(scores)"}},
		{"a table a walk threads through itself", []string{
			callerDataMutationTableTypes,
			"export function count(step: number, known: ScoresType = {}): number {",
			"    if(step > 1) known[step] = count(step - 1, known);",
			"    return step;",
			"}",
		}, nil},
		{"a table a reduce fills", []string{
			callerDataMutationTableTypes,
			"export function counted(names: string[]): ScoresType {",
			"    return names.reduce<ScoresType>((all, name) => { all[name] = 1; return all; }, {});",
			"}",
		}, nil},
		{"a new table, and a copy of the caller's", []string{
			callerDataMutationTableTypes,
			"export function made(scores: ScoresType): ScoresType {",
			"    const fresh: ScoresType = {};",
			"    fresh['ada'] = 1;",
			"    const copy: ScoresType = { ...scores };",
			"    copy['ada'] = fresh['ada'];",
			"    return copy;",
			"}",
		}, nil},
	})
}
