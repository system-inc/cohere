package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const forbiddenSourceFile = "/repository/source/Thing.tsx"

func TestImportNoForbiddenSourceFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantId     string
		wantFix    string
	}{
		{
			"next navigation",
			"import { useRouter } from 'next/navigation';\n",
			"forbiddenNavigationImport",
			"'@structure/source/router/Navigation'",
		},
		{
			"next link",
			"import Link from 'next/link';\n",
			"forbiddenLinkImport",
			"'@structure/source/components/navigation/Link'",
		},
		{
			"next image",
			"import Image from 'next/image';\n",
			"forbiddenImageImport",
			"'@structure/source/components/images/Image'",
		},
		{
			"framer motion",
			"import { motion } from 'framer-motion';\n",
			"forbiddenMotionImport",
			"'motion/react'",
		},
		{
			"require",
			"const Link = require('next/link');\n",
			"forbiddenLinkImport",
			"'@structure/source/components/navigation/Link'",
		},
		{
			"dynamic import",
			"const Image = import('next/image');\n",
			"forbiddenImageImport",
			"'@structure/source/components/images/Image'",
		},
		{
			// A named import carries bindings the fix does not touch, on purpose. Rewriting only
			// the string is the part that is always right.
			"named imports keep their bindings",
			"import { motion, AnimatePresence } from 'framer-motion';\n",
			"forbiddenMotionImport",
			"'motion/react'",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ImportNoForbiddenSource, forbiddenSourceFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantId)

			// A fixable rule whose fix is never checked is half-tested: the finding proves it saw
			// the problem, the fix text proves it would repair it rather than corrupt the file.
			fixes := result.Diagnostics[0].Fixes
			if len(fixes) != 1 {
				test.Fatalf("expected exactly one fix, got %d", len(fixes))
			}
			if fixes[0].Text != testCase.wantFix {
				test.Fatalf("expected fix %q, got %q", testCase.wantFix, fixes[0].Text)
			}

			// The text alone does not pin the rewrite, because the range is half of it. A correct
			// replacement over the wrong span writes the right characters into the wrong place, and
			// every assertion above still passes. Measured elsewhere in this repository: pointing a
			// deletion at the enclosing node instead of the statement removed a whole function with
			// the fix text unchanged and the suite green.
			//
			// The expectation is derived from the case rather than written out, so a new row cannot
			// forget it and cannot disagree with itself.
			rule_testing.ExpectFixedSource(test, result,
				strings.Replace(testCase.sourceText, quotedSourceOf(testCase.sourceText), testCase.wantFix, 1))
		})
	}
}

// Each wrapper the ban points to imports the forbidden source by design. Reporting it would also have
// the fix rewrite the wrapper into an import of itself, so a wrapper is exempt and produces no finding
// and no fix. A file beside a wrapper is not the wrapper, so it still reports, and its fix points at
// the wrapper.
func TestImportNoForbiddenSourceExemptsOnlyTheSanctionedWrapper(test *testing.T) {
	test.Parallel()

	wrappers := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		{"the Image wrapper", "/repository/libraries/structure/source/components/images/Image.tsx",
			"import NextImage from 'next/image';\n"},
		{"the Link wrapper", "/repository/libraries/structure/source/components/navigation/Link.tsx",
			"import NextLink from 'next/link';\n"},
		{"the Navigation module", "/repository/libraries/structure/source/router/Navigation.ts",
			"import { usePathname } from 'next/navigation';\n"},
		{"Navigation's router hook", "/repository/libraries/structure/source/router/hooks/useRouter.ts",
			"import { useRouter as useNextRouter } from 'next/navigation';\n"},
		{"the Image wrapper, through a dynamic import", "/repository/source/components/images/Image.tsx",
			"const NextImage = import('next/image');\n"},
	}
	for _, wrapper := range wrappers {
		test.Run(wrapper.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.Run(test, ImportNoForbiddenSource, wrapper.fileName, wrapper.sourceText),
			)
		})
	}

	neighbours := []struct {
		name       string
		fileName   string
		sourceText string
		wantId     string
		wantFix    string
	}{
		{
			"a dialog beside the Image wrapper",
			"/repository/libraries/structure/source/components/images/dialogs/ImageDialog.tsx",
			"import Image from 'next/image';\n",
			"forbiddenImageImport",
			"'@structure/source/components/images/Image'",
		},
		{
			"a component beside the Link wrapper",
			"/repository/libraries/structure/source/components/navigation/NavigationMenu.tsx",
			"import Link from 'next/link';\n",
			"forbiddenLinkImport",
			"'@structure/source/components/navigation/Link'",
		},
		{"framer-motion has no wrapper to exempt", "/repository/libraries/structure/source/router/hooks/useRouter.ts",
			"import { motion } from 'framer-motion';\n", "forbiddenMotionImport", "'motion/react'"},
	}
	for _, neighbour := range neighbours {
		test.Run(neighbour.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ImportNoForbiddenSource, neighbour.fileName, neighbour.sourceText)
			rule_testing.ExpectFindings(test, result, neighbour.wantId)
			rule_testing.ExpectFixedSource(test, result,
				strings.Replace(neighbour.sourceText, quotedSourceOf(neighbour.sourceText), neighbour.wantFix, 1))
		})
	}
}

// A finding has to land on the line the author can suppress.
//
// A node's Pos() includes leading trivia, so anchoring on the enclosing declaration reports at the
// first comment above the import rather than at the import. That put real findings on line 1 of the
// Next wrapper files while the `eslint-disable-next-line` sat on line 3 covering line 4, making them
// unreachable by any suppression that could be written. A finding at the wrong location is invisible
// in a findings count and fatal to suppression, so the location is asserted rather than assumed.
func TestImportNoForbiddenSourceReportsAtTheSpecifier(test *testing.T) {
	test.Parallel()

	sourceText := "// Dependencies - Frameworks\n" +
		"// This is the only place this import is valid\n" +
		"// eslint-disable-next-line nexus/import-no-forbidden-source\n" +
		"import NextImage from 'next/image';\n"

	result := rule_testing.Run(test, ImportNoForbiddenSource, forbiddenSourceFile, sourceText)
	rule_testing.ExpectFindings(test, result, "forbiddenImageImport")

	line, _ := scanner.GetECMALineAndByteOffsetOfPosition(result.SourceFile, result.Diagnostics[0].Range.Pos())
	const importLine = 3 // zero-based, so the fourth line
	if line != importLine {
		test.Fatalf("expected the finding on the import line (%d), got line %d", importLine+1, line+1)
	}
}

func TestImportNoForbiddenSourceStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"the replacement itself", "import Link from '@structure/source/components/navigation/Link';\n"},
		{"the motion replacement", "import { motion } from 'motion/react';\n"},
		{"an unrelated next module", "import { headers } from 'next/headers';\n"},
		// A prefix match would flag these. The comparison is exact, because 'next/linkify' is a
		// different package than 'next/link' and asking a reader to rewrite it would be wrong.
		{"a longer specifier sharing a prefix", "import { thing } from 'next/link-utilities';\n"},
		{"a package whose name contains a forbidden one", "import { thing } from 'framer-motion-extras';\n"},
		{"an ordinary relative import", "import { Thing } from './Thing';\n"},
		{"a computed dynamic import", "const module = import(somePath);\n"},
		{"no imports at all", "export const Value = 1;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ImportNoForbiddenSource, forbiddenSourceFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// forbiddenFileSystemSubject is the file the file system cases judge, a module of the product.
const forbiddenFileSystemSubject = "source/settings/Settings.ts"

// forbiddenFileSystemFile is where the fixture's `paths` map `@nexus/source/file-system/File`.
const forbiddenFileSystemFile = "libraries/nexus/source/file-system/File.ts"

// forbiddenFileSystemTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const forbiddenFileSystemTsconfig = `{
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

// forbiddenFileSystemWrapper stands in for nexus's File: a failure comes back as a value.
const forbiddenFileSystemWrapper = `
export type FileReadResult = { readonly outcome: 'Read'; readonly text: string } | { readonly outcome: 'Missing' };
export const File = {
    readText(path: string): FileReadResult {
        return path === '' ? { outcome: 'Missing' } : { outcome: 'Read', text: path };
    },
};
`

// forbiddenFileSystemBaseline is a subject that imports nothing forbidden, for a case whose judged file is another.
const forbiddenFileSystemBaseline = "export const settings = 1;\n"

// forbiddenFileSystemNodeImport is a file that reaches Node's file system by its usual name.
const forbiddenFileSystemNodeImport = "import * as NodeFileSystem from 'node:fs';\n" +
	"export const exists = NodeFileSystem.existsSync;\n"

// forbiddenFileSystemFiles is the fixture's program with source as the subject, nexus's File among its files
// when withModule says so.
func forbiddenFileSystemFiles(source string, withModule bool) map[string]string {
	files := map[string]string{
		"tsconfig.json":            forbiddenFileSystemTsconfig,
		forbiddenFileSystemSubject: source,
	}
	if withModule {
		files[forbiddenFileSystemFile] = forbiddenFileSystemWrapper
	}
	return files
}

// forbiddenFileSystemImports are the ways a file reaches each name of Node's file system, in every form the
// rule reads: a static import, a require and a dynamic import.
func forbiddenFileSystemImports() map[string]string {
	sources := map[string]string{}
	for _, specifier := range []string{"node:fs", "fs", "node:fs/promises", "fs/promises"} {
		sources["static import of "+specifier] = "import * as FileSystem from '" + specifier + "';\nvoid FileSystem;\n"
		sources["require of "+specifier] = "const fileSystem = require('" + specifier + "');\nvoid fileSystem;\n"
		sources["dynamic import of "+specifier] = "export const fileSystem = import('" + specifier + "');\n"
	}
	return sources
}

// A program whose nexus has File refuses Node's file system in each of its names and forms, naming File and
// Directory, and with no fix: their API is not Node's, so a rewritten specifier would break every binding.
func TestImportNoForbiddenSourceRefusesTheFileSystemWhereNexusWrapsIt(test *testing.T) {
	test.Parallel()

	// The baseline first: a file that uses nexus's File is clean, so a finding below is the import's.
	baseline := "import { File } from '@nexus/source/file-system/File';\n" +
		"export const settings = File.readText('a');\n"
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
		test, ImportNoForbiddenSource, forbiddenFileSystemFiles(baseline, true), forbiddenFileSystemSubject,
	))

	for name, source := range forbiddenFileSystemImports() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test, ImportNoForbiddenSource, forbiddenFileSystemFiles(source, true), forbiddenFileSystemSubject,
			)
			rule_testing.ExpectFindings(test, result, "forbiddenFileSystemImport")
			finding := result.Diagnostics[0]
			if len(finding.Fixes) != 0 {
				test.Fatalf("expected no fix, since File's API is not Node's, got %d", len(finding.Fixes))
			}
			wrappers := []string{"'@nexus/source/file-system/File'", "'@nexus/source/file-system/Directory'"}
			for _, wrapper := range wrappers {
				if !strings.Contains(finding.Message.Description, wrapper) {
					test.Errorf("the message doesn't name %s: %q", wrapper, finding.Message.Description)
				}
			}
		})
	}
}

// Nexus's own file system folder wraps Node's, so a file there imports it by design and is exempt. A file
// elsewhere in nexus is not the wrapper, and still reports.
func TestImportNoForbiddenSourceExemptsNexusFileSystemFolder(test *testing.T) {
	test.Parallel()

	for name, subject := range map[string]string{
		"File itself":            forbiddenFileSystemFile,
		"Directory beside it":    "libraries/nexus/source/file-system/Directory.ts",
		"a module of its policy": "libraries/nexus/source/file-system/FileSystemPolicy.ts",
		"a test in its folder":   "libraries/nexus/source/file-system/tests/Fixture.ts",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := forbiddenFileSystemFiles(forbiddenFileSystemBaseline, true)
			files[subject] = forbiddenFileSystemNodeImport
			if subject == forbiddenFileSystemFile {
				files[subject] = forbiddenFileSystemNodeImport + forbiddenFileSystemWrapper
			}
			rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, files, subject))
		})
	}

	elsewhere := "libraries/nexus/source/processes/Process.ts"
	files := forbiddenFileSystemFiles(forbiddenFileSystemBaseline, true)
	files[elsewhere] = forbiddenFileSystemNodeImport
	rule_testing.ExpectFindings(
		test,
		rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, files, elsewhere),
		"forbiddenFileSystemImport",
	)
}

// A program without nexus's File has nothing to use instead of Node's file system, so the file system
// entries are skipped there, and the other entries still apply.
func TestImportNoForbiddenSourceJudgesTheFileSystemOnlyWhereNexusHasIt(test *testing.T) {
	test.Parallel()

	nexusPaths := `"paths": { "@nexus/*": ["./libraries/nexus/*"] }`
	withTsconfig := func(tsconfig string) func(source string) map[string]string {
		return func(source string) map[string]string {
			files := forbiddenFileSystemFiles(source, true)
			files["tsconfig.json"] = tsconfig
			return files
		}
	}
	programs := map[string]func(source string) map[string]string{
		"a program whose paths map the module to no file": func(source string) map[string]string {
			return forbiddenFileSystemFiles(source, false)
		},
		"a program whose paths don't map the module": withTsconfig(strings.Replace(
			forbiddenFileSystemTsconfig, nexusPaths, `"paths": { "@project/*": ["./*"] }`, 1)),
		"a program with no paths at all": withTsconfig(strings.Replace(
			forbiddenFileSystemTsconfig, nexusPaths, `"noEmit": true`, 1)),
	}
	for name, program := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			for importName, source := range forbiddenFileSystemImports() {
				test.Run(importName, func(test *testing.T) {
					test.Parallel()
					rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(
						test, ImportNoForbiddenSource, program(source), forbiddenFileSystemSubject,
					))
				})
			}
			test.Run("next/link", func(test *testing.T) {
				test.Parallel()
				link := "import Link from 'next/link';\nvoid Link;\n"
				result := rule_testing.RunTypedFiles(
					test, ImportNoForbiddenSource, program(link), forbiddenFileSystemSubject,
				)
				rule_testing.ExpectFindings(test, result, "forbiddenLinkImport")
				rule_testing.ExpectFixedSource(test, result,
					strings.Replace(link, "'next/link'", "'@structure/source/components/navigation/Link'", 1))
			})
		})
	}
}

// forbiddenSourceFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs
// the rule's own ProgramFingerprint with the view the walk hands it.
func forbiddenSourceFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ImportNoForbiddenSource
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ImportNoForbiddenSource.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, forbiddenFileSystemSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// A project gaining nexus's File turns a file the rule passed into one it reports, with the file's own bytes
// unchanged, so the module's file is the cache's input: the fingerprint moves with it, and holds across an edit
// that can't change whether the file system entries apply.
func TestImportNoForbiddenSourceFingerprintsTheModuleItRequires(test *testing.T) {
	test.Parallel()
	before := forbiddenFileSystemFiles(forbiddenFileSystemNodeImport, false)
	after := forbiddenFileSystemFiles(forbiddenFileSystemNodeImport, true)

	rule_testing.ExpectClean(test,
		rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, before, forbiddenFileSystemSubject))
	rule_testing.ExpectFindings(test,
		rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, after, forbiddenFileSystemSubject),
		"forbiddenFileSystemImport")

	gained := forbiddenSourceFingerprintOf(test, after)
	if forbiddenSourceFingerprintOf(test, before) == gained {
		test.Error("the project gaining the module left the fingerprint unchanged, so a file's clean verdict " +
			"would replay")
	}
	edited := func(name string, contents string) map[string]string {
		files := forbiddenFileSystemFiles(forbiddenFileSystemNodeImport, true)
		files[name] = contents
		return files
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject":       edited(forbiddenFileSystemSubject, forbiddenFileSystemNodeImport+"\n"),
		"an edit to the module's text": edited(forbiddenFileSystemFile, forbiddenFileSystemWrapper+"\n"),
		"a module no entry requires":   edited("source/world/World.ts", "export const world = 1;\n"),
	} {
		if forbiddenSourceFingerprintOf(test, files) != gained {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}

// quotedSourceOf returns the quoted module specifier in a one-import fixture.
//
// The fixtures all carry exactly one quoted string, which is the specifier the fix replaces, so the
// first quoted run is it. Deliberately narrow: this is a test helper for this table and not a
// parser, and a fixture that broke the assumption would fail loudly here rather than quietly assert
// the wrong rewrite.
func quotedSourceOf(sourceText string) string {
	start := strings.IndexByte(sourceText, '\'')
	if start < 0 {
		return ""
	}
	end := strings.IndexByte(sourceText[start+1:], '\'')
	if end < 0 {
		return ""
	}
	return sourceText[start : start+end+2]
}
