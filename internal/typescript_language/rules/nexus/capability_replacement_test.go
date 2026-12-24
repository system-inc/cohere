package nexus

import (
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// capabilityReplacementCase is one reach a capability rule rewrites, in a program whose capability answers it with a
// type of the case's own.
type capabilityReplacementCase struct {
	name       string
	rule       string
	source     string
	capability string
	// globals is the text of the project's Node globals, empty for the ones the rule's row has.
	globals string
	// before and after are the types the suggestion names, both empty where the rewrite is a fix.
	before string
	after  string
}

// environmentVariablesAnswering is nexus's EnvironmentVariables, whose `all` answers a type written out.
func environmentVariablesAnswering(all string) string {
	return "export declare const EnvironmentVariables: {\n" +
		"    readonly get: (name: string) => string | undefined;\n    readonly all: () => " + all + ";\n" +
		"    readonly set: (name: string, value: string | undefined) => void;\n};\n"
}

// capabilityReplacementCases are, for each rule with a rewrite beside the clock's, whose own test holds it, one the
// checker proves and ones it doesn't.
func capabilityReplacementCases() []capabilityReplacementCase {
	random := "nexus/correctness-require-random"
	directory := "nexus/correctness-require-working-directory"
	streams := "nexus/correctness-require-standard-streams"
	variables := "nexus/correctness-require-environment-variable"
	uuid := "`${string}-${string}-${string}-${string}-${string}`"
	whole := "export const variables = process.env;\n"
	outsideNext := environmentVariableNodeGlobalsOutsideNext
	return []capabilityReplacementCase{
		{name: "a UUID's own type becoming a string", rule: random,
			source:     "export const identifier = crypto.randomUUID();\n",
			capability: "export declare const Random: { uuid(): string };\n", before: uuid, after: "string"},
		{name: "a fraction for a fraction", rule: random, source: "export const drawn = Math.random();\n",
			capability: "export declare const Random: { fraction(): number };\n"},
		{name: "a fraction typed any", rule: random, source: "export const drawn = Math.random();\n",
			capability: "export declare const Random: { fraction(): any };\n", before: "number", after: "any"},
		{name: "a directory that may be missing", rule: directory, source: "export const root = process.cwd();\n",
			capability: "export declare const Process: { workingDirectory(): string | undefined };\n",
			before:     "string", after: "string | undefined"},
		{name: "a move for a move", rule: directory, source: "process.chdir('/');\nexport {};\n",
			capability: "export declare const Process: { changeWorkingDirectory(to: string): void };\n"},
		{name: "a move that has to be waited for", rule: directory, source: "process.chdir('/');\nexport {};\n",
			capability: "export declare const Process: { changeWorkingDirectory(to: string): Promise<void> };\n",
			before:     "void", after: "Promise<void>"},
		{name: "a line for a line", rule: streams, source: "console.log('ready');\nexport {};\n",
			capability: "export declare const Log: { information(...values: unknown[]): void };\n"},
		{name: "a line that has to be waited for", rule: streams, source: "console.log('ready');\nexport {};\n",
			capability: "export declare const Log: { information(...values: unknown[]): Promise<void> };\n",
			before:     "void", after: "Promise<void>"},
		{name: "a variable for a variable", rule: variables, source: "export const home = process.env.HOME;\n",
			capability: environmentVariablesAnswering("Readonly<Record<string, string | undefined>>")},
		{name: "an assignment as a statement, whose value nothing reads", rule: variables,
			source:     "process.env.MODE = 'quiet';\nexport {};\n",
			capability: environmentVariablesAnswering("Readonly<Record<string, string | undefined>>")},
		{name: "every variable outside Next", rule: variables, source: whole, globals: outsideNext,
			capability: environmentVariablesAnswering("Readonly<Record<string, string | undefined>>")},
		{name: "every variable in Next, whose NODE_ENV is always set", rule: variables, source: whole,
			capability: environmentVariablesAnswering("Readonly<Record<string, string | undefined>>"),
			before:     "NODE_ENV", after: "Readonly<Record<string, string | undefined>>"},
		{name: "every variable, each typed any", rule: variables, source: whole, globals: outsideNext,
			capability: environmentVariablesAnswering("{ readonly [name: string]: any }"),
			before:     "{ [key: string]: string | undefined; }", after: "{ readonly [key: string]: any; }"},
	}
}

// TestACapabilityRewriteIsAFixOnlyWhereTheTypeStays: each rule's rewrite is a fix where the member it calls answers the
// type the reach had, and a suggestion that quotes the code its last edit writes and names both types where it
// doesn't, `any` held inside the type among them,
// and then the fix pass leaves the file alone. A call written as a statement is judged by its type too, since one that
// answers a promise would no longer be waited for, while an assignment's value has no counterpart to compare.
func TestACapabilityRewriteIsAFixOnlyWhereTheTypeStays(test *testing.T) {
	test.Parallel()
	for _, replacementCase := range capabilityReplacementCases() {
		test.Run(replacementCase.name, func(test *testing.T) {
			test.Parallel()
			row := capabilityRows()[replacementCase.rule]
			files := maps.Clone(row.files)
			files[row.subject] = replacementCase.source
			files[row.file] = replacementCase.capability
			if replacementCase.globals != "" {
				files["types/node-globals.d.ts"] = replacementCase.globals
			}
			result := row.run(test, files)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("want one finding, got %+v", result.Diagnostics)
			}
			finding := result.Diagnostics[0]
			if replacementCase.after == "" {
				if len(finding.Fixes) != 1 || len(finding.Suggestions) != 0 {
					test.Fatalf("want a fix alone, got %+v", finding)
				}
				return
			}
			if len(finding.Fixes) != 0 || len(finding.Suggestions) != 1 {
				test.Fatalf("want a suggestion alone, got %+v", finding)
			}
			says := finding.Suggestions[0].Message
			quoted, _, _ := strings.Cut(strings.TrimPrefix(says.Description, "Write `"), "` here. ")
			if edits := finding.Suggestions[0].Fixes; edits[len(edits)-1].Text != quoted {
				test.Fatalf("the suggestion says it writes %q, and writes %q", quoted, edits[len(edits)-1].Text)
			}
			becomes, was, _ := strings.Cut(says.Description, " where it was ")
			if says.Id != "typeChange" || !strings.Contains(becomes, replacementCase.after) ||
				!strings.Contains(was, replacementCase.before) {
				test.Fatalf("the suggestion says %q, want %q becoming %q", says.Description, replacementCase.before,
					replacementCase.after)
			}
		})
	}
}

// TestCorrectnessRequireEnvironmentVariableSuggestsAReadTypeScriptNarrowed: a read after an assignment has the assigned
// value's type, which a call's answer never has, so its rewrite is a suggestion where the assignment's is a fix.
func TestCorrectnessRequireEnvironmentVariableSuggestsAReadTypeScriptNarrowed(test *testing.T) {
	test.Parallel()
	source := "export function first(): string {\n    process.env.FIRST = 'one';\n    return process.env.FIRST;\n}\n"
	files := environmentVariableFiles(environmentVariableSubject, source)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireEnvironmentVariable, files,
		environmentVariableSubject)
	rule_testing.ExpectFindings(test, result, "setEnvironmentVariable", "environmentVariable")
	if written := result.Diagnostics[0]; len(written.Fixes) != 1 {
		test.Fatalf("want the assignment fixed, got %+v", written)
	}
	if read := result.Diagnostics[1]; len(read.Fixes) != 0 || len(read.Suggestions) != 1 {
		test.Fatalf("want the read suggested alone, got %+v", read)
	}
}
