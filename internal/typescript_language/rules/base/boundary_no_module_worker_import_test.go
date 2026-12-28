package base

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// moduleWorkerSubject is the module file each case judges.
const moduleWorkerSubject = "source/modules/commerce/CommerceService.ts"

// moduleWorkerTsconfig maps Base's alias, so the program is Base's, and the project's, by which a module reaches a
// worker as a project's modules do.
const moduleWorkerTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@base/*": ["./libraries/base/*"], "@project/*": ["./*"] }
	},
	"include": ["**/*.ts"]
}`

// moduleWorkerFiles is a Base project: Base's worker runtime, a workers folder with its registry, a worker and an
// email worker's templates, another module, and the subject, which holds subjectSource. extra overrides or adds files.
func moduleWorkerFiles(subjectSource string, extra map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": moduleWorkerTsconfig,
		"libraries/base/source/foundation/base/BaseWorkerRuntime.ts": "export class BaseWorkerRuntime {}\n",
		"workers/WorkerRegistries.ts":                                "export const WorkerRegistries = ['api'];\n",
		"workers/api/ApiWorker.ts": "export class ApiWorker {}\n" +
			"export interface ApiWorkerSettings { name: string }\n",
		"workers/email/source/emails/OrderEmail.ts": "export interface OrderEmailProperties { orderId: string }\n" +
			"export const orderEmailName = 'order';\n",
		"examples/shop/ShopWorker.ts":             "export class ShopWorker {}\n",
		"source/modules/account/AccountModule.ts": "export class AccountModule {}\n",
		moduleWorkerSubject:                       subjectSource,
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// moduleWorkerFolders are the options the run hands the rule for a project whose workers folder is workersFolder,
// from the project's directory, as settings_file.ReadBaseFolders resolves it. An empty one is the project's directory
// itself.
func moduleWorkerFolders(workersFolder string) func(directory string) BaseFoldersOptions {
	return func(directory string) BaseFoldersOptions {
		workers := directory
		if workersFolder != "" {
			workers = directory + "/" + workersFolder
		}
		return BaseFoldersOptions{
			ProjectDirectory: directory,
			ModulesFolder:    directory + "/source/modules",
			WorkersFolder:    workers,
		}
	}
}

// moduleWorkerRun judges subject in files under a project whose workers folder is workersFolder.
func moduleWorkerRun(
	test *testing.T,
	files map[string]string,
	subject string,
	workersFolder string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithOptionsFor(test, BoundaryNoModuleWorkerImport, files, subject,
		moduleWorkerFolders(workersFolder))
}

// Each form of import the bundle keeps is reported: a value import, a namespace import read as a value, a side-effect
// import, each form of re-export not written `type`, and import().
// Each is one finding, on its specifier, with the file and the folder named from the project's directory.
func TestBoundaryNoModuleWorkerImportReportsEachImportTheBundleKeeps(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a value import": "import { ApiWorker } from '@project/workers/api/ApiWorker';\n" +
			"export const worker = new ApiWorker();\n",
		"a side-effect import":  "import '@project/workers/api/ApiWorker';\n",
		"a re-export":           "export { ApiWorker } from '@project/workers/api/ApiWorker';\n",
		"a star re-export":      "export * from '@project/workers/api/ApiWorker';\n",
		"a namespace re-export": "export * as api from '@project/workers/api/ApiWorker';\n",
		"a namespace import used as a value": "import * as api from '@project/workers/api/ApiWorker';\n" +
			"export const worker = new api.ApiWorker();\n",
		"a dynamic import": "export const load = () => import('@project/workers/api/ApiWorker');\n",
		"a relative import": "import { ApiWorker } from '../../../workers/api/ApiWorker';\n" +
			"export const worker = ApiWorker;\n",
	} {
		result := moduleWorkerRun(test, moduleWorkerFiles(source, nil), moduleWorkerSubject, "workers")
		if len(result.Diagnostics) != 1 {
			test.Errorf("%s: %d findings, want 1", name, len(result.Diagnostics))
			continue
		}
		want := "This module imports workers/api/ApiWorker.ts, in the workers folder (workers)."
		if description := result.Diagnostics[0].Message.Description; !strings.HasPrefix(description, want) {
			test.Errorf("%s: the message is %q, want it to open %q", name, description, want)
		}
	}
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, moduleWorkerFiles(
		"import { ApiWorker } from '@project/workers/api/ApiWorker';\nexport const worker = new ApiWorker();\n", nil),
		moduleWorkerSubject, "workers"), "moduleImportsWorker")
}

// WorkerRegistries.ts sits in the workers folder and in no worker of it, and names every worker, so a module importing
// it is reported: the folder is the boundary, never each worker's own directory.
func TestBoundaryNoModuleWorkerImportReportsTheWorkersRegistry(test *testing.T) {
	test.Parallel()
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, moduleWorkerFiles(
		"import { WorkerRegistries } from '@project/workers/WorkerRegistries';\n"+
			"export const registries = WorkerRegistries;\n", nil), moduleWorkerSubject, "workers"),
		"moduleImportsWorker")
}

// An import the bundle erases drags no worker in, so each is silent: `import type`, `export type` and
// `export type *`, a type written `typeof import(...)`, a named import written `type`, and a binding used only as a
// type. An email worker's template types are what a module imports
// this way, while a value from the same file is reported.
func TestBoundaryNoModuleWorkerImportLeavesAnImportTheBundleErases(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an import type": "import type { OrderEmailProperties } from " +
			"'@project/workers/email/source/emails/OrderEmail';\nexport type Order = OrderEmailProperties;\n",
		"an export type":      "export type { ApiWorkerSettings } from '@project/workers/api/ApiWorker';\n",
		"an export type star": "export type * from '@project/workers/api/ApiWorker';\n",
		"an import type node": "export type Worker = typeof import('@project/workers/api/ApiWorker');\n",
		"a named import written type": "import { type ApiWorkerSettings } from '@project/workers/api/ApiWorker';\n" +
			"export type Settings = ApiWorkerSettings;\n",
		"a binding used only as a type": "import { OrderEmailProperties } from " +
			"'@project/workers/email/source/emails/OrderEmail';\n" +
			"export function send(properties: OrderEmailProperties): string { return properties.orderId; }\n",
	} {
		result := moduleWorkerRun(test, moduleWorkerFiles(source, nil), moduleWorkerSubject, "workers")
		if len(result.Diagnostics) != 0 {
			test.Errorf("%s: %d findings, want none: %v", name, len(result.Diagnostics), result.MessageIds())
		}
	}
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, moduleWorkerFiles(
		"import { orderEmailName } from '@project/workers/email/source/emails/OrderEmail';\n"+
			"export const name = orderEmailName;\n", nil), moduleWorkerSubject, "workers"), "moduleImportsWorker")
}

// A test is in no worker's bundle, so its import of a worker is silent, where the same text in the module reports.
func TestBoundaryNoModuleWorkerImportLeavesATest(test *testing.T) {
	test.Parallel()
	source := "import { ApiWorker } from '@project/workers/api/ApiWorker';\nexport const worker = new ApiWorker();\n"
	files := moduleWorkerFiles(source, map[string]string{"source/modules/ApiDispatchOrder.Test.ts": source})
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, files, moduleWorkerSubject, "workers"),
		"moduleImportsWorker")
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, "source/modules/ApiDispatchOrder.Test.ts", "workers"))
}

// A fixture or helper in a module's `tests` folder is test material (test_material.IsTestMaterial), in no worker's
// bundle as a test is not, so its import of a worker is silent, where the same helper beside the module's product
// reports.
func TestBoundaryNoModuleWorkerImportLeavesTestMaterial(test *testing.T) {
	test.Parallel()
	source := "import { ApiWorker } from '@project/workers/api/ApiWorker';\nexport const worker = new ApiWorker();\n"
	files := moduleWorkerFiles("export const nothing = 0;\n", map[string]string{
		"source/modules/account/tests/AccountWorkerFixture.ts": source,
		"source/modules/account/AccountWorkerFixture.ts":       source,
	})
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, "source/modules/account/tests/AccountWorkerFixture.ts",
		"workers"))
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, files, "source/modules/account/AccountWorkerFixture.ts",
		"workers"), "moduleImportsWorker")
}

// A file sitting directly in the modules folder is under it, so its import of a worker is reported.
func TestBoundaryNoModuleWorkerImportJudgesAFileDirectlyInTheModulesFolder(test *testing.T) {
	test.Parallel()
	files := moduleWorkerFiles("export const nothing = 0;\n", map[string]string{
		"source/modules/ModuleKeys.ts": "import { ApiWorker } from '@project/workers/api/ApiWorker';\n" +
			"export const worker = ApiWorker;\n",
	})
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, files, "source/modules/ModuleKeys.ts", "workers"),
		"moduleImportsWorker")
}

// A module importing a module, and a worker importing a module, cross no boundary of the rule's. Nor does a file
// outside the modules folder importing a worker, the project's own source or a worker naming the registry: only a
// module is registered by workers it cannot name.
func TestBoundaryNoModuleWorkerImportLeavesEveryOtherDirection(test *testing.T) {
	test.Parallel()
	registryImport := "import { WorkerRegistries } from '@project/workers/WorkerRegistries';\n" +
		"export const registries = WorkerRegistries;\n"
	files := moduleWorkerFiles(
		"import { AccountModule } from '@project/source/modules/account/AccountModule';\n"+
			"export const account = new AccountModule();\n",
		map[string]string{
			"workers/api/ApiWorker.ts": "import { AccountModule } from " +
				"'@project/source/modules/account/AccountModule';\n" +
				"export class ApiWorker { readonly account = new AccountModule(); }\n",
			"source/Server.ts":        registryImport,
			"workers/api/ApiEntry.ts": registryImport,
		})
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, moduleWorkerSubject, "workers"))
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, "workers/api/ApiWorker.ts", "workers"))
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, "source/Server.ts", "workers"))
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, "workers/api/ApiEntry.ts", "workers"))
}

// A folder whose name only begins with the workers folder's is no part of it, so a module importing from it is silent.
func TestBoundaryNoModuleWorkerImportLeavesAFolderBesideTheWorkersFolder(test *testing.T) {
	test.Parallel()
	files := moduleWorkerFiles(
		"import { shared } from '@project/workers-shared/Shared';\nexport const value = shared;\n",
		map[string]string{"workers-shared/Shared.ts": "export const shared = 1;\n"},
	)
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, moduleWorkerSubject, "workers"))
}

// A project whose package.json names another workers folder is judged by it: an import from that folder reports, and
// one from `workers`, which is no worker's there, is silent.
func TestBoundaryNoModuleWorkerImportReadsTheProjectsWorkersFolder(test *testing.T) {
	test.Parallel()
	source := "import { ShopWorker } from '@project/examples/shop/ShopWorker';\n" +
		"import { ApiWorker } from '@project/workers/api/ApiWorker';\nexport const both = [ShopWorker, ApiWorker];\n"
	result := moduleWorkerRun(test, moduleWorkerFiles(source, nil), moduleWorkerSubject, "examples")
	rule_testing.ExpectFindings(test, result, "moduleImportsWorker")
	if !strings.Contains(result.Diagnostics[0].Message.Description, "examples/shop/ShopWorker.ts") {
		test.Errorf("the finding names another file: %q", result.Diagnostics[0].Message.Description)
	}
}

// Base's fallback when a project has no workers folder is the project's directory, which holds the modules folder, so
// the rule judges nothing there rather than every import of the project as a worker's. So does a workers folder inside
// the modules folder.
func TestBoundaryNoModuleWorkerImportJudgesNothingWhenTheFoldersNest(test *testing.T) {
	test.Parallel()
	source := "import { ApiWorker } from '@project/workers/api/ApiWorker';\n" +
		"import { AccountModule } from '@project/source/modules/account/AccountModule';\n" +
		"export const both = [ApiWorker, AccountModule];\n"
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, moduleWorkerFiles(source, nil), moduleWorkerSubject,
		"workers"), "moduleImportsWorker")
	rule_testing.ExpectClean(test, moduleWorkerRun(test, moduleWorkerFiles(source, nil), moduleWorkerSubject, ""))
	rule_testing.ExpectClean(test, moduleWorkerRun(test, moduleWorkerFiles(source, nil), moduleWorkerSubject,
		"source/modules/account"))
}

// moduleWorkerNewerBaseFiles is the same project on a Base with no foundation folder, whose worker runtime is in
// source/worker.
func moduleWorkerNewerBaseFiles(subjectSource string) map[string]string {
	files := moduleWorkerFiles(subjectSource, map[string]string{
		"libraries/base/source/worker/BaseWorkerRuntime.ts": "export class BaseWorkerRuntime {}\n",
	})
	delete(files, "libraries/base/source/foundation/base/BaseWorkerRuntime.ts")
	return files
}

// A project on a Base with no foundation folder is Base's too, and the runtime there is what makes it so: with it gone
// the fingerprint moves, so no finding of the one replays over the other.
func TestBoundaryNoModuleWorkerImportKnowsABaseWithNoFoundationFolder(test *testing.T) {
	test.Parallel()
	files := moduleWorkerNewerBaseFiles("import { ApiWorker } from '@project/workers/api/ApiWorker';\n" +
		"export const worker = new ApiWorker();\n")
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, files, moduleWorkerSubject, "workers"),
		"moduleImportsWorker")

	base := moduleWorkerFingerprintUnder(test, files, "workers")
	delete(files, "libraries/base/source/worker/BaseWorkerRuntime.ts")
	rule_testing.ExpectClean(test, moduleWorkerRun(test, files, moduleWorkerSubject, "workers"))
	if moduleWorkerFingerprintUnder(test, files, "workers") == base {
		test.Error("the worker runtime removed left the fingerprint unchanged")
	}
}

// A program whose `paths` reach no Base worker runtime isn't Base's, so the same import is silent there.
func TestBoundaryNoModuleWorkerImportLeavesAProjectThatIsNotBase(test *testing.T) {
	test.Parallel()
	source := "import { ApiWorker } from '@project/workers/api/ApiWorker';\nexport const worker = new ApiWorker();\n"
	rule_testing.ExpectFindings(test, moduleWorkerRun(test, moduleWorkerFiles(source, nil), moduleWorkerSubject,
		"workers"), "moduleImportsWorker")
	notBase := moduleWorkerFiles(source, map[string]string{
		"tsconfig.json": strings.Replace(moduleWorkerTsconfig, `"@base/*": ["./libraries/base/*"], `, "", 1),
	})
	rule_testing.ExpectClean(test, moduleWorkerRun(test, notBase, moduleWorkerSubject, "workers"))
}

// moduleWorkerFingerprintUnder is the rule's program fingerprint over files under a project whose workers folder is
// workersFolder, read through a probe that runs the rule's own ProgramFingerprint with the view the walk hands it.
func moduleWorkerFingerprintUnder(
	test *testing.T,
	files map[string]string,
	workersFolder string,
) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := BoundaryNoModuleWorkerImport
	probe.Run = func(ruleContext rule.Context, given rule.Given[BaseFoldersOptions]) rule.Listeners {
		fingerprint = BoundaryNoModuleWorkerImport.ProgramFingerprint(ruleContext.Program, given)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, moduleWorkerSubject,
		moduleWorkerFolders(workersFolder))
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint moves with what the verdict reads beyond the file: the workers folder package.json names, and
// whether the program is Base's. An edit to a worker leaves it, since no verdict reads a worker's text.
func TestBoundaryNoModuleWorkerImportFingerprintsWhatItsVerdictReads(test *testing.T) {
	test.Parallel()
	source := "export const nothing = 0;\n"
	base := moduleWorkerFingerprintUnder(test, moduleWorkerFiles(source, nil), "workers")
	if moduleWorkerFingerprintUnder(test, moduleWorkerFiles(source, nil), "examples") == base {
		test.Error("another workers folder left the fingerprint unchanged, so the findings under the old one would " +
			"replay")
	}
	notBase := moduleWorkerFiles(source, map[string]string{
		"tsconfig.json": strings.Replace(moduleWorkerTsconfig, `"@base/*": ["./libraries/base/*"], `, "", 1),
	})
	if moduleWorkerFingerprintUnder(test, notBase, "workers") == base {
		test.Error("the program ceasing to be Base's left the fingerprint unchanged")
	}
	edited := moduleWorkerFiles(source, map[string]string{
		"workers/api/ApiWorker.ts": "export class ApiWorker { readonly name = 'api'; }\n",
	})
	if moduleWorkerFingerprintUnder(test, edited, "workers") != base {
		test.Error("an edit to a worker moved the fingerprint, so the findings cache walks files whose verdict can't " +
			"change")
	}
}

// A bare severity takes the folders the run read, and an option element is refused, since nothing would read it.
func TestBoundaryNoModuleWorkerImportTakesItsFoldersFromTheRun(test *testing.T) {
	test.Parallel()
	decoded, decodeError := decodeBaseFoldersOptions(nil, rule.OptionsBase{
		ConfigurationDirectory: "/work/api",
		BaseModulesFolder:      "/work/api/source/modules",
		BaseWorkersFolder:      "/work/api/workers/",
	})
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	want := BaseFoldersOptions{
		ProjectDirectory: "/work/api",
		ModulesFolder:    "/work/api/source/modules",
		WorkersFolder:    "/work/api/workers",
	}
	if decoded != want {
		test.Errorf("decoded %+v, want %+v", decoded, want)
	}
	if _, refused := decodeBaseFoldersOptions([]byte(`{"workersFolder":"x"}`), rule.OptionsBase{}); refused == nil {
		test.Error("an option element was accepted, and nothing would read it")
	}
}
