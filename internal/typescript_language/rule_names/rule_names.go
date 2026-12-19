// Package rule_names holds the names of the rules internal/driver addresses by name, so the driver reads them
// without linking the rule packages. Each rule uses its constant as its own Name, so the two cannot drift.
package rule_names

const (
	// BoundaryNoModuleWorkerImport is the one rule that reads a Base project's modules and workers folders.
	BoundaryNoModuleWorkerImport = "base/boundary-no-module-worker-import"

	// CorrectnessNoNodeGlobalOnWorkerd and BoundaryNoWorkerTranslationsImport are the rules that judge a file by the
	// workers that run it.
	CorrectnessNoNodeGlobalOnWorkerd   = "nexus/correctness-no-node-global-on-workerd"
	BoundaryNoWorkerTranslationsImport = "nexus/boundary-no-worker-translations-import"

	// ConsistencyRequireTestMaterialInTestsFolder is the rule whose file half a library's run leaves to another.
	ConsistencyRequireTestMaterialInTestsFolder = "nexus/consistency-require-test-material-in-tests-folder"
)
