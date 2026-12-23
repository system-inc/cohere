package nexus

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// What a capability's members decide: a rule that sends a reach through one of nexus's capabilities judges every
// program that exports it, and asks after a member only to name it or call it. A member nexus renames then costs a
// finding its fix, and never the finding.

// capabilityRow is one program of a rule in the family: its files with the capability a case hands it, the file it
// judges, and the findings it wants.
type capabilityRow struct {
	// name is the object the capability's module exports, and file where the program's `paths` map that module.
	name    string
	file    string
	files   map[string]string
	subject string
	wantIds []string
	run     func(test *testing.T, files map[string]string) rule_testing.Result
}

// capabilityRowOf is a rule's row, run with no options.
func capabilityRowOf[Options any](
	judged rule.Rule[Options],
	name string,
	file string,
	files map[string]string,
	subject string,
	wantIds ...string,
) capabilityRow {
	return capabilityRow{name: name, file: file, files: files, subject: subject, wantIds: wantIds,
		run: func(test *testing.T, files map[string]string) rule_testing.Result {
			test.Helper()
			return rule_testing.RunTypedFiles(test, judged, files, subject)
		}}
}

// capabilityReaches are a source that reaches the world every way each rule reports.
const (
	capabilityClockReaches = "export const reads = [Date.now(), new Date(), performance.now()];\n" +
		"setTimeout(() => undefined, 1);\nsetInterval(() => undefined, 1);\n"
	capabilityRandomReaches = "export const draws = [Math.random(), crypto.randomUUID(), " +
		"crypto.getRandomValues(new Uint8Array(1))];\n"
	capabilityEnvironmentReaches = "export const home = process.env.HOME;\nprocess.env.MODE = 'quiet';\n" +
		"delete process.env.MODE;\nexport const names = Object.keys(process.env);\n" +
		"export const again = [process.env.PORT, process.env.PORT];\nObject.assign(process.env, {});\n"
	capabilityDirectoryReaches = "export const root = process.cwd();\nprocess.chdir('/');\n"
	capabilityInstantReaches   = "export const made = new Date(0);\n" +
		"export const order = (left: Date, right: Date): boolean => left < right;\n" +
		"export const read = (at: Date): number => at.getTime();\n"
)

// capabilityRows are each rule of the family by its name.
func capabilityRows() map[string]capabilityRow {
	instantFile := func() map[string]string { return instantFiles(instantSubject, capabilityInstantReaches, nil) }
	return map[string]capabilityRow{
		"nexus/correctness-require-clock": capabilityRowOf(CorrectnessRequireClock, clockCapabilityName,
			clockCapabilityFile, clockFiles(clockSubject, capabilityClockReaches, nil), clockSubject,
			"dateNow", "newDate", "performanceNow", "timeout", "interval"),
		"nexus/correctness-require-random": capabilityRowOf(CorrectnessRequireRandom, randomCapabilityName,
			randomCapabilityFile, randomFiles(randomSubject, capabilityRandomReaches, nil), randomSubject,
			"mathRandom", "randomUuid", "getRandomValues"),
		"nexus/correctness-require-environment-variable": capabilityRowOf(CorrectnessRequireEnvironmentVariable,
			environmentVariableCapabilityName, environmentVariableCapabilityFile,
			environmentVariableFiles(environmentVariableSubject, capabilityEnvironmentReaches),
			environmentVariableSubject, "environmentVariable", "setEnvironmentVariable", "deleteEnvironmentVariable",
			"environmentVariables", "repeatedEnvironmentVariable", "repeatedEnvironmentVariable",
			"writeEnvironmentVariables"),
		"nexus/correctness-require-working-directory": capabilityRowOf(CorrectnessRequireWorkingDirectory,
			workingDirectoryCapabilityName, workingDirectoryProcessFile,
			workingDirectoryFiles(workingDirectorySubject, capabilityDirectoryReaches), workingDirectorySubject,
			"workingDirectory", "changeWorkingDirectory"),
		"nexus/correctness-require-process-end": capabilityRowOf(CorrectnessRequireProcessEnd,
			processEndCapabilityName, processEndProcessFile, processEndFiles(processEndSubject, processEndFail),
			processEndSubject, "exit"),
		"nexus/correctness-require-standard-streams": capabilityRowOf(CorrectnessRequireStandardStreams,
			standardStreamsLogName, standardStreamsLogFile,
			standardStreamsFiles(standardStreamsSubject, standardStreamsEveryWrite), standardStreamsSubject,
			"log", "log", "log", "log", "log"),
		"nexus/correctness-require-schema-serialization": capabilityRowOf(
			CorrectnessRequireSchemaSerialization, schemaSerializationJsonName, schemaSerializationJsonFile,
			schemaSerializationFiles(schemaSerializationEveryCrossing, nil), schemaSerializationSubject,
			"write", "read"),
		"nexus/correctness-require-instant": capabilityRowOf(CorrectnessRequireInstant, instantCapabilityName,
			instantCapabilityFile, instantFile(), instantSubject, "instant"),
		"nexus/correctness-no-instant-operator": capabilityRowOf(CorrectnessNoInstantOperator, instantCapabilityName,
			instantCapabilityFile, instantFile(), instantSubject, "orderByOperator"),
		"nexus/correctness-no-unitless-instant-number": capabilityRowOf(CorrectnessNoUnitlessInstantNumber,
			instantCapabilityName, instantCapabilityFile, instantFile(), instantSubject, "unitlessNumber"),
		"nexus/correctness-no-date": capabilityRowOf(CorrectnessNoDate, instantCapabilityName, instantCapabilityFile,
			instantFiles(instantSubject, "export type Stamp = Date;\n", nil), instantSubject, noDateType),
		"nexus/consistency-no-duration-at-name": capabilityRowOf(ConsistencyNoDurationAtName, instantCapabilityName,
			instantCapabilityFile, durationAtNameFiles(instantSubject, durationAtNameDuration+
				"export interface RowInterface { createdAt: Duration }\n"), instantSubject, durationAtNameId),
		"nexus/correctness-no-time-round-trip": capabilityRowOf(CorrectnessNoTimeRoundTrip, instantCapabilityName,
			instantCapabilityFile, timeRoundTripFiles(instantSubject, timeRoundTripCalendarDate+
				"export const same = CalendarDate.fromIso8601Date(date.toIso8601Date());\n"), instantSubject,
			timeRoundTripId),
	}
}

// capabilityHelper is the type that reads whether a program has a capability, which every rule of the family makes one
// of, each through a function that returns it.
const capabilityHelper = "capabilityJudgment"

// makesCapabilityHelper says whether a function is one of those, told by what it returns and never by its own name.
func makesCapabilityHelper(function *ast.FuncDecl) bool {
	if function.Recv != nil || function.Type.Results == nil {
		return false
	}
	for _, result := range function.Type.Results.List {
		pointer, isPointer := result.Type.(*ast.StarExpr)
		if !isPointer {
			continue
		}
		if pointed, isName := pointer.X.(*ast.Ident); isName && pointed.Name == capabilityHelper {
			return true
		}
	}
	return false
}

// capabilityFamily are the names of the package's rules that make a capabilityHelper, read off the package's own
// source: each name a declaration writes is followed to the declarations it names, so a rule that makes one through a
// judgment of its own is found with the ones that make one themselves.
func capabilityFamily(test *testing.T) []string {
	test.Helper()
	entries, readError := os.ReadDir(".")
	if readError != nil {
		test.Fatalf("reading the package's folder: %v", readError)
	}
	uses := map[string]map[string]bool{}
	ruleNames := map[string]string{}
	makers := []string{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, 0)
		if parseError != nil {
			test.Fatalf("reading %s: %v", entry.Name(), parseError)
		}
		for _, declaration := range parsed.Decls {
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
				if uses[function.Name.Name] == nil {
					uses[function.Name.Name] = map[string]bool{}
				}
				maps.Copy(uses[function.Name.Name], namesWritten(function.Body))
				if makesCapabilityHelper(function) {
					makers = append(makers, function.Name.Name)
				}
				continue
			}
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral {
				test.Fatalf("%s holds a declaration that is neither a function nor a general one", entry.Name())
			}
			for _, specification := range general.Specs {
				value, isValue := specification.(*ast.ValueSpec)
				if !isValue {
					continue
				}
				for _, name := range value.Names {
					uses[name.Name] = namesWritten(value)
					if ruleName := ruleNameWritten(value); ruleName != "" {
						ruleNames[name.Name] = ruleName
					}
				}
			}
		}
	}
	family := []string{}
	for variable, ruleName := range ruleNames {
		if slices.ContainsFunc(makers, func(maker string) bool { return reachesName(uses, variable, maker) }) {
			family = append(family, ruleName)
		}
	}
	slices.Sort(family)
	return family
}

// namesWritten are the names written in a node.
func namesWritten(node ast.Node) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(node, func(inner ast.Node) bool {
		if name, isName := inner.(*ast.Ident); isName {
			names[name.Name] = true
		}
		return true
	})
	return names
}

// ruleNameWritten is the name of the rule a variable holds, the string its literal gives `Name` beside a `Run`, and
// empty where it holds none. A rule named any other way gets a name no row has, so it fails here and isn't passed over.
func ruleNameWritten(value *ast.ValueSpec) string {
	for _, expression := range value.Values {
		literal, isLiteral := expression.(*ast.CompositeLit)
		if !isLiteral {
			continue
		}
		name, runs := "a rule whose name is no string", false
		for _, element := range literal.Elts {
			pair, isPair := element.(*ast.KeyValueExpr)
			if !isPair {
				continue
			}
			key, isName := pair.Key.(*ast.Ident)
			if !isName {
				continue
			}
			runs = runs || key.Name == "Run"
			if text, isText := pair.Value.(*ast.BasicLit); isText && key.Name == "Name" {
				unquoted, unquoteError := strconv.Unquote(text.Value)
				if unquoteError != nil {
					return text.Value
				}
				name = unquoted
			}
		}
		if runs {
			return name
		}
	}
	return ""
}

// reachesName says whether a declaration writes a name, itself or through the declarations it names.
func reachesName(uses map[string]map[string]bool, from string, name string) bool {
	seen := map[string]bool{from: true}
	for waiting := []string{from}; len(waiting) > 0; {
		written := uses[waiting[0]]
		waiting = waiting[1:]
		if written[name] {
			return true
		}
		for next := range written {
			if uses[next] != nil && !seen[next] {
				seen[next] = true
				waiting = append(waiting, next)
			}
		}
	}
	return false
}

// expectNoMemberNamed holds a finding to a message that names the capability and none of its members, and to no fix and
// no suggestion.
func expectNoMemberNamed(test *testing.T, finding rule.Diagnostic, name string) {
	test.Helper()
	description := finding.Message.Description
	if !strings.Contains(description, "`"+name+"`") {
		test.Errorf("the message %q doesn't name `%s`", description, name)
	}
	if named := regexp.MustCompile(`\b` + name + `\.\w+`).FindString(description); named != "" {
		test.Errorf("the message %q names %q, which this program's %s lacks", description, named, name)
	}
	if len(finding.Fixes) != 0 || len(finding.Suggestions) != 0 {
		test.Errorf("the finding %q writes a member this program's %s lacks: %+v", finding.Message.Id, name,
			finding)
	}
}

// TestEveryCapabilityRuleJudgesACapabilityWithNoneOfItsMembers: each rule that asks whether a program has one of
// nexus's capabilities, found from the package's source, reports every reach where the capability is exported with none
// of the members the rule knows. A rule that asks for a member before it judges goes quiet when nexus renames that
// member, and its silence reads as a clean program. A rule with no row fails.
func TestEveryCapabilityRuleJudgesACapabilityWithNoneOfItsMembers(test *testing.T) {
	test.Parallel()
	rows := capabilityRows()
	family := capabilityFamily(test)
	if rowNames := slices.Sorted(maps.Keys(rows)); !slices.Equal(family, rowNames) {
		test.Fatalf("the rules that make a %s are %q, and the rows are for %q", capabilityHelper, family, rowNames)
	}
	for ruleName, row := range rows {
		test.Run(ruleName, func(test *testing.T) {
			test.Parallel()
			row.files[row.file] = "export type InstantType = bigint & { readonly mark: true };\n" +
				"export const " + row.name + " = { renamed: (): number => 0 };\n"
			result := row.run(test, row.files)
			rule_testing.ExpectFindings(test, result, row.wantIds...)
			for _, finding := range result.Diagnostics {
				if row.name == instantCapabilityName {
					// The instant rules word their messages through judgments of their own, whose tests hold them.
					continue
				}
				expectNoMemberNamed(test, finding, row.name)
			}
		})
	}
}

// TestACapabilityRuleWithOneMemberMissingLosesOnlyThatFix: where a capability lacks one member, every reach is still
// reported, the ones other members answer keep the fix they had, and only the reach that member answers names none.
func TestACapabilityRuleWithOneMemberMissingLosesOnlyThatFix(test *testing.T) {
	test.Parallel()
	log := func(levels ...string) string {
		members := ""
		for _, level := range levels {
			members += "    " + level + ": (...values: unknown[]): void => void values,\n"
		}
		return "export const Log = {\n" + members + "};\n"
	}
	// The members of EnvironmentVariables, each answering what the reach it stands in for has.
	get := "get: (name: string): string | undefined => name"
	all := "all: (): Record<string, string | undefined> => ({})"
	set := "set: (name: string, value: string | undefined): void => void [name, value]"
	for _, missingCase := range []struct {
		name       string
		rule       string
		capability string
		// unnamed are the findings that name no member, by their place among the row's.
		unnamed []int
	}{
		{"a Random with no uuid", "nexus/correctness-require-random",
			"export const Random = {\n    fraction: (): number => 0,\n    bytes: (): number => 0,\n" +
				"    fillBytes: (): number => 0,\n    fillWords: (): number => 0,\n};\n", []int{1}},
		{"a Random with no fillWords", "nexus/correctness-require-random",
			"export const Random = {\n    fraction: (): number => 0,\n    uuid: (): string => '',\n" +
				"    bytes: (): number => 0,\n    fillBytes: (): number => 0,\n};\n", []int{2}},
		{"a Process with no changeWorkingDirectory", "nexus/correctness-require-working-directory",
			"export const Process = { workingDirectory: (): string => '/' };\n", []int{1}},
		{"a Process with no workingDirectory", "nexus/correctness-require-working-directory",
			"export const Process = { changeWorkingDirectory: (to: string): void => void to };\n", []int{0}},
		{"a Process with no end", "nexus/correctness-require-process-end",
			"export const Process = { exitWithError: (message: string): string => message };\n", []int{0}},
		{"a Process with no exitWithError", "nexus/correctness-require-process-end",
			"export const Process = { end: (exitCode: number): number => exitCode };\n", []int{0}},
		{"an EnvironmentVariables with no get", "nexus/correctness-require-environment-variable",
			"export const EnvironmentVariables = { " + all + ", " + set + " };\n", []int{0, 4, 5}},
		{"an EnvironmentVariables with no all", "nexus/correctness-require-environment-variable",
			"export const EnvironmentVariables = { " + get + ", " + set + " };\n", []int{3}},
		{"an EnvironmentVariables with no set", "nexus/correctness-require-environment-variable",
			"export const EnvironmentVariables = { " + get + ", " + all + " };\n", []int{1, 2, 6}},
		{"a Log with no information", "nexus/correctness-require-standard-streams",
			log("error", "warning", "debug"), []int{0, 3}},
		{"a Log with no error", "nexus/correctness-require-standard-streams",
			log("information", "warning", "debug"), []int{1}},
		{"a Log with no warning", "nexus/correctness-require-standard-streams",
			log("information", "error", "debug"), []int{2}},
		{"a Log with no debug", "nexus/correctness-require-standard-streams",
			log("information", "error", "warning"), []int{4}},
		{"a Clock with no schedule", "nexus/correctness-require-clock",
			strings.Replace(clockCapabilityFixture, "export const Clock: ClockCapabilityInterface",
				"export const Clock: Omit<ClockCapabilityInterface, 'schedule'>", 1), []int{3}},
		{"a Clock with no scheduleRepeating", "nexus/correctness-require-clock",
			strings.Replace(clockCapabilityFixture, "export const Clock: ClockCapabilityInterface",
				"export const Clock: Omit<ClockCapabilityInterface, 'scheduleRepeating'>", 1), []int{4}},
	} {
		test.Run(missingCase.name, func(test *testing.T) {
			test.Parallel()
			row := capabilityRows()[missingCase.rule]
			whole := row.run(test, row.files)
			rule_testing.ExpectFindings(test, whole, row.wantIds...)
			row.files[row.file] = missingCase.capability
			result := row.run(test, row.files)
			rule_testing.ExpectFindings(test, result, row.wantIds...)
			for index, finding := range result.Diagnostics {
				if slices.Contains(missingCase.unnamed, index) {
					expectNoMemberNamed(test, finding, row.name)
					continue
				}
				before := whole.Diagnostics[index]
				if finding.Message.Description != before.Message.Description ||
					len(finding.Fixes) != len(before.Fixes) ||
					len(finding.Suggestions) != len(before.Suggestions) {
					test.Errorf("finding %d changed for a member it doesn't name:\n%+v\nwas:\n%+v", index, finding,
						before)
				}
			}
		})
	}
}
