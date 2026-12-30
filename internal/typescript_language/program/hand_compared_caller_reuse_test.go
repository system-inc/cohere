package program_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/base"
)

// base/consistency-no-hand-compared-caller judges a comparison by an access table in a file the comparison's own never
// imports. So an edit to the table has to judge the comparison again, though nothing the judged file holds or imports
// moved, and an edit to anything else has to leave it replaying, one to a file the table imports among them.

// The project is a lending library: Service.ts compares a loan's holder with the caller, Table.ts says who a loan's
// holder is, by a const of ToActBy.ts, and Visit.ts holds an entity the table imports and the service doesn't.
const (
	callerReuseToActBy = "import { Caller } from '@nexus/source/Access';\nexport const ToActBy = Caller.profileId;\n"
	callerReuseTable   = "import { Access } from '@nexus/source/Access';\n" +
		"import { LoanEntitySchema } from './Loan';\n" +
		"import { ToActBy } from './ToActBy';\nimport { VisitEntitySchema } from './Visit';\n" +
		"export const visited = VisitEntitySchema;\n" +
		"export const LoanAccess = Access.fromEntity(LoanEntitySchema, " +
		"{ relationships: { Holder: { holderProfileId: ToActBy } } });\n"
	callerReuseVisit = "import * as Schema from '@nexus/source/Schema';\n" +
		"export const VisitEntitySchema = Schema.entity('Visit', { deviceKey: Schema.text() });\n"
)

func callerReuseProject(test *testing.T) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json": `{
    "compilerOptions": {
        "target": "ES2022", "lib": ["ES2022"], "module": "esnext", "moduleResolution": "bundler",
        "strict": true, "noEmit": true, "types": [],
        "paths": { "@base/*": ["./libraries/base/*"], "@nexus/*": ["./libraries/nexus/*"] }
    },
    "include": ["**/*.ts"]
}`,
		"libraries/nexus/source/Schema.ts": "export interface SchemaInterface<Output> " +
			"{ readonly read: () => Output }\n" +
			"export declare function entity<Fields>(identifier: string, fields: Fields): {\n" +
			"    readonly fields: Fields;\n    readonly row: { [Key in keyof Fields]: " +
			"Fields[Key] extends SchemaInterface<infer Output> ? Output : never };\n};\n" +
			"export declare function text(): SchemaInterface<string>;\n",
		"libraries/nexus/source/Access.ts": "export const Caller = " +
			"{ profileId: { caller: 'ProfileId' }, deviceId: { caller: 'DeviceId' } } as const;\n" +
			"export declare function accessFromEntity(entity: object, said: object): object;\n" +
			"export const Access = { fromEntity: accessFromEntity };\n",
		"libraries/base/source/Session.ts": "export interface AccountContextInterface { readonly profileId: string }\n",
		"source/Loan.ts": "import * as Schema from '@nexus/source/Schema';\n" +
			"export const LoanEntitySchema = Schema.entity('Loan', " +
			"{ holderProfileId: Schema.text(), lenderProfileId: Schema.text() });\n" +
			"export type LoanType = (typeof LoanEntitySchema)['row'];\n",
		"source/Visit.ts":   callerReuseVisit,
		"source/ToActBy.ts": callerReuseToActBy,
		"source/Table.ts":   callerReuseTable,
		"source/Service.ts": "import type { AccountContextInterface } from '@base/source/Session';\n" +
			"import type { LoanType } from './Loan';\n" +
			"export const isMine = (loan: LoanType, account: AccountContextInterface) =>\n" +
			"    loan.holderProfileId === account.profileId;\n",
	})
}

// callerReuseRule is the registered rule, counted in counter.
func callerReuseRule(test *testing.T, counter *countingRule) []rule.Entry {
	test.Helper()
	for _, registered := range registry.All() {
		if registered.Name == base.ConsistencyNoHandComparedCaller.Name {
			return []rule.Entry{counter.wrap(registered)}
		}
	}
	test.Fatal("the rule isn't registered, so this proves nothing")
	return nil
}

func TestAnAccessTablesEditReachesAComparisonThatNeverImportsIt(test *testing.T) {
	test.Parallel()
	const found = "comparedByHand"
	for name, row := range map[string]struct {
		file          string
		first, second string
		before, after []string
		isReplayed    bool
	}{
		"a table is added": {
			file: "source/Table.ts", first: "export const none = 1;\n", second: callerReuseTable,
			after: []string{found},
		},
		"the table is deleted": {
			file: "source/Table.ts", first: callerReuseTable, before: []string{found},
		},
		"the table lets go of the column": {
			file: "source/Table.ts", first: callerReuseTable, before: []string{found},
			second: strings.Replace(callerReuseTable, "holderProfileId: ToActBy", "holderProfileId: null", 1),
		},
		"the table names another relationship by the column": {
			file: "source/Table.ts", first: callerReuseTable, before: []string{found}, after: []string{found},
			second: strings.Replace(callerReuseTable, "Holder:", "Keeper:", 1),
		},
		"the table goes by another column": {
			file: "source/Table.ts", first: callerReuseTable, before: []string{found},
			second: strings.Replace(callerReuseTable, "holderProfileId: ToActBy", "lenderProfileId: ToActBy", 1),
		},
		"the relationship comes to ask more than the column": {
			file: "source/Table.ts", first: callerReuseTable, before: []string{found},
			second: strings.Replace(callerReuseTable, "holderProfileId: ToActBy",
				"holderProfileId: ToActBy, isLate: true", 1),
		},
		"the const the table holds the column to is somebody else's": {
			file: "source/ToActBy.ts", first: callerReuseToActBy, before: []string{found},
			second: "export const ToActBy = 'nobody';\n",
		},
		"the const the table holds the column to is another of the caller's own": {
			file: "source/ToActBy.ts", first: callerReuseToActBy, before: []string{found},
			second: strings.Replace(callerReuseToActBy, "Caller.profileId", "Caller.deviceId", 1),
		},
		"another entity in a file the table imports": {
			file: "source/Visit.ts", first: callerReuseVisit, before: []string{found}, after: []string{found},
			second: callerReuseVisit + "export const PenEntitySchema = Schema.entity('Pen', { ink: Schema.text() });\n",
			// The table's own types moved, and what it says of the column didn't.
			isReplayed: true,
		},
		"another const in the table's file": {
			file: "source/Table.ts", first: callerReuseTable, before: []string{found}, after: []string{found},
			second: "export const shelves = 3;\n" + callerReuseTable, isReplayed: true,
		},
		"a file nobody imports": {
			file: "source/Pen.ts", second: "export const pen = 'blue';\n", before: []string{found},
			after: []string{found}, isReplayed: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := callerReuseProject(test)
			// write puts text in the row's file, and leaves none for an empty one.
			write := func(text string) {
				path := filepath.Join(root, filepath.FromSlash(row.file))
				if text == "" {
					if removeError := os.Remove(path); removeError != nil && !os.IsNotExist(removeError) {
						test.Fatal(removeError)
					}
					return
				}
				if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			configuration := &settings.Configuration{Root: root, Rules: map[string]settings.RuleSetting{
				base.ConsistencyNoHandComparedCaller.Name: {Severity: settings.SeverityError},
			}}
			counter := &countingRule{ran: map[string]int{}}
			rules := callerReuseRule(test, counter)
			key := program.HashRuleSet([]string{"fixture"})

			write(row.first)
			first, recorded, shapes := spreadWalk(test, root, rules, configuration, key, nil, nil)
			if got := exactFindings(first, "Service.ts"); !slices.Equal(got, row.before) {
				test.Fatalf("the recorded run finds %v, want %v", got, row.before)
			}
			write(row.second)
			counter.ran = map[string]int{}
			warm, _, _ := spreadWalk(test, root, rules, configuration, key, recorded, shapes)
			ran := counter.snapshot()["Service.ts"]
			cold, _, _ := spreadWalk(test, root, rules, configuration, key, nil, nil)
			if got := exactFindings(cold, "Service.ts"); !slices.Equal(got, row.after) {
				test.Fatalf("a cold run after the edit finds %v, want %v", got, row.after)
			}
			if !reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
				test.Errorf("a warm run after the edit differs from a cold one:\n warm %v\n cold %v",
					diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics))
			}
			if (ran == 0) != row.isReplayed {
				test.Errorf("the rule ran on Service.ts %d times, want it replayed to be %t", ran, row.isReplayed)
			}
		})
	}
}

// A table's edit moves the rule's fingerprint for every file, and a file that holds no name a finding needs isn't
// judged for it, while one that holds a single function's is.
func TestAnAccessTablesEditJudgesOnlyFilesThatHoldAName(test *testing.T) {
	test.Parallel()
	root := callerReuseProject(test)
	for name, text := range map[string]string{
		"source/Nameless.ts": "export const same = (left: string, right: string) => left === right;\n",
		"source/Named.ts":    "export { heldDeviceIdFromRequest as deviceOf } from '@base/source/HeldDevice';\n",
		"libraries/base/source/HeldDevice.ts": "export declare function heldDeviceIdFromRequest(" +
			"request: object): string;\n",
	} {
		if writeError := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text),
			0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	configuration := &settings.Configuration{Root: root, Rules: map[string]settings.RuleSetting{
		base.ConsistencyNoHandComparedCaller.Name: {Severity: settings.SeverityError},
	}}
	counter := &countingRule{ran: map[string]int{}}
	rules := callerReuseRule(test, counter)
	key := program.HashRuleSet([]string{"fixture"})
	_, recorded, shapes := spreadWalk(test, root, rules, configuration, key, nil, nil)
	if first := counter.snapshot(); first["Nameless.ts"] != 1 || first["Named.ts"] != 1 {
		test.Fatalf("the recorded run handed the rule %v, want each file once", first)
	}

	edited := strings.Replace(callerReuseTable, "Holder:", "Keeper:", 1)
	if writeError := os.WriteFile(filepath.Join(root, "source", "Table.ts"), []byte(edited), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	warm, _, _ := spreadWalk(test, root, rules, configuration, key, recorded, shapes)
	ran := counter.snapshot()
	for name, want := range map[string]int{"Service.ts": 1, "Named.ts": 1, "Nameless.ts": 0, "Loan.ts": 0} {
		if ran[name] != want {
			test.Errorf("after the table's edit the rule ran on %s %d times, want %d", name, ran[name], want)
		}
	}
	cold, _, _ := spreadWalk(test, root, rules, configuration, key, nil, nil)
	if !reflect.DeepEqual(diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
		test.Errorf("a warm run after the edit differs from a cold one:\n warm %v\n cold %v",
			diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics))
	}
}

// A file is type-checked before its rules ask about it, and a table's file is read while another is judged. So the
// verdict is the same whichever worker has the table's file, on whichever checker, and where none has it at all: a run
// of the judged file alone.
func TestAnAccessTableReadsAlikeWhicheverWorkerHasItsFile(test *testing.T) {
	test.Parallel()
	root := callerReuseProject(test)
	for name, row := range map[string]struct {
		checkers  int
		isForeign bool
		isAlone   bool
	}{
		"one checker":                      {checkers: 1},
		"four checkers":                    {checkers: 4},
		"checkers that own none of theirs": {checkers: 4, isForeign: true},
		"the judged file alone":            {checkers: 4, isAlone: true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
				CurrentDirectory:      root,
				Checkers:              row.checkers,
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			graph.WalkOnForeignCheckers = row.isForeign
			files := graph.ProjectFiles()
			if row.isAlone {
				files = slices.DeleteFunc(slices.Clone(files), func(file *ast.SourceFile) bool {
					return filepath.Base(file.FileName().AsString()) != "Service.ts"
				})
				if len(files) != 1 {
					test.Fatalf("%d files are judged, want Service.ts alone", len(files))
				}
			}
			counter := &countingRule{ran: map[string]int{}}
			result, walkError := graph.Walk(context.Background(), files, callerReuseRule(test, counter))
			if walkError != nil {
				test.Fatal(walkError)
			}
			if got := exactFindings(result, "Service.ts"); !slices.Equal(got, []string{"comparedByHand"}) {
				test.Errorf("found %v, want the one comparison", got)
			}
		})
	}
}
