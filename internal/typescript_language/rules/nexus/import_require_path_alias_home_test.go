package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// nativeJsonAliasOptions derives the aliases from the fixture's `paths`, strict under strictRoots.
func nativeJsonAliasOptions(strictRoots ...string) func(directory string) ImportRequirePathAliasOptions {
	return func(directory string) ImportRequirePathAliasOptions {
		return ImportRequirePathAliasOptions{
			RepositoryRoot: directory, AliasesFromTsconfigPaths: true, StrictRoots: strictRoots,
		}
	}
}

// Raw JSON's home may be imported by a path of any depth from a file that loads nothing through an alias, since our
// loader may not be there to find the alias the rule would write. In every other file, and for every other file it
// imports, the rule asks what it always has.
func TestImportRequirePathAliasLetsAnEarlyFileReachRawJsonsHome(test *testing.T) {
	test.Parallel()
	home := "import { NativeJson } from '../../serialization/NativeJson';\nexport const read = NativeJson.parse;\n"
	for _, homeCase := range []struct {
		name    string
		subject string
		source  string
		strict  string
		// missing is a file the program leaves out.
		missing string
		want    []string
	}{
		{name: "two levels up", subject: nativeJsonEarlyFile, source: home},
		{name: "two levels up, with its extension", subject: nativeJsonEarlyFile,
			source: "import '../../serialization/NativeJson.ts';\n"},
		{name: "two levels up, as the file it compiles to", subject: nativeJsonEarlyFile,
			source: "import '../../serialization/NativeJson.js';\n"},
		{name: "a JSON file of its name", subject: nativeJsonEarlyFile,
			source: "import '../../serialization/NativeJson.json';\n", want: []string{"useAlias"}},
		{name: "four levels up", subject: "libraries/nexus/source/a/b/c/d/Early.ts",
			source: "import '../../../../serialization/NativeJson';\n"},
		{name: "an import() of it", subject: nativeJsonEarlyFile,
			source: "export const later = () => import('../../serialization/NativeJson');\n"},
		{name: "in a strict root", subject: nativeJsonEarlyFile, source: home, strict: "libraries/nexus"},
		{name: "beside a type import through an alias", subject: nativeJsonEarlyFile,
			source: "import type { ClockType } from '@nexus/source/time/Clock';\nexport type At = ClockType;\n" + home},
		{name: "beside an import() through an alias", subject: nativeJsonEarlyFile,
			source: "export const later = () => import('@nexus/source/time/Clock');\n" + home},
		{name: "beside an import through an alias", subject: nativeJsonEarlyFile,
			source: "import '@nexus/source/time/Clock';\n" + home, want: []string{"useAlias"}},
		{name: "beside an import of a type without the word type", subject: nativeJsonEarlyFile,
			source: "import { ClockType } from '@nexus/source/time/Clock';\nexport type At = ClockType;\n" + home,
			want:   []string{"useAlias"}},
		{name: "beside a re-export through an alias", subject: nativeJsonEarlyFile,
			source: "export * from '@nexus/source/time/Clock';\n" + home, want: []string{"useAlias"}},
		{name: "beside an alias, in a strict root", subject: nativeJsonEarlyFile, strict: "libraries/nexus",
			source: "import '@nexus/source/time/Clock';\n" + home, want: []string{"useAliasInStrictRoot"}},
		{name: "another deep import in an early file", subject: nativeJsonEarlyFile,
			source: home + "import '../../time/Clock';\n", want: []string{"useAlias"}},
		{name: "another path in a strict root", subject: nativeJsonEarlyFile, strict: "libraries/nexus",
			source: home + "import '../Loader';\n", want: []string{"useAliasInStrictRoot"}},
		{name: "another nexus file of its name", subject: nativeJsonEarlyFile,
			source: "import '../../time/NativeJson';\n", want: []string{"useAlias"}},
		{name: "a home the program doesn't have", subject: nativeJsonEarlyFile, source: home, missing: nativeJsonFile,
			want: []string{"useAlias"}},
	} {
		test.Run(homeCase.name, func(test *testing.T) {
			test.Parallel()
			files := nativeJsonFiles(map[string]string{
				homeCase.subject: homeCase.source,
				"libraries/nexus/source/time/NativeJson.ts": "export const NativeJson = 1;\n",
			})
			delete(files, homeCase.missing)
			var strictRoots []string
			if homeCase.strict != "" {
				strictRoots = append(strictRoots, homeCase.strict)
			}
			result := rule_testing.RunTypedFilesWithOptionsFor(test, ImportRequirePathAlias, files, homeCase.subject,
				nativeJsonAliasOptions(strictRoots...))
			rule_testing.ExpectFindings(test, result, homeCase.want...)
		})
	}
}

// Beside an import through an alias, the fix writes the home's own alias, which nexus/correctness-no-raw-json then
// judges.
func TestImportRequirePathAliasRewritesTheHomeBesideAnAlias(test *testing.T) {
	test.Parallel()
	source := "import '@nexus/source/time/Clock';\nimport '../../serialization/NativeJson';\n"
	result := rule_testing.RunTypedFilesWithOptionsFor(test, ImportRequirePathAlias,
		nativeJsonFiles(map[string]string{nativeJsonEarlyFile: source}), nativeJsonEarlyFile, nativeJsonAliasOptions())
	rule_testing.ExpectFixedSource(test, result,
		"import '@nexus/source/time/Clock';\nimport '@nexus/source/serialization/NativeJson';\n")
}

// Where no fix may write the alias, since it doesn't lead to the home, a file that imports through another alias is
// reported with no fix, and one that may run before the loader isn't reported at all.
func TestImportRequirePathAliasJudgesTheHomeWhereItsAliasLeadsElsewhere(test *testing.T) {
	test.Parallel()
	home := "import { NativeJson } from '../../serialization/NativeJson';\nexport const read = NativeJson.parse;\n"
	for _, row := range []struct {
		name    string
		written []PathAlias
		others  map[string]string
		reach   pathAliasReach
	}{
		{"a written alias no tsconfig has", []PathAlias{{Directory: "libraries/nexus", Alias: "@written"}}, nil,
			pathAliasElsewhere},
		{"a module declared by the alias's name", nil, map[string]string{
			"names.d.ts": "declare module '@nexus/source/serialization/NativeJson' {\n" +
				"    export const NativeJson: 1;\n}\n"}, pathAliasDeclared},
	} {
		judge := func(test *testing.T, source string) rule_testing.Result {
			files := nativeJsonFiles(row.others)
			files[nativeJsonEarlyFile] = source
			return rule_testing.RunTypedFilesWithOptionsFor(test, ImportRequirePathAlias, files, nativeJsonEarlyFile,
				func(directory string) ImportRequirePathAliasOptions {
					return ImportRequirePathAliasOptions{
						RepositoryRoot: directory, Aliases: row.written, AliasesFromTsconfigPaths: row.written == nil,
					}
				})
		}
		test.Run(row.name+", beside an alias", func(test *testing.T) {
			test.Parallel()
			expectPathAliasReach(test, judge(test, "import '@nexus/source/time/Clock';\n"+home), "useAlias", row.reach)
		})
		test.Run(row.name+", in an early file", func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, judge(test, home))
		})
	}
}
