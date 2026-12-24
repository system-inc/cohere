package nexus

import (
	"crypto/sha256"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// forbiddenSourceSubject is the file a row judges, from the project's root.
const forbiddenSourceSubject = "source/Thing.tsx"

// forbiddenSourceSubjectFor is the file a row's source is judged in: a JavaScript one for a `require`, which gets no
// fix in a TypeScript file whatever else is true of it.
func forbiddenSourceSubjectFor(source string) string {
	if strings.Contains(source, "require(") {
		return "source/Thing.js"
	}
	return forbiddenSourceSubject
}

// forbiddenSourceMotionPackage is what the `motion` package's package.json says of `motion/react`.
const forbiddenSourceMotionPackage = `{ "name": "motion", "version": "12.0.0", "exports": { "./react": ` +
	`{ "types": "./dist/react.d.ts", "require": "./dist/react.js", "import": "./dist/react.mjs" } } }`

// forbiddenSourceFiles is a project whose every replacement resolves and exports what the rows take, `motion` installed
// and Structure mapped by its `paths`, with source at subject.
func forbiddenSourceFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "bundler", "jsx": "preserve", "types": [], "noEmit": true, ` +
			`"allowJs": true, "paths": { "@structure/*": ["./libraries/structure/*"] } }, ` +
			`"include": ["**/*.ts", "**/*.tsx", "**/*.js"] }`,
		"node_modules/motion/package.json":    forbiddenSourceMotionPackage,
		"node_modules/motion/dist/react.d.ts": "export declare const motion: unknown, AnimatePresence: unknown;\n",
		"libraries/structure/source/router/Navigation.ts": "export function useRouter(): void {\n" +
			"    // Nothing to route to.\n}\n",
		"libraries/structure/source/components/navigation/Link.tsx": "export default function Link(): null {\n" +
			"    return null;\n}\n",
		"libraries/structure/source/components/images/Image.tsx": "export default function Image(): null {\n" +
			"    return null;\n}\n",
		subject: source,
	}
}

// forbiddenSourceWithout is files with every one whose name begins with a prefix taken away.
func forbiddenSourceWithout(files map[string]string, prefixes ...string) map[string]string {
	maps.DeleteFunc(files, func(name string, _ string) bool {
		return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
	})
	return files
}

// forbiddenSourceReplacements are the rule's four rewrites, each with the folder that brings its replacement, what the
// message says brings it, and the file it resolves to.
var forbiddenSourceReplacements = []struct {
	specifier   string
	id          string
	replacement string
	folder      string
	provider    string
	module      string
}{
	{"framer-motion", "forbiddenMotionImport", "motion/react", "node_modules/motion/", "the `motion` package",
		"node_modules/motion/dist/react.d.ts"},
	{"next/navigation", "forbiddenNavigationImport", "@structure/source/router/Navigation", "libraries/structure/",
		"the Structure library", "libraries/structure/source/router/Navigation.ts"},
	{"next/link", "forbiddenLinkImport", "@structure/source/components/navigation/Link", "libraries/structure/",
		"the Structure library", "libraries/structure/source/components/navigation/Link.tsx"},
	{"next/image", "forbiddenImageImport", "@structure/source/components/images/Image", "libraries/structure/",
		"the Structure library", "libraries/structure/source/components/images/Image.tsx"},
}

// Every replacement is written only where the import still works with it, whatever form the import has. With the
// replacement's module absent, or present without the name the import takes, the import is reported all the same, with
// what to do first, a note that says why there is no fix, and no fix. One of Structure's, absent, is reported nowhere.
func TestImportNoForbiddenSourceFixesOnlyWhatStillWorks(test *testing.T) {
	test.Parallel()
	forms := []struct {
		name   string
		source string
		taken  string
	}{
		{"a default import", "import Taken from 'SOURCE';\nexport { Taken };\n", "a default"},
		{"a named import", "import { taken as Taken } from 'SOURCE';\nexport { Taken };\n", "`taken`"},
		{"a named default", "import { default as Taken } from 'SOURCE';\nexport { Taken };\n", "a default"},
		{"a type import", "import type { taken } from 'SOURCE';\nexport type { taken };\n", "`taken`"},
		{"a require and a pattern", "export const { taken: Taken } = require('SOURCE');\n", "`taken`"},
		{"a require and a member", "export const Taken = require('SOURCE').default;\n", "a default"},
		{"an import() and a pattern", "export const { default: Taken } = await import('SOURCE');\n", "a default"},
		{"an import() and a member", "export const load = async () => (await import('SOURCE'))['taken'];\n", "`taken`"},
	}
	for _, rewrite := range forbiddenSourceReplacements {
		for _, form := range forms {
			test.Run(rewrite.specifier+" by "+form.name, func(test *testing.T) {
				test.Parallel()
				source := strings.Replace(form.source, "SOURCE", rewrite.specifier, 1)
				subject := forbiddenSourceSubjectFor(source)
				run := func(files map[string]string) rule_testing.Result {
					result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, files, subject)
					rule_testing.ExpectFindings(test, result, rewrite.id)
					return result
				}
				expectWithheld := func(result rule_testing.Result, why string, says ...string) {
					test.Helper()
					rule_testing.ExpectNoRewrite(test, result.Diagnostics)
					expectMessage(test, result.Diagnostics[0].Message.Description,
						append(says, "'"+rewrite.replacement+"'"), nil)
					if note := "no fix: " + rewrite.replacement + why; result.Notes[note] != 1 {
						test.Errorf("want the note %q once, got %v", note, result.Notes)
					}
				}

				files := forbiddenSourceFiles(subject, source)
				files[rewrite.module] = "declare const taken: string;\nexport { taken };\nexport default taken;\n"
				present := run(files)
				rule_testing.ExpectFixedSource(test, present,
					strings.Replace(source, rewrite.specifier, rewrite.replacement, 1))
				expectMessage(test, present.Diagnostics[0].Message.Description,
					[]string{"'" + rewrite.replacement + "'"},
					[]string{"TypeScript finds", "doesn't export", "can't be read", rewrite.provider})
				if len(present.Notes) != 0 {
					test.Errorf("a fix that is offered is noted as withheld: %v", present.Notes)
				}

				files = forbiddenSourceFiles(subject, source)
				files[rewrite.module] = "export declare const other: string;\n"
				expectWithheld(run(files), " doesn't export "+form.taken, "It doesn't export "+form.taken+", which")

				absent := forbiddenSourceWithout(forbiddenSourceFiles(subject, source), rewrite.folder)
				if rewrite.provider == "the Structure library" {
					// A project without Structure can't add it, so what it imports from Next is the way there.
					rule_testing.ExpectClean(test,
						rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, absent, subject))
					return
				}
				expectWithheld(run(absent), " doesn't resolve from the file",
					"TypeScript finds no types for it from this file", "add "+rewrite.provider)
			})
		}
	}
}

// A `require` in a TypeScript file is reported and gets no fix, though the replacement resolves and exports what it
// takes: TypeScript types it as any, so nothing would catch a rewrite that broke it. What is installed never moves that
// verdict, nor the fingerprint, which doesn't see the import.
func TestImportNoForbiddenSourceLeavesARequireInTypeScript(test *testing.T) {
	test.Parallel()
	source := "export const { motion } = require('framer-motion');\n"
	fingerprints := map[[sha256.Size]byte]bool{}
	for _, files := range []map[string]string{
		forbiddenSourceFiles(forbiddenSourceSubject, source),
		forbiddenSourceWithout(forbiddenSourceFiles(forbiddenSourceSubject, source), "node_modules/motion/"),
	} {
		result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, files, forbiddenSourceSubject)
		rule_testing.ExpectFindings(test, result, "forbiddenMotionImport")
		rule_testing.ExpectNoRewrite(test, result.Diagnostics)
		expectMessage(test, result.Diagnostics[0].Message.Description,
			[]string{"'motion/react'", "which can't be read here"}, []string{"TypeScript finds", "doesn't export"})
		if note := "no fix: TypeScript types what a require gives a TypeScript file as any"; result.Notes[note] != 1 {
			test.Errorf("want the note %q once, got %v", note, result.Notes)
		}
		fingerprints[programFingerprintOf(test, ImportNoForbiddenSource, files, forbiddenSourceSubject)] = true
	}
	if len(fingerprints) != 1 {
		test.Error("an install moved the fingerprint of an import whose verdict it can't change")
	}
}

// An import that takes several names is rewritten only where the replacement exports them all, and is told of each one
// it lacks.
func TestImportNoForbiddenSourceNamesEveryNameTheReplacementLacks(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, forbiddenSourceFiles(forbiddenSourceSubject,
		"import Motion, { motion, useScroll } from 'framer-motion';\nexport { Motion, motion, useScroll };\n"),
		forbiddenSourceSubject)
	rule_testing.ExpectFindings(test, result, "forbiddenMotionImport")
	rule_testing.ExpectNoRewrite(test, result.Diagnostics)
	expectMessage(test, result.Diagnostics[0].Message.Description,
		[]string{"It doesn't export a default or `useScroll`, which"}, []string{"`motion`"})
}

// Where the module goes somewhere the names it is asked for can't be seen, the import gets no fix, though the
// replacement resolves and exports everything the file happens to use. One that takes nothing gets its fix.
func TestImportNoForbiddenSourceFixesOnlyNamesItSees(test *testing.T) {
	test.Parallel()
	for source, isFixed := range map[string]bool{
		"import * as Motion from 'framer-motion';\nexport const Box = Motion.motion;\n":    false,
		"export const Motion = require('framer-motion');\n":                                false,
		"export const { motion, ...others } = require('framer-motion');\n":                 false,
		"const key = 'motion';\nexport const { [key]: Box } = require('framer-motion');\n": false,
		"const key = 'motion';\nexport const Box = require('framer-motion')[key];\n":       false,
		"export const load = () => import('framer-motion');\n":                             false,
		"export const Motion = await import('framer-motion');\n":                           false,
		"export const { motion } = import('framer-motion');\n":                             false,
		"export const load = () => import('framer-motion').then((all) => all.motion);\n":   false,
		"import 'framer-motion';\nexport const isLoaded = true;\n":                         true,
		"import {} from 'framer-motion';\nexport const isLoaded = true;\n":                 true,
		"require('framer-motion');\nexport const isLoaded = true;\n":                       true,
		"import('framer-motion');\nexport const isLoaded = true;\n":                        true,
		"await (import('framer-motion'));\nexport const isLoaded = true;\n":                true,
	} {
		test.Run(source, func(test *testing.T) {
			test.Parallel()
			subject := forbiddenSourceSubjectFor(source)
			result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource,
				forbiddenSourceFiles(subject, source), subject)
			rule_testing.ExpectFindings(test, result, "forbiddenMotionImport")
			if isFixed {
				rule_testing.ExpectFixedSource(test, result,
					strings.Replace(source, "framer-motion", "motion/react", 1))
				return
			}
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			expectMessage(test, result.Diagnostics[0].Message.Description,
				[]string{"check that it exports each name this code takes"}, nil)
			if note := "no fix: the names the import takes can't be seen"; result.Notes[note] != 1 {
				test.Errorf("want the note %q once, got %v", note, result.Notes)
			}
		})
	}
}

// What a replacement exports is read from its source however it is written, through each `export *`, as the real
// `motion/react` is one of framer-motion. A name the source doesn't show is one the module lacks, unless the module may
// export what can't be read: then nothing is said of what it lacks, and there is no fix either way.
func TestImportNoForbiddenSourceReadsWhatTheReplacementExports(test *testing.T) {
	test.Parallel()
	const fixed = ""
	const lacks = "motion/react doesn't export "
	const unread = "what motion/react exports can't all be read"
	named := "import { motion } from 'framer-motion';\nexport { motion };\n"
	byDefault := "import motion from 'framer-motion';\nexport { motion };\n"
	for _, row := range []struct {
		name   string
		source string
		module string
		more   string
		want   string
	}{
		{"a function", named, "export declare function motion(): void;\nexport {};\n", "", fixed},
		{"an interface", named, "export interface motion {}\nexport {};\n", "", fixed},
		{"a namespace", named, "export declare namespace motion {}\nexport {};\n", "", fixed},
		{"patterns", named, "export const { all: [, { motion }] } = {} as any;\nexport {};\n", "", fixed},
		{"a renamed export", named, "declare const box: string;\nexport { box as motion };\n", "", fixed},
		{"a name renamed away", named, "declare const motion: string;\nexport { motion as box };\n", "",
			lacks + "`motion`"},
		{"a re-export", named, "export { box as motion } from './more';\n", "export declare const box: string;\n",
			fixed},
		{"a namespace re-export", named, "export * as motion from './more';\n", "export {};\n", fixed},
		{"a star", named, "export * from './more';\n", "export declare const motion: string;\nexport {};\n", fixed},
		{"a star of another package", named, "export * from 'framer-motion';\n", "", fixed},
		{"two stars in a circle", named, "export * from './more';\n",
			"export * from './react';\nexport declare const motion: string;\n", fixed},
		{"a star that lacks it", named, "export * from './more';\n", "export * from './react';\n", lacks + "`motion`"},
		{"a default behind a star", byDefault, "export * from './more';\n", "declare const motion: string;\n" +
			"export default motion;\n", lacks + "a default"},
		{"a star to nowhere", named, "export * from './gone';\n", "", unread},
		{"a star to nowhere beside the name", named, "export * from './gone';\nexport declare const motion: string;\n",
			"", fixed},
		{"an export =", named, "declare const all: { motion: string };\nexport = all;\n", "", unread},
		{"a default expression", byDefault, "declare const motion: string;\nexport default motion;\n", "", fixed},
		{"a default function", byDefault, "export default function motion(): void;\n", "", fixed},
		{"a default function by its own name", named, "export default function motion(): void;\nexport {};\n", "",
			lacks + "`motion`"},
		{"a declaration beside a marked one", named, "declare const motion: string;\nexport interface Other {}\n", "",
			fixed},
		{"a declaration in a file that marks its own", named, "declare const motion: string;\nexport {};\n", "",
			lacks + "`motion`"},
		{"a script's global", named, "declare const motion: string;\n", "", lacks + "`motion`"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := forbiddenSourceFiles(forbiddenSourceSubject, row.source)
			files["node_modules/framer-motion/index.d.ts"] = "export declare const motion: string;\n"
			files["node_modules/motion/dist/react.d.ts"] = row.module
			if row.more != "" {
				files["node_modules/motion/dist/more.d.ts"] = row.more
			}
			result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, files, forbiddenSourceSubject)
			rule_testing.ExpectFindings(test, result, "forbiddenMotionImport")
			if row.want == fixed {
				rule_testing.ExpectFixedSource(test, result,
					strings.Replace(row.source, "framer-motion", "motion/react", 1))
				return
			}
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			if note := "no fix: " + row.want; result.Notes[note] != 1 {
				test.Errorf("want the note %q once, got %v", note, result.Notes)
			}
		})
	}
}

// Whether a replacement resolves is the compiler's own answer from the file it would be written in: a package installed
// for one folder of a monorepo is there for its files alone, one whose package.json offers no `motion/react` has none,
// a package with no types would be an error of its own, and a module only declared by name is no install.
func TestImportNoForbiddenSourceAsksWhereTheFileIs(test *testing.T) {
	test.Parallel()
	source := "import { motion } from 'framer-motion';\nexport const Box = motion;\n"
	for _, row := range []struct {
		name    string
		subject string
		others  map[string]string
		isFixed bool
	}{
		{"installed for this folder", "applications/shop/Box.tsx", map[string]string{
			"applications/shop/node_modules/motion/package.json":    forbiddenSourceMotionPackage,
			"applications/shop/node_modules/motion/dist/react.d.ts": "export declare const motion: unknown;\n",
		}, true},
		{"installed for the folder beside it", "applications/desk/Box.tsx", map[string]string{
			"applications/shop/node_modules/motion/package.json":    forbiddenSourceMotionPackage,
			"applications/shop/node_modules/motion/dist/react.d.ts": "export declare const motion: unknown;\n",
		}, false},
		{"a package that offers no such path", forbiddenSourceSubject, map[string]string{
			"node_modules/motion/package.json": `{ "name": "motion", "exports": { ".": "./index.d.ts" } }`,
			"node_modules/motion/index.d.ts":   "export {};\n",
			"node_modules/motion/react.d.ts":   "export {};\n",
		}, false},
		{"a package with no types", forbiddenSourceSubject, map[string]string{
			"node_modules/motion/package.json":  `{ "name": "motion", "exports": { "./react": "./dist/react.js" } }`,
			"node_modules/motion/dist/react.js": "export const motion = {};\n",
		}, false},
		{"a name declared and not installed", forbiddenSourceSubject, map[string]string{
			"source/motion.d.ts": "declare module 'motion/react' {\n    export const motion: unknown;\n}\n",
		}, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := forbiddenSourceWithout(forbiddenSourceFiles(row.subject, source), "node_modules/motion/")
			maps.Copy(files, row.others)
			result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, files, row.subject)
			rule_testing.ExpectFindings(test, result, "forbiddenMotionImport")
			if !row.isFixed {
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
				return
			}
			rule_testing.ExpectFixedSource(test, result, strings.Replace(source, "framer-motion", "motion/react", 1))
		})
	}
}

// A `require` and an `import()` can resolve apart, so each is asked as it is written: here the package offers its types
// to an `import` alone.
func TestImportNoForbiddenSourceAsksInTheFormTheImportHas(test *testing.T) {
	test.Parallel()
	for source, isFixed := range map[string]bool{
		"export const { motion } = require('framer-motion');\n":      false,
		"export const { motion } = await import('framer-motion');\n": true,
		"import { motion } from 'framer-motion';\nvoid motion;\n":    true,
	} {
		test.Run(source, func(test *testing.T) {
			test.Parallel()
			subject := forbiddenSourceSubjectFor(source)
			files := forbiddenSourceFiles(subject, source)
			files["node_modules/motion/package.json"] = `{ "name": "motion", "exports": { "./react": ` +
				`{ "import": { "types": "./dist/react.d.ts" } } } }`
			result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, files, subject)
			rule_testing.ExpectFindings(test, result, "forbiddenMotionImport")
			if (len(result.Diagnostics[0].Fixes) == 1) != isFixed {
				test.Fatalf("offers %d fixes, want one %t", len(result.Diagnostics[0].Fixes), isFixed)
			}
		})
	}
}

// Installing a replacement, or one that exports a name it lacked, moves the program fingerprint, so a verdict on record
// is judged again and its fix comes back, for a `require` in a JavaScript file as much as for an import. Where every
// import can be rewritten already, another import of a forbidden source moves nothing.
func TestImportNoForbiddenSourceFingerprintsWhatGetsNoFix(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"import { motion } from 'framer-motion';\nexport const Box = motion;\n",
		"export const { motion } = require('framer-motion');\n",
	} {
		test.Run(source, func(test *testing.T) {
			test.Parallel()
			subject := forbiddenSourceSubjectFor(source)
			fingerprintOf := func(files map[string]string) [sha256.Size]byte {
				return programFingerprintOf(test, ImportNoForbiddenSource, files, subject)
			}
			installed := fingerprintOf(forbiddenSourceFiles(subject, source))
			missing := fingerprintOf(forbiddenSourceWithout(forbiddenSourceFiles(subject, source),
				"node_modules/motion/"))
			if installed == missing {
				test.Error("an install left the fingerprint as it was, so the fix wouldn't come back on a warm run")
			}
			older := forbiddenSourceFiles(subject, source)
			older["node_modules/motion/dist/react.d.ts"] = "export declare const m: unknown;\n"
			if lacking := fingerprintOf(older); lacking == installed || lacking == missing {
				test.Error("a replacement that lacks the name has the fingerprint of one that has it, or of none")
			}
			more := forbiddenSourceFiles(subject, source)
			more[strings.Replace(subject, "Thing", "Other", 1)] = source
			if fingerprintOf(more) != installed {
				test.Error("another import that can be rewritten moved the fingerprint")
			}
		})
	}
}

// The fingerprint holds which of a file's imports has nothing to go to: a package that stops answering an `import` and
// starts answering a `require` moves one finding's fix to the other, with as many missing as before.
func TestImportNoForbiddenSourceFingerprintsWhichImportDoesNotResolve(test *testing.T) {
	test.Parallel()
	source := "export const { motion } = require('framer-motion');\n" +
		"export const { motion: Later } = await import('framer-motion');\n"
	fingerprintOf := func(condition string) [sha256.Size]byte {
		files := forbiddenSourceFiles(forbiddenSourceSubjectFor(source), source)
		files["node_modules/motion/package.json"] = `{ "name": "motion", "exports": { "./react": { "` + condition +
			`": { "types": "./dist/react.d.ts" } } } }`
		return programFingerprintOf(test, ImportNoForbiddenSource, files, forbiddenSourceSubjectFor(source))
	}
	if fingerprintOf("import") == fingerprintOf("require") {
		test.Error("the fingerprint is the same whichever of the two imports has nothing to go to")
	}
}

// An `export ... from` names a forbidden source and imports nothing into the file, and the rule reports none.
func TestImportNoForbiddenSourceLeavesAnExportFromAlone(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, ImportNoForbiddenSource,
		forbiddenSourceFiles(forbiddenSourceSubject, "export { motion } from 'framer-motion';\n"),
		forbiddenSourceSubject))
}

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
			"const { default: Link } = require('next/link');\n",
			"forbiddenLinkImport",
			"'@structure/source/components/navigation/Link'",
		},
		{
			"dynamic import",
			"const { default: Image } = await import('next/image');\n",
			"forbiddenImageImport",
			"'@structure/source/components/images/Image'",
		},
		{
			// The fix writes the string alone, since it is offered only where every binding still stands.
			"named imports keep their bindings",
			"import { motion, AnimatePresence } from 'framer-motion';\n",
			"forbiddenMotionImport",
			"'motion/react'",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			subject := forbiddenSourceSubjectFor(testCase.sourceText)
			result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource,
				forbiddenSourceFiles(subject, testCase.sourceText), subject)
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
		{"the Image wrapper", "libraries/structure/source/components/images/Image.tsx",
			"import NextImage from 'next/image';\n"},
		{"the Link wrapper", "libraries/structure/source/components/navigation/Link.tsx",
			"import NextLink from 'next/link';\n"},
		{"the Navigation module", "libraries/structure/source/router/Navigation.ts",
			"import { usePathname } from 'next/navigation';\n"},
		{"Navigation's router hook", "libraries/structure/source/router/hooks/useRouter.ts",
			"import { useRouter as useNextRouter } from 'next/navigation';\n"},
		{"the Image wrapper, through a dynamic import", "source/components/images/Image.tsx",
			"const NextImage = import('next/image');\n"},
	}
	for _, wrapper := range wrappers {
		test.Run(wrapper.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.RunTypedFiles(test, ImportNoForbiddenSource,
					forbiddenSourceFiles(wrapper.fileName, wrapper.sourceText), wrapper.fileName),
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
			"libraries/structure/source/components/images/dialogs/ImageDialog.tsx",
			"import Image from 'next/image';\n",
			"forbiddenImageImport",
			"'@structure/source/components/images/Image'",
		},
		{
			"a component beside the Link wrapper",
			"libraries/structure/source/components/navigation/NavigationMenu.tsx",
			"import Link from 'next/link';\n",
			"forbiddenLinkImport",
			"'@structure/source/components/navigation/Link'",
		},
		{"framer-motion has no wrapper to exempt", "libraries/structure/source/router/hooks/useRouter.ts",
			"import { motion } from 'framer-motion';\n", "forbiddenMotionImport", "'motion/react'"},
	}
	for _, neighbour := range neighbours {
		test.Run(neighbour.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource,
				forbiddenSourceFiles(neighbour.fileName, neighbour.sourceText), neighbour.fileName)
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

	result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource,
		forbiddenSourceFiles(forbiddenSourceSubject, sourceText), forbiddenSourceSubject)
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
			result := rule_testing.RunTypedFiles(test, ImportNoForbiddenSource,
				forbiddenSourceFiles(forbiddenSourceSubject, testCase.sourceText), forbiddenSourceSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// What a project imports from Next is the way to do it where the project has no Structure, so those three imports are
// reported only where it does, whether or not anything imports Structure yet. `motion` is a package anybody can add.
func TestImportNoForbiddenSourceAsksForStructure(test *testing.T) {
	test.Parallel()
	for _, replacement := range forbiddenSourceReplacements {
		test.Run(replacement.specifier, func(test *testing.T) {
			test.Parallel()
			source := "import * as Taken from '" + replacement.specifier + "';\nexport const taken = Taken;\n"
			run := func(prefixes ...string) rule_testing.Result {
				return rule_testing.RunTypedFiles(test, ImportNoForbiddenSource, forbiddenSourceWithout(
					forbiddenSourceFiles(forbiddenSourceSubject, source), prefixes...), forbiddenSourceSubject)
			}
			rule_testing.ExpectFindings(test, run(), replacement.id)
			if replacement.specifier == "framer-motion" {
				rule_testing.ExpectFindings(test, run("libraries/structure/", "node_modules/motion/"), replacement.id)
				return
			}
			rule_testing.ExpectClean(test, run("libraries/structure/"))
			rule_testing.ExpectClean(test, run(replacement.module))
		})
	}
}

// An owner's folder is read from the project root (#cqzwpnc). Planted above the root it names only where the checkout
// sits, and a page there that imports next/navigation reports as it does under a plain root; the wrapper inside the
// root is still exempt wherever the root sits.
func TestImportNoForbiddenSourceJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	sourceText := "import { usePathname } from 'next/navigation';\n"
	for fileName, reports := range map[string]bool{
		"app/Page.tsx": true,
		"libraries/structure/source/router/Navigation.ts": false,
	} {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, ImportNoForbiddenSource,
				[]string{"work/source/router/project"}, forbiddenSourceFiles(fileName, sourceText), fileName,
				rule.Given[rule.NoOptions]{}, reports)
		})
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
