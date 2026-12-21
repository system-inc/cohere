// Package rule_names holds the names of the rules internal/driver addresses by name, so the driver reads them
// without linking the rule packages. Each rule keeps its name as a literal, which tools read from the rule's source
// (registry's tests, the Swift port verdicts), and a registry test holds every constant here to a registered
// rule's name.
package rule_names

const (
	// BoundaryNoModuleWorkerImport is the one rule that reads a Base project's modules and workers folders.
	BoundaryNoModuleWorkerImport = "base/boundary-no-module-worker-import"

	// CorrectnessNoNodeGlobalOnWorkerd and BoundaryNoWorkerTranslationsImport are the rules that judge a file by the
	// workers that run it, CorrectnessNoLoadTimeWork and CorrectnessNoEnterModuleOutsideEntry leave a worker's main as
	// an entry, and CorrectnessRequireEnvironmentEnteredFirst judges one as an entry.
	CorrectnessNoNodeGlobalOnWorkerd          = "nexus/correctness-no-node-global-on-workerd"
	BoundaryNoWorkerTranslationsImport        = "nexus/boundary-no-worker-translations-import"
	CorrectnessNoLoadTimeWork                 = "nexus/correctness-no-load-time-work"
	CorrectnessRequireEnvironmentEnteredFirst = "nexus/correctness-require-environment-entered-first"
	CorrectnessNoEnterModuleOutsideEntry      = "nexus/correctness-no-enter-module-outside-entry"

	// ConsistencyRequireTestMaterialInTestsFolder is the rule whose file half a library's run leaves to another.
	ConsistencyRequireTestMaterialInTestsFolder = "nexus/consistency-require-test-material-in-tests-folder"
)
