package program_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The root in lowercase is the root where the disk ignores case, since the compiler names files so there, and another
// folder where it doesn't, whose paths are stored whole and read back as they were (#xzj1hpr).
func TestARootInLowercaseIsTheRootOnlyWhereTheDiskIgnoresCase(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "Repository")
	inLowercase := strings.ToLower(filepath.ToSlash(root))
	for _, row := range []struct {
		name            string
		caseSensitivity tspath.CaseSensitivity
		path            string
		stable          string
	}{
		{"a file below", tspath.CaseSensitive, filepath.Join(root, "a.ts"), "root:a.ts"},
		{"a file below, case ignored", tspath.CaseInsensitive, filepath.Join(root, "a.ts"), "root:a.ts"},
		{"in lowercase", tspath.CaseSensitive, inLowercase + "/a.ts", inLowercase + "/a.ts"},
		{"in lowercase, case ignored", tspath.CaseInsensitive, inLowercase + "/a.ts", "root:a.ts"},
		{"the folder in lowercase", tspath.CaseSensitive, inLowercase, inLowercase},
		{"the folder in lowercase, case ignored", tspath.CaseInsensitive, inLowercase, "root:"},
	} {
		anchor := program.NewPathAnchorOn(root, row.caseSensitivity)
		if stable := anchor.Stable(row.path); stable != row.stable {
			test.Errorf("%s: %s is stored as %q, want %q", row.name, row.path, stable, row.stable)
		}
		if row.stable == row.path && anchor.Spelled(anchor.Stable(row.path)) != row.path {
			test.Errorf("%s: %s is read back as %s", row.name, row.path, anchor.Spelled(anchor.Stable(row.path)))
		}
	}
}

// A stylesheet in a folder beside the project, whose name is the project's in lowercase, is remembered as its own and
// not as the project's file of the same text (#xzj1hpr).
func TestAStylesheetInAFolderNamedAsTheProjectInLowercaseIsItsOwn(test *testing.T) {
	test.Parallel()
	// Every folder above is in lowercase too, since the anchor's lowercase form is of the whole path. A test's own
	// folder is named for the test, capitals and all.
	above, makeError := os.MkdirTemp("", "folders")
	if makeError != nil {
		test.Fatal(makeError)
	}
	test.Cleanup(func() {
		if removeError := os.RemoveAll(above); removeError != nil {
			test.Error(removeError)
		}
	})
	root, beside := filepath.Join(above, "Repository"), filepath.Join(above, "repository")
	if makeError := os.Mkdir(root, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if makeError := os.Mkdir(beside, 0o755); os.IsExist(makeError) {
		test.Skip("this disk ignores case, so no two folders differ by it alone")
	} else if makeError != nil {
		test.Fatal(makeError)
	}
	if strings.ToLower(above) != above {
		test.Skipf("temporary folders are made in %s here, whose capitals keep the two apart", above)
	}
	for name, contents := range map[string]string{
		"tsconfig.json": minimalConfiguration,
		"a.ts":          "export const a = 1;\n",
		"theme.css":     "plain\n",
	} {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	write := func(contents string) {
		if writeError := os.WriteFile(filepath.Join(beside, "theme.css"), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	write("plain\n")
	rules := rule_testing.EntriesOf(test, designSystemRule(beside))
	first, recorded := walkAnchored(test, root, rules, nil)
	if len(first.Diagnostics) != 0 || recorded.DesignSystem == nil {
		test.Fatalf("the first walk found %d and recorded %v, so what follows proves nothing",
			len(first.Diagnostics), recorded.DesignSystem)
	}
	if replayed, _ := walkAnchored(test, root, rules, recorded); replayed.DesignSystemRerun != 0 {
		test.Errorf("the rule ran again on %d files though nothing it read changed", replayed.DesignSystemRerun)
	}
	write("flag\n")
	cached, _ := walkAnchored(test, root, rules, recorded)
	cold := plainWalk(test, root, rules)
	if len(cold.Diagnostics) != 1 {
		test.Fatalf("an uncached walk finds %d, not 1, so this proves nothing", len(cold.Diagnostics))
	}
	if !reflect.DeepEqual(diagnosticKeys(cached.Diagnostics), diagnosticKeys(cold.Diagnostics)) {
		test.Errorf("the cached walk finds %v and an uncached one %v", diagnosticKeys(cached.Diagnostics),
			diagnosticKeys(cold.Diagnostics))
	}
}

// walkAnchored is walkAndRecord with the paths it records anchored at root, as a run's are.
func walkAnchored(
	test *testing.T,
	root string,
	rules []rule.Entry,
	previous *program.LintCache,
) (program.Result, *program.LintCache) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	reuse := program.NewFindingsReuse(program.HashRuleSet([]string{"fixture"}), previous, program.NewPathAnchor(root))
	graph.FindingsReuse = reuse
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatal(walkError)
	}
	return result, reuse.Recorded()
}
