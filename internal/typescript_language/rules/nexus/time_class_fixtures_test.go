package nexus

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// What the tests of the rules that read nexus's time classes share: the classes as nexus declares them, and each shape
// of nexus a program may have, since a rule that knows one shape alone reads nothing on the others and passes.

// The files the fixtures' `paths` map each time class's module to.
const (
	instantClassFile      = "libraries/nexus/source/time/value/Instant.ts"
	durationClassFile     = "libraries/nexus/source/time/Duration.ts"
	calendarDateFile      = "libraries/nexus/source/time/CalendarDate.ts"
	calendarMonthFile     = "libraries/nexus/source/time/CalendarMonth.ts"
	calendarDateTimeFile  = "libraries/nexus/source/time/CalendarDateTime.ts"
	calendarTimeOfDayFile = "libraries/nexus/source/time/CalendarTimeOfDay.ts"
)

// instantClassFixture is nexus's Instant class, with the members the rules' messages and fixes name, one a line so
// withoutMember can take one away.
const instantClassFixture = `
export interface ZonedDateTimeInterface {
    readonly year: number;
    readonly month: number;
    readonly day: number;
    readonly timeZone: string;
}
export declare class Instant {
    private readonly nanosecondsSinceUnixEpoch: bigint;
    private constructor(nanosecondsSinceUnixEpoch: bigint);
    static fromRfc3339DateTime(text: string): Instant;
    static fromMillisecondsSinceUnixEpoch(milliseconds: number): Instant;
    static fromZonedDateTime(fields: ZonedDateTimeInterface): Instant;
    static fromDate(date: Date): Instant;
    compare(other: Instant): number;
    isBefore(other: Instant): boolean;
    isAfter(other: Instant): boolean;
    equals(other: Instant): boolean;
    toMillisecondsSinceUnixEpoch(): number;
    toSecondsSinceUnixEpoch(): number;
    toDate(): Date;
}
`

// instantFunctionsFixture is what nexus keeps at `@nexus/source/time/Instant` beside the class: `InstantType`, now a
// name for the class, and the functions callers reached an instant through before it.
const instantFunctionsFixture = `
import { type ZonedDateTimeInterface, Instant as InstantValue } from './value/Instant';
export type InstantType = InstantValue;
export declare const Instant: {
    fromRfc3339DateTime(text: string): InstantType;
    fromMillisecondsSinceUnixEpoch(milliseconds: number): InstantType;
    fromZonedDateTime(fields: ZonedDateTimeInterface): InstantType;
    fromDate(date: Date): InstantType;
    parse(value: string | number | null | undefined): InstantType | null;
    compare(left: InstantType, right: InstantType): number;
    isBefore(left: InstantType, right: InstantType): boolean;
    isAfter(left: InstantType, right: InstantType): boolean;
    toMillisecondsSinceUnixEpoch(instant: InstantType): number;
    toSecondsSinceUnixEpoch(instant: InstantType): number;
    toDate(instant: InstantType): Date;
};
`

// durationClassFixture is nexus's Duration, which orders by `compare` alone and answers a sum and a difference.
const durationClassFixture = `
export declare class Duration {
    private readonly nanoseconds: bigint;
    private constructor(nanoseconds: bigint);
    static fromSeconds(seconds: number): Duration;
    compare(other: Duration): number;
    equals(other: Duration): boolean;
    add(other: Duration): Duration;
    subtract(other: Duration): Duration;
    total(unit: 'Millisecond' | 'Second'): number;
}
`

// calendarClassFixture is one of nexus's calendar classes by its name, each of which has all four members.
func calendarClassFixture(name string) string {
	return "\nexport declare class " + name + " {\n    private readonly days: number;\n" +
		"    private constructor(days: number);\n    static parse(text: string): " + name + ";\n" +
		"    compare(other: " + name + "): number;\n    isBefore(other: " + name + "): boolean;\n" +
		"    isAfter(other: " + name + "): boolean;\n    equals(other: " + name + "): boolean;\n}\n"
}

// withoutMember is a class fixture with every line declaring member taken out.
func withoutMember(fixture string, member string) string {
	kept := []string{}
	for _, line := range strings.Split(fixture, "\n") {
		if !strings.Contains(line, " "+member+"(") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// timeClassShape is one shape of nexus with the Instant class: the files it adds to a program, and the module the
// class is imported from there, which a message names and a fix imports.
type timeClassShape struct {
	name   string
	files  map[string]string
	module string
	// makesNoDate is whether the shape's Instant has no `toDate`.
	makesNoDate bool
}

// otherTimeClassFiles are the five time classes beside Instant, the same in every shape.
func otherTimeClassFiles() map[string]string {
	return map[string]string{
		durationClassFile:     durationClassFixture,
		calendarDateFile:      calendarClassFixture("CalendarDate"),
		calendarMonthFile:     calendarClassFixture("CalendarMonth"),
		calendarDateTimeFile:  calendarClassFixture("CalendarDateTime"),
		calendarTimeOfDayFile: calendarClassFixture("CalendarTimeOfDay"),
	}
}

// timeClassShapes are each shape of nexus a rule must judge: the class beside the functions that came before it, the
// class alone in its own module, the class at `@nexus/source/time/Instant` with no `InstantType`, and the class there
// under both names, whose `equals` takes any value, whose Instant makes no Date and whose Duration is read by
// `toMilliseconds`.
func timeClassShapes() []timeClassShape {
	shapes := []timeClassShape{
		{name: "the class beside the functions", module: instantClassModule, files: map[string]string{
			instantClassFile: instantClassFixture, instantCapabilityFile: instantFunctionsFixture}},
		{name: "the class at time/value/Instant alone", module: instantClassModule, files: map[string]string{
			instantClassFile: instantClassFixture}},
		{name: "the class at time/Instant", module: instantCapabilityModule, files: map[string]string{
			instantCapabilityFile: instantClassFixture}},
		{name: "the class at time/Instant under both names", module: instantCapabilityModule, makesNoDate: true,
			files: map[string]string{instantCapabilityFile: strings.Replace(
				withoutMember(instantClassFixture, "toDate"), "static fromRfc3339DateTime(text: string)",
				"static fromRfc3339DateTime<const Text extends string>(text: Text)", 1) +
				"export type InstantType = Instant;\n"}},
	}
	for _, shape := range shapes {
		for name, contents := range otherTimeClassFiles() {
			shape.files[name] = contents
		}
	}
	latest := shapes[3].files
	for name, contents := range latest {
		latest[name] = regexp.MustCompile(`equals\(other: \w+\)`).ReplaceAllString(contents, "equals(other: unknown)")
	}
	latest[durationClassFile] = strings.Replace(latest[durationClassFile],
		"total(unit: 'Millisecond' | 'Second'): number;", "toMilliseconds(): number;", 1)
	return shapes
}

// program is the shape's program with source as the subject at subject.
func (shape timeClassShape) program(subject string, source string) map[string]string {
	files := map[string]string{"tsconfig.json": instantTsconfig}
	for name, contents := range shape.files {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// timeClassImports import every time class, Instant from the module the shape has it in.
func (shape timeClassShape) timeClassImports() string {
	return "import { CalendarDate } from '@nexus/source/time/CalendarDate';\n" +
		"import { CalendarDateTime } from '@nexus/source/time/CalendarDateTime';\n" +
		"import { CalendarMonth } from '@nexus/source/time/CalendarMonth';\n" +
		"import { CalendarTimeOfDay } from '@nexus/source/time/CalendarTimeOfDay';\n" +
		"import { Duration } from '@nexus/source/time/Duration';\n" +
		"import { Instant } from '" + shape.module + "';\n" +
		"export const classes = [CalendarDate, CalendarDateTime, CalendarMonth, CalendarTimeOfDay, Duration, " +
		"Instant];\n"
}

// timeClassCase is one source judged below a shape's imports, and the message ids it gives, none where it is silent.
type timeClassCase struct {
	name    string
	source  string
	wantIds []string
}

// runTimeClassCases runs each case under a rule on every shape of nexus, and holds it to its ids with no fix.
func runTimeClassCases(test *testing.T, subject rule.Rule[rule.NoOptions], cases []timeClassCase) {
	test.Helper()
	for _, shape := range timeClassShapes() {
		for _, classCase := range cases {
			test.Run(shape.name+"/"+classCase.name, func(test *testing.T) {
				test.Parallel()
				files := shape.program(instantSubject, shape.timeClassImports()+classCase.source)
				result := rule_testing.RunTypedFiles(test, subject, files, instantSubject)
				if len(classCase.wantIds) == 0 {
					rule_testing.ExpectClean(test, result)
					return
				}
				rule_testing.ExpectFindings(test, result, classCase.wantIds...)
				for index, diagnostic := range result.Diagnostics {
					if len(diagnostic.Fixes) != 0 {
						test.Fatalf("finding %d carries a fix: %+v", index, diagnostic.Fixes)
					}
				}
			})
		}
	}
}

// expectMessage holds a message to every part it must say and every part it must not.
func expectMessage(test *testing.T, description string, says []string, neverSays []string) {
	test.Helper()
	for _, part := range says {
		if !strings.Contains(description, part) {
			test.Errorf("the message %q doesn't say %q", description, part)
		}
	}
	for _, part := range neverSays {
		if strings.Contains(description, part) {
			test.Errorf("the message %q says %q", description, part)
		}
	}
}

// refusedStatements are the statements TypeScript refuses of those given, each compiled in a file of its own below
// header, over a shape's nexus, so a rule that leaves a form to TypeScript is shown leaving it to an error.
func refusedStatements(
	test *testing.T,
	shape timeClassShape,
	header string,
	statements []string,
) map[string]bool {
	test.Helper()
	directory := test.TempDir()
	files := shape.program("source/orders/Header.ts", "export {};\n")
	statementOf := map[string]string{}
	for index, statement := range statements {
		name := "source/statements/Statement" + strings.Repeat("I", index+1) + ".ts"
		files[name] = header + statement + ";\n"
		statementOf[filepath.Base(name)] = statement
	}
	for name, contents := range files {
		filePath := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(filePath), 0o755); createError != nil {
			test.Fatalf("creating the folder for %s: %v", name, createError)
		}
		if writeError := os.WriteFile(filePath, []byte(rule_testing.FixtureText(contents)), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the statements: %v", buildError)
	}
	refused := map[string]bool{}
	for _, diagnostic := range graph.Program.GetSemanticDiagnostics(context.Background(), nil) {
		statement, isStatement := statementOf[filepath.Base(diagnostic.File().FileName().AsString())]
		if !isStatement {
			test.Fatalf("the fixture itself has a type error: %s", diagnostic.String())
		}
		refused[statement] = true
	}
	return refused
}

// programFingerprintOf is a rule's program fingerprint over a fixture, read through a probe that runs the rule's own
// ProgramFingerprint with the view the walk hands it.
func programFingerprintOf(
	test *testing.T,
	subject rule.Rule[rule.NoOptions],
	files map[string]string,
	fileName string,
) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := subject
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = subject.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, fileName)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// TestTimeRulesFingerprintTheModulesTheyRead: an edit to a module a rule reads moves its program fingerprint, so no
// verdict replays over it, and an edit to a file no rule reads moves none.
func TestTimeRulesFingerprintTheModulesTheyRead(test *testing.T) {
	test.Parallel()
	instantFiles := []string{instantClassFile, instantCapabilityFile}
	everyClassFile := append([]string{durationClassFile, calendarDateFile, calendarMonthFile, calendarDateTimeFile,
		calendarTimeOfDayFile}, instantFiles...)
	shape := timeClassShapes()[0]
	source := "export const judge = (left: Date, right: Date): boolean => left < right;\n"
	for _, subject := range []struct {
		rule  rule.Rule[rule.NoOptions]
		reads []string
	}{
		{CorrectnessNoInstantOperator, everyClassFile},
		{CorrectnessNoUnitlessInstantNumber, instantFiles},
		{CorrectnessNoDate, instantFiles},
		{CorrectnessRequireInstant, instantFiles},
	} {
		test.Run(subject.rule.Name, func(test *testing.T) {
			test.Parallel()
			before := programFingerprintOf(test, subject.rule, shape.program(instantSubject, source), instantSubject)
			for _, name := range subject.reads {
				files := shape.program(instantSubject, source)
				files[name] += "export const edited = true;\n"
				if programFingerprintOf(test, subject.rule, files, instantSubject) == before {
					test.Errorf("an edit to %s left the fingerprint unchanged, so a verdict would replay over it", name)
				}
			}
			files := shape.program(instantSubject, source)
			files["source/world/World.ts"] = "export const world = 1;\n"
			if programFingerprintOf(test, subject.rule, files, instantSubject) != before {
				test.Error("a file the rule never reads moved the fingerprint")
			}
		})
	}
}
