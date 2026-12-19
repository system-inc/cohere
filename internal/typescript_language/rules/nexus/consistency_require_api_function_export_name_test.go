package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// apiFunctionExportNameSubject is the file each case judges, a module of the product's API functions.
const apiFunctionExportNameSubject = "source/posts/PostApi.ts"

// Where the fixture's `paths` map Nexus's API function modules, and where a look-alike of the product's own sits.
const (
	apiFunctionExportNameBaseFile       = "libraries/nexus/source/api/ApiFunction.ts"
	apiFunctionExportNameReadFile       = "libraries/nexus/source/api/ApiReadFunction.ts"
	apiFunctionExportNameWriteFile      = "libraries/nexus/source/api/ApiWriteFunction.ts"
	apiFunctionExportNameReadStreamFile = "libraries/nexus/source/api/ApiReadStreamFunction.ts"
	apiFunctionExportNameLookAlikeFile  = "source/framework/ApiFunction.ts"
)

// apiFunctionExportNameTsconfig is a project that reaches Nexus by its alias, as every Structure project does.
const apiFunctionExportNameTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// apiFunctionExportNameBase stands in for Nexus's ApiFunction module: the base class every API function is, holding
// its declaration.
const apiFunctionExportNameBase = `
export interface ApiFunctionDeclarationInterface {
    readonly identifier: string;
    readonly description: string;
}
export class ApiFunction<Declaration extends ApiFunctionDeclarationInterface = ApiFunctionDeclarationInterface> {
    readonly declaration: Declaration;
    constructor(declaration: Declaration) {
        this.declaration = declaration;
    }
}
`

// apiFunctionExportNameSubclassBody is a Nexus module declaring one subclass of a base another module exports: its
// imports, then the class.
func apiFunctionExportNameSubclassBody(class string, base string, baseModule string) string {
	imports := "import type { ApiFunctionDeclarationInterface } from '@nexus/source/api/ApiFunction';\n" +
		"import { " + base + " } from '" + baseModule + "';\n"
	return imports + "export class " + class + "<\n" +
		"    Declaration extends ApiFunctionDeclarationInterface = ApiFunctionDeclarationInterface,\n" +
		"> extends " + base + "<Declaration> {}\n"
}

// apiFunctionExportNameLookAlike is a module of the product's own declaring classes named as Nexus's, which are no
// API functions.
const apiFunctionExportNameLookAlike = `
export class ApiFunction {
    readonly identifier: string;
    constructor(declaration: { readonly identifier: string; readonly description: string }) {
        this.identifier = declaration.identifier;
    }
}
export class ApiReadFunction extends ApiFunction {}
`

// apiFunctionExportNameImports brings in every class the cases construct.
const apiFunctionExportNameImports = "import { ApiFunction } from '@nexus/source/api/ApiFunction';\n" +
	"import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';\n" +
	"import { ApiWriteFunction } from '@nexus/source/api/ApiWriteFunction';\n" +
	"import { ApiReadStreamFunction } from '@nexus/source/api/ApiReadStreamFunction';\n\n"

// apiFunctionExportNameUses keeps every import used, so the fixture's program reads as a project's would.
const apiFunctionExportNameUses = "\nexport type UsedType = [typeof ApiFunction, typeof ApiReadFunction, " +
	"typeof ApiWriteFunction, typeof ApiReadStreamFunction];\n"

// apiFunctionExportNameFiles is the fixture's program with source, below the imports and above the uses, as the
// subject.
func apiFunctionExportNameFiles(source string) map[string]string {
	return map[string]string{
		"tsconfig.json":               apiFunctionExportNameTsconfig,
		apiFunctionExportNameBaseFile: apiFunctionExportNameBase,
		apiFunctionExportNameReadFile: apiFunctionExportNameSubclassBody(
			"ApiReadFunction", "ApiFunction", "@nexus/source/api/ApiFunction",
		),
		apiFunctionExportNameWriteFile: apiFunctionExportNameSubclassBody(
			"ApiWriteFunction", "ApiFunction", "@nexus/source/api/ApiFunction",
		),
		apiFunctionExportNameReadStreamFile: apiFunctionExportNameSubclassBody(
			"ApiReadStreamFunction", "ApiReadFunction", "@nexus/source/api/ApiReadFunction",
		),
		apiFunctionExportNameLookAlikeFile: apiFunctionExportNameLookAlike,
		apiFunctionExportNameSubject:       apiFunctionExportNameImports + source + apiFunctionExportNameUses,
	}
}

// apiFunctionExportNameDeclaration is a declaration's object literal with an identifier.
func apiFunctionExportNameDeclaration(identifier string) string {
	return "{ identifier: '" + identifier + "', description: 'Answers a request.' }"
}

// expectApiFunctionExportNameProgramTypeChecks fails a case whose program has a type error, since a construction the
// checker can't resolve names no class, which the rule leaves alone, so a quiet case would pass for the wrong reason.
func expectApiFunctionExportNameProgramTypeChecks(test *testing.T, files map[string]string) {
	test.Helper()
	expectFixedProgramTypeChecks(test, files, apiFunctionExportNameSubject, files[apiFunctionExportNameSubject])
}

// apiFunctionExportNameCase is one construction, with the name reported and the name the message expects, both
// empty where it is quiet.
type apiFunctionExportNameCase struct {
	name     string
	source   string
	reported string
	expected string
}

// apiFunctionExportNameFiringCases are exports misnamed each way, through each way a class can be named.
func apiFunctionExportNameFiringCases() []apiFunctionExportNameCase {
	return []apiFunctionExportNameCase{
		{"a wrong prefix",
			"export const GetPostApiReadFunction = new ApiReadFunction(" +
				apiFunctionExportNameDeclaration("Post") + ");\n",
			"GetPostApiReadFunction", "PostApiReadFunction"},
		{"a wrong suffix, a Write's name on a Read",
			"export const PostApiWriteFunction = new ApiReadFunction(" +
				apiFunctionExportNameDeclaration("Post") + ");\n",
			"PostApiWriteFunction", "PostApiReadFunction"},
		{"the identifier alone",
			"export const Post = new ApiReadFunction(" + apiFunctionExportNameDeclaration("Post") + ");\n",
			"Post", "PostApiReadFunction"},
		{"a subclass two levels down named for its base",
			"export const WatchApiReadFunction = new ApiReadStreamFunction(" +
				apiFunctionExportNameDeclaration("Watch") + ");\n",
			"WatchApiReadFunction", "WatchApiReadStreamFunction"},
		{"the base class itself, misnamed",
			"export const PingFunction = new ApiFunction(" + apiFunctionExportNameDeclaration("Ping") + ");\n",
			"PingFunction", "PingApiFunction"},
		{"a class of the product's own extending a Nexus subclass",
			"export class AuditedApiWriteFunction extends ApiWriteFunction {}\n" +
				"export const SaveApiWriteFunction = new AuditedApiWriteFunction(" +
				apiFunctionExportNameDeclaration("Save") + ");\n",
			"SaveApiWriteFunction", "SaveAuditedApiWriteFunction"},
		{"a class imported under another name, named for that name",
			"import { ApiReadFunction as Read } from '@nexus/source/api/ApiReadFunction';\n" +
				"export const PostRead = new Read(" + apiFunctionExportNameDeclaration("Post") + ");\n",
			"PostRead", "PostApiReadFunction"},
		{"a class through a namespace import",
			"import * as Reads from '@nexus/source/api/ApiReadFunction';\n" +
				"export const PostReads = new Reads.ApiReadFunction(" +
				apiFunctionExportNameDeclaration("Post") + ");\n",
			"PostReads", "PostApiReadFunction"},
		{"an identifier in a template with no substitution",
			"export const Post = new ApiReadFunction({ identifier: `Post`, description: 'Reads one.' });\n",
			"Post", "PostApiReadFunction"},
		{"an identifier under a quoted key",
			"export const Post = new ApiReadFunction({ 'identifier': 'Post', description: 'Reads one.' });\n",
			"Post", "PostApiReadFunction"},
		{"an identifier after a spread, which it overrides",
			"const shared = { description: 'Reads one.' };\n" +
				"export const Post = new ApiReadFunction({ ...shared, identifier: 'Post' });\n",
			"Post", "PostApiReadFunction"},
	}
}

// TestConsistencyRequireApiFunctionExportNameReportsAMisnamedExport is the positive baseline: each misnamed export is
// reported once, on its name, with the name it is expected to have.
func TestConsistencyRequireApiFunctionExportNameReportsAMisnamedExport(test *testing.T) {
	test.Parallel()
	for _, firingCase := range apiFunctionExportNameFiringCases() {
		test.Run(firingCase.name, func(test *testing.T) {
			test.Parallel()
			files := apiFunctionExportNameFiles(firingCase.source)
			expectApiFunctionExportNameProgramTypeChecks(test, files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiFunctionExportName, files,
				apiFunctionExportNameSubject)
			rule_testing.ExpectFindings(test, result, apiFunctionExportNameId)
			diagnostic := result.Diagnostics[0]
			reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
			if text.TrimWhitespace(reported) != firingCase.reported {
				test.Fatalf("the finding covers %q, want %q", reported, firingCase.reported)
			}
			if !strings.Contains(diagnostic.Message.Description, "exported as `"+firingCase.expected+"`") {
				test.Fatalf("the message %q doesn't expect %s", diagnostic.Message.Description, firingCase.expected)
			}
		})
	}
}

// apiFunctionExportNameQuietCases are each export named as the rule wants, the pair of the firing cases, and each
// construction the rule can't read or never judges, misnamed, so only its reading keeps it quiet.
func apiFunctionExportNameQuietCases() []apiFunctionExportNameCase {
	return []apiFunctionExportNameCase{
		{name: "a Read named for its identifier and class",
			source: "export const PostApiReadFunction = new ApiReadFunction(" +
				apiFunctionExportNameDeclaration("Post") + ");\n"},
		{name: "a Write named for its identifier and class",
			source: "export const SavePostApiWriteFunction = new ApiWriteFunction(" +
				apiFunctionExportNameDeclaration("SavePost") + ");\n"},
		{name: "a subclass two levels down named for itself",
			source: "export const WatchApiReadStreamFunction = new ApiReadStreamFunction(" +
				apiFunctionExportNameDeclaration("Watch") + ");\n"},
		{name: "the base class itself, named for it",
			source: "export const PingApiFunction = new ApiFunction(" +
				apiFunctionExportNameDeclaration("Ping") + ");\n"},
		{name: "a class of the product's own named for itself",
			source: "export class AuditedApiWriteFunction extends ApiWriteFunction {}\n" +
				"export const SaveAuditedApiWriteFunction = new AuditedApiWriteFunction(" +
				apiFunctionExportNameDeclaration("Save") + ");\n"},
		{name: "a class imported under another name, named for its own",
			source: "import { ApiReadFunction as Read } from '@nexus/source/api/ApiReadFunction';\n" +
				"export const PostApiReadFunction = new Read(" + apiFunctionExportNameDeclaration("Post") + ");\n"},
		{name: "an identifier held by a constant",
			source: "const postIdentifier = 'Post';\n" +
				"export const Wrong = new ApiReadFunction({ identifier: postIdentifier, description: 'Reads.' });\n"},
		{name: "an identifier in a template with a substitution",
			source: "const kind = 'Post';\n" +
				"export const Wrong = new ApiReadFunction({ identifier: `${kind}`, description: 'Reads.' });\n"},
		{name: "an identifier written as shorthand",
			source: "const identifier = 'Post';\n" +
				"export const Wrong = new ApiReadFunction({ identifier, description: 'Reads.' });\n"},
		{name: "a spread after the identifier, which may carry another",
			source: "const shared: { readonly identifier?: string; readonly description: string } = " +
				"{ description: 'Reads.' };\n" +
				"export const Wrong = new ApiReadFunction({ identifier: 'Post', ...shared });\n"},
		{name: "a declaration that is no object literal",
			source: "const declaration = " + apiFunctionExportNameDeclaration("Post") + ";\n" +
				"export const Wrong = new ApiReadFunction(declaration);\n"},
		{name: "a file's own construction, misnamed",
			source: "const wrongName = new ApiReadFunction(" + apiFunctionExportNameDeclaration("Post") + ");\n" +
				"export const UsedFunctions = [wrongName];\n"},
		{name: "a construction behind a cast",
			source: "export const Wrong = new ApiReadFunction(" + apiFunctionExportNameDeclaration("Post") +
				") as ApiFunction;\n"},
		{name: "a class of the same name from another module",
			source: "import { ApiReadFunction as OtherRead, ApiFunction as OtherFunction } " +
				"from '../framework/ApiFunction';\n" +
				"export const Wrong = new OtherRead(" + apiFunctionExportNameDeclaration("Post") + ");\n" +
				"export const AlsoWrong = new OtherFunction(" + apiFunctionExportNameDeclaration("Post") + ");\n"},
		{name: "a class that extends nothing of Nexus's",
			source: "class Ledger {\n    constructor(readonly declaration: { identifier: string }) {}\n}\n" +
				"export const Wrong = new Ledger({ identifier: 'Post' });\n"},
	}
}

// TestConsistencyRequireApiFunctionExportNameStaysQuiet: each well-named export passes, and each construction the
// rule can't read or never judges is left alone.
func TestConsistencyRequireApiFunctionExportNameStaysQuiet(test *testing.T) {
	test.Parallel()
	for _, quietCase := range apiFunctionExportNameQuietCases() {
		test.Run(quietCase.name, func(test *testing.T) {
			test.Parallel()
			files := apiFunctionExportNameFiles(quietCase.source)
			expectApiFunctionExportNameProgramTypeChecks(test, files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiFunctionExportName, files,
				apiFunctionExportNameSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestConsistencyRequireApiFunctionExportNameJudgesEachDeclarationOfAStatement: a statement declaring a well-named
// function and two misnamed ones reports the two, in order.
func TestConsistencyRequireApiFunctionExportNameJudgesEachDeclarationOfAStatement(test *testing.T) {
	test.Parallel()
	source := "export const PostApiReadFunction = new ApiReadFunction(" + apiFunctionExportNameDeclaration("Post") +
		"),\n    Save = new ApiWriteFunction(" + apiFunctionExportNameDeclaration("Save") +
		"),\n    Watch = new ApiReadStreamFunction(" + apiFunctionExportNameDeclaration("Watch") + ");\n"
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiFunctionExportName,
		apiFunctionExportNameFiles(source), apiFunctionExportNameSubject)
	rule_testing.ExpectFindings(test, result, apiFunctionExportNameId, apiFunctionExportNameId)
}

// apiFunctionExportNameMisnamed is a misnamed export of each class, for the cases that read whether the program has
// Nexus's ApiFunction at all.
const apiFunctionExportNameMisnamed = "export const PostRead = new ApiReadFunction({ identifier: 'Post', " +
	"description: 'Reads.' });\n" +
	"export const PingBase = new ApiFunction({ identifier: 'Ping', description: 'Pings.' });\n"

// TestConsistencyRequireApiFunctionExportNameReadsOnlyWhereNexusExportsTheClass: a program whose `paths` map
// `@nexus/source/api/ApiFunction` to a file exporting a class named ApiFunction is judged, and one without it reads
// nothing, the same classes declared at another library's alias or exported under another name included.
func TestConsistencyRequireApiFunctionExportNameReadsOnlyWhereNexusExportsTheClass(test *testing.T) {
	test.Parallel()
	moved := func(files map[string]string, from string, to string) {
		for name, contents := range files {
			files[name] = strings.ReplaceAll(strings.ReplaceAll(contents, "@nexus/", "@kernel/"), "nexus/*", "kernel/*")
		}
		for name, contents := range files {
			if strings.HasPrefix(name, from) {
				files[to+strings.TrimPrefix(name, from)] = contents
				delete(files, name)
			}
		}
	}
	cases := []struct {
		name  string
		edit  func(files map[string]string)
		count int
	}{
		{"the Nexus module exports the class", func(map[string]string) {
			// Leaves the program as written: the case every other edit changes one thing of.
		}, 2},
		{"the classes sit at another library's alias", func(files map[string]string) {
			moved(files, "libraries/nexus/", "libraries/kernel/")
		}, 0},
		{"the Nexus module exports the class under another name", func(files map[string]string) {
			files[apiFunctionExportNameBaseFile] = strings.Replace(apiFunctionExportNameBase,
				"export class ApiFunction<", "class ApiFunction<", 1) +
				"export { ApiFunction as ApiFunctionBase };\n"
			for _, name := range []string{apiFunctionExportNameReadFile, apiFunctionExportNameWriteFile,
				apiFunctionExportNameSubject} {
				files[name] = strings.Replace(files[name], "import { ApiFunction }",
					"import { ApiFunctionBase as ApiFunction }", 1)
			}
		}, 0},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := apiFunctionExportNameFiles(apiFunctionExportNameMisnamed)
			programCase.edit(files)
			expectApiFunctionExportNameProgramTypeChecks(test, files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiFunctionExportName, files,
				apiFunctionExportNameSubject)
			if programCase.count == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			want := make([]string, programCase.count)
			for index := range want {
				want[index] = apiFunctionExportNameId
			}
			rule_testing.ExpectFindings(test, result, want...)
		})
	}
}

// TestConsistencyRequireApiFunctionExportNameNeedsTheChecker: with no checker the rule registers nothing, rather than
// reading a nil one.
func TestConsistencyRequireApiFunctionExportNameNeedsTheChecker(test *testing.T) {
	test.Parallel()
	if !ConsistencyRequireApiFunctionExportName.NeedsTypeChecker {
		test.Fatal("the rule reads the checker and must declare it")
	}
	result := rule_testing.Run(test, ConsistencyRequireApiFunctionExportName, apiFunctionExportNameSubject,
		"class ApiFunction {\n    constructor(readonly declaration: { identifier: string }) {}\n}\n"+
			"export const Wrong = new ApiFunction({ identifier: 'Post' });\n")
	// Asserted by hand rather than recorded, since a value the rule refuses under the checker is no clean example
	// for its documentation to show.
	if len(result.Diagnostics) != 0 {
		test.Fatalf("with no checker the rule reported %v", result.MessageIds())
	}
}

// apiFunctionExportNameFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs
// the rule's own ProgramFingerprint with the view the walk hands it.
func apiFunctionExportNameFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ConsistencyRequireApiFunctionExportName
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ConsistencyRequireApiFunctionExportName.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, apiFunctionExportNameSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// A change to what Nexus's ApiFunction module exports turns a file the rule passed into one it reports, with the file's
// own bytes unchanged, so the module's file is the cache's input: the fingerprint moves with it, and holds across an
// edit that can't change what the rule reads of the program. A subclass module the file imports is in its import
// closure, which the findings cache keys on already.
func TestConsistencyRequireApiFunctionExportNameFingerprintsTheModuleItReads(test *testing.T) {
	test.Parallel()
	source := "export const Post = new ApiReadFunction(" + apiFunctionExportNameDeclaration("Post") + ");\n"
	plain := apiFunctionExportNameFingerprintOf(test, apiFunctionExportNameFiles(source))
	edited := func(name string, contents string) map[string]string {
		files := apiFunctionExportNameFiles(source)
		files[name] = contents
		return files
	}
	moved := edited(apiFunctionExportNameBaseFile, apiFunctionExportNameBase+"\nexport const kept = 1;\n")
	if apiFunctionExportNameFingerprintOf(test, moved) == plain {
		test.Error("an edit to the ApiFunction module left the fingerprint unchanged, so a file's verdict would replay")
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject": edited(apiFunctionExportNameSubject,
			apiFunctionExportNameImports+source+apiFunctionExportNameUses+"\n"),
		"a module the rule never reads": edited("source/world/World.ts", "export const world = 1;\n"),
		"the ApiReadFunction module": edited(apiFunctionExportNameReadFile,
			apiFunctionExportNameSubclassBody("ApiReadFunction", "ApiFunction", "@nexus/source/api/ApiFunction")+"\n"),
	} {
		if apiFunctionExportNameFingerprintOf(test, files) != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}
