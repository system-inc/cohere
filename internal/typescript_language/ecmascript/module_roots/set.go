package module_roots

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// Set decides which files are alive by definition.
//
// A file in the root set is never reported as unreferenced, whatever the reference index says about
// it. Getting this wrong in the permissive direction costs a missed finding; getting it wrong in the
// strict direction reports a live homepage as dead, which is the failure that makes a reader close
// the report and never open it again. So where the two are in tension this errs permissive, and says
// so at every site where it does.
type Set struct {
	// projectRoot is the root every file is measured from: the conventions below name folders inside a project,
	// `app` and `pages`, and a folder above the root so named names only where the checkout sits (#cqzwpnc).
	projectRoot string

	// dynamicImportDirectories are directory prefixes that a computed `import()` specifier can reach.
	//
	// Collected from the program rather than configured, so a new dynamically-loaded directory is
	// covered the day it is written rather than the day someone remembers to list it.
	dynamicImportDirectories []string
}

// IsRoot reports whether a file is alive by definition, and why.
//
// The second result is empty when the file is not a root, so a caller can print the reason beside
// the decision rather than restating the rule.
//
// fileName is the file's absolute name. The base name decides the declaration, test and build-config
// conventions, and the folder conventions read the path from the project root, so a file outside the
// root is never spared for a folder it sits under.
func (set *Set) IsRoot(fileName string) (bool, Reason) {
	fromRoot := rule.PathFromRoot(set.projectRoot, fileName)
	base := baseName(fileName)
	stem := stripExtension(base)

	// A declaration file declares rather than defines. Ambient ones are referenced by nothing and
	// affect the whole program, and the ones that are imported are already covered by the index, so
	// nothing is gained by reporting either.
	if strings.HasSuffix(base, ".d.ts") {
		return true, ReasonDeclaration
	}

	// A test runner loads test files by glob. They import the code under test and nothing imports
	// them, which is exactly the shape the reference index reports as unused. A test is our one
	// notion, test_material.IsTestFile, so a `.spec` name or a `Run.test.helpers.ts` is judged by its
	// importers like any other module, and so is a fixture or a helper in a `tests` folder: test material
	// (test_material.IsTestMaterial) takes a test's allowances, but only a test is a root the runner loads.
	if test_material.IsTestFile(fileName) {
		return true, ReasonTest
	}

	// A project entry is spared by its name wherever it sits, rather than at the root or in `src` alone
	// (next_js.ProjectEntryAt). This errs permissive, as the set does throughout: a stray `middleware.ts` deep in a
	// module goes unreported, and the live entry of a Next project nested below the run's root is never reported as
	// dead.
	if buildConfigurationFiles[stem] || next_js.IsProjectEntryName(stem) {
		return true, ReasonBuildConfiguration
	}

	// The App Router's reserved names only mean anything inside an app directory. Checking the
	// directory as well as the name keeps a utility genuinely called `error.ts` reportable.
	if nextAppRouterFiles[stem] && withinRouteDirectory(fromRoot) {
		return true, ReasonNextAppRoute
	}

	if withinPagesDirectory(fromRoot) {
		return true, ReasonNextPagesRoute
	}

	// Contains rather than HasPrefix. The collected entry is a directory segment (`/translations/`)
	// because a computed specifier's literal prefix is an alias path that this analysis deliberately
	// does not resolve, so the match has to be against the middle of the path rather than its start.
	// HasPrefix here silently spared nothing and the locale fixture caught it.
	for _, directory := range set.dynamicImportDirectories {
		if strings.Contains(fromRoot, directory) {
			return true, ReasonDynamicImportTarget
		}
	}

	return false, ""
}

// DynamicImportDirectories returns the directories a computed `import()` roots, sorted, for a
// fingerprint of what IsRoot decides by besides the file's own name.
func (set *Set) DynamicImportDirectories() []string {
	return slices.Sorted(slices.Values(set.dynamicImportDirectories))
}
