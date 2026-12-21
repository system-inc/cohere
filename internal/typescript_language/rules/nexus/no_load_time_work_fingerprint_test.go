package nexus

import (
	"crypto/sha256"
	"maps"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// noLoadTimeWorkFingerprintOf is the rule's program fingerprint over a fixture under its worker, read through the
// Program the walk hands the rule, viewed under its own reads.
func noLoadTimeWorkFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessNoLoadTimeWork
	probe.Run = func(ruleContext rule.Context, options rule.Given[WorkersOptions]) rule.Listeners {
		fingerprint = CorrectnessNoLoadTimeWork.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, noLoadTimeWorkSubject, noLoadTimeWorkOptions)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is the program's entries, the whole of what a file's verdict reads beyond the file, proven both
// ways. Whatever makes a file an entry or takes that away moves it: a package.json naming one, a bare import from an
// entry, an import by name of a module an entry imports bare, a scenes file's type-only import becoming one that
// loads it. An edit that changes no entry leaves it, another type-only import of a scenes file among them, so the
// findings cache replays across it.
func TestCorrectnessNoLoadTimeWorkFingerprintsExactlyTheEntries(test *testing.T) {
	test.Parallel()
	base := map[string]string{
		"tsconfig.json":                             noLoadTimeWorkTsconfig,
		"package.json":                              `{ "main": "source/Index.ts" }`,
		"source/Index.ts":                           "import './Setup';\nexport {};\n",
		"source/Setup.ts":                           "export const Ready = true;\n",
		noLoadTimeWorkSubject:                       "export const Orders = [];\n",
		noLoadTimeWorkWorkerEntry:                   "export {};\n",
		"source/tests/Orders.WebBrowser.Scenes.tsx": "export const Opened = 'Opened';\n",
		"source/tests/Orders.WebBrowser.Test.tsx": "import type * as OrdersScenes from " +
			"'./Orders.WebBrowser.Scenes';\nexport {};\n",
	}
	with := func(path string, text string) map[string]string {
		files := maps.Clone(base)
		files[path] = text
		return files
	}
	original := noLoadTimeWorkFingerprintOf(test, base)

	moves := map[string]map[string]string{
		"a package.json naming another file": with("package.json",
			`{ "main": "source/Index.ts", "bin": "./source/orders/Orders.ts" }`),
		"a bare import from an entry": with(noLoadTimeWorkWorkerEntry, "import '../../source/orders/Orders';\n"),
		"an import by name of a module an entry imports bare": with(noLoadTimeWorkSubject,
			"import { Ready } from '../Setup';\nexport const Orders = [Ready];\n"),
		"a test file added": with("source/orders/Orders.Test.ts", "export {};\n"),
		"a scenes file's test importing it for a value": with("source/tests/Orders.WebBrowser.Test.tsx",
			"import * as OrdersScenes from './Orders.WebBrowser.Scenes';\nexport const Read = OrdersScenes;\n"),
		"a scenes file's type-only import losing its type": with("source/tests/Orders.WebBrowser.Test.tsx",
			"import { Opened } from './Orders.WebBrowser.Scenes';\nexport const Read = Opened;\n"),
	}
	for name, files := range moves {
		if noLoadTimeWorkFingerprintOf(test, files) == original {
			test.Errorf("%s left the fingerprint unchanged, so a stale finding would replay", name)
		}
	}

	holds := map[string]map[string]string{
		"a statement added to a module": with(noLoadTimeWorkSubject, "export const Orders = [];\nOrders.push(1);\n"),
		"an entry's own text edited":    with("source/Index.ts", "import './Setup';\nexport const Started = 1;\n"),
		"a package.json's other fields": with("package.json", `{ "main": "source/Index.ts", "private": true }`),
		"an import by name of a non-entry": with("source/Setup.ts", "import { Orders } from './orders/Orders';\n"+
			"export const Ready = Orders;\n"),
		"another type-only import of a scenes file": with(noLoadTimeWorkSubject,
			"import type { Opened } from '../tests/Orders.WebBrowser.Scenes';\n"+
				"export const Orders: (typeof Opened)[] = [];\n"),
	}
	for name, files := range holds {
		if noLoadTimeWorkFingerprintOf(test, files) != original {
			test.Errorf("%s moved the fingerprint, so files whose verdict cannot change would not replay", name)
		}
	}
}
