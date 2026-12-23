package release_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// consumerResolution is one way a consumer's TypeScript resolves `@system-inc/cohere/CohereConfiguration`.
type consumerResolution struct {
	name             string
	module           string
	moduleResolution string
	// packageType is the consumer's package.json `type`, which decides whether nodenext reads Cohere.ts as a
	// module or as CommonJS. Empty leaves it out.
	packageType string
}

// consumerResolutions are the resolutions a consumer may type-check Cohere.ts under that cohere's own compiler
// can run: node16, nodenext (as a module and as CommonJS) and bundler, each finding the type through the
// manifest's `exports`. node10 isn't here because typescript-go no longer offers it (TS5108); a consumer on an
// older TypeScript that still does finds the file by its path at the package root, which
// TestDispatcherPackageShipsTheConfigurationTypeAsCommitted holds.
var consumerResolutions = []consumerResolution{
	{name: "node16", module: "node16", moduleResolution: "node16"},
	{name: "nodenext as a module", module: "nodenext", moduleResolution: "nodenext", packageType: "module"},
	{name: "nodenext as CommonJS", module: "nodenext", moduleResolution: "nodenext", packageType: "commonjs"},
	{name: "bundler", module: "esnext", moduleResolution: "bundler"},
}

// consumerCohereTs is the Cohere.ts a project writes, its object filled in by each case.
func consumerCohereTs(object string) string {
	return "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default " + object + " satisfies CohereConfigurationInterface;\n"
}

// typeCheckConsumer installs the dispatcher package built from this module into a consumer's node_modules,
// as npm lays it out, writes the consumer's Cohere.ts, and type-checks it with cohere's own compiler, in
// process and with nothing fetched. It returns each diagnostic as `TS<code> <message>`.
func typeCheckConsumer(test *testing.T, resolution consumerResolution, cohereTs string) []string {
	test.Helper()

	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	consumer := test.TempDir()
	if _, stageError := release.StageDispatcherPackage(
		module,
		filepath.Join(consumer, "node_modules", release.PackageScope),
	); stageError != nil {
		test.Fatal(stageError)
	}

	packageType := ""
	if resolution.packageType != "" {
		packageType = fmt.Sprintf(", %q: %q", "type", resolution.packageType)
	}
	writeConsumerFile(
		test,
		filepath.Join(consumer, "package.json"),
		`{"name": "consumer", "private": true`+packageType+"}\n",
	)
	// skipLibCheck off, so a mistake inside the shipped declaration file is a diagnostic here too, and no
	// `@types` packages, since the consumer has none.
	writeConsumerFile(test, filepath.Join(consumer, "tsconfig.json"), fmt.Sprintf(
		`{"compilerOptions": {"module": %q, "moduleResolution": %q, "strict": true, "noEmit": true, `+
			`"skipLibCheck": false, "types": []}, "files": ["Cohere.ts"]}`+"\n",
		resolution.module,
		resolution.moduleResolution,
	))
	writeConsumerFile(test, filepath.Join(consumer, "Cohere.ts"), cohereTs)

	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: filepath.Join(consumer, "tsconfig.json"), CurrentDirectory: consumer},
	)
	if buildError != nil {
		test.Fatal(buildError)
	}
	texts := []string{}
	for _, diagnostic := range graph.ConfigurationDiagnostics() {
		texts = append(texts, fmt.Sprintf("TS%d %s", diagnostic.Code(), diagnostic.MessageText()))
	}
	parts := graph.AllDiagnosticParts(context.Background())
	for _, diagnostic := range append(parts.All(), parts.Global...) {
		texts = append(texts, fmt.Sprintf("TS%d %s", diagnostic.Code(), diagnostic.MessageText()))
	}
	return texts
}

// TestAConsumersCohereTsResolvesItsTypeUnderEveryModuleResolution type-checks a valid Cohere.ts against the
// package as npm installs it, under each resolution a consumer may use, and requires it clean. Without the
// manifest's `exports` entry none of them can find the type (TS2307), so a project that moves to Cohere.ts
// would fail its own type check.
func TestAConsumersCohereTsResolvesItsTypeUnderEveryModuleResolution(test *testing.T) {
	test.Parallel()
	for _, resolution := range consumerResolutions {
		test.Run(resolution.name, func(test *testing.T) {
			test.Parallel()
			if diagnostics := typeCheckConsumer(test, resolution, consumerCohereTs("{}")); len(diagnostics) != 0 {
				test.Fatalf("a valid Cohere.ts doesn't type-check under %s:\n%s", resolution.name,
					strings.Join(diagnostics, "\n"))
			}
		})
	}
}

// TestAConsumersCohereTsIsCheckedAgainstTheShippedType holds that the type is read, not just found: a
// misspelled setting is a compile error where it's typed, under every resolution, and never an unresolved
// import standing in for one.
func TestAConsumersCohereTsIsCheckedAgainstTheShippedType(test *testing.T) {
	test.Parallel()
	for _, resolution := range consumerResolutions {
		test.Run(resolution.name, func(test *testing.T) {
			test.Parallel()
			diagnostics := typeCheckConsumer(test, resolution, consumerCohereTs("{ ignorPatterns: [] }"))
			if len(diagnostics) == 0 {
				test.Fatalf("a misspelled setting type-checks under %s, so the shipped type checks nothing",
					resolution.name)
			}
			for _, diagnostic := range diagnostics {
				if strings.HasPrefix(diagnostic, "TS2307 ") {
					test.Fatalf("under %s the type didn't resolve, so the misspelling wasn't what failed: %s",
						resolution.name, diagnostic)
				}
			}
		})
	}
}

// writeConsumerFile writes one file of the consumer's project, making its directory.
func writeConsumerFile(test *testing.T, path string, contents string) {
	test.Helper()
	if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}
