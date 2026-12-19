package program_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// One key, one tree; any part of the key apart, a tree of its own. Each case changes one thing a parse reads: the text,
// the path, the file name, either bit that decides module or script, and the script kind (the extension).
func TestTheBatchParseKeyHoldsEverythingAParseReads(test *testing.T) {
	test.Parallel()
	parses := program.NewBatchParses()
	base := ast.SourceFileParseOptions{FileName: "/p/a.ts", PathKey: "/p/a.ts"}
	const text = "const a = 1;\n"
	first := parses.ParseText(base, text)
	if first == nil {
		test.Fatal("no parse")
	}
	if parses.ParseText(base, text) != first {
		test.Error("one key parsed twice")
	}
	for name, other := range map[string]*ast.SourceFile{
		"the text":   parses.ParseText(base, text+"const b = 2;\n"),
		"the path":   parses.ParseText(ast.SourceFileParseOptions{FileName: "/p/a.ts", PathKey: "/p/A.ts"}, text),
		"the name":   parses.ParseText(ast.SourceFileParseOptions{FileName: "/q/a.ts", PathKey: "/p/a.ts"}, text),
		"module bit": parses.ParseText(withForce(base, true, false), text),
		"jsx bit":    parses.ParseText(withForce(base, false, true), text),
		"extension": parses.ParseText(
			ast.SourceFileParseOptions{FileName: tspath.RootedFilePath("/p/a.tsx"), PathKey: "/p/a.ts"},
			text,
		),
	} {
		if other == first {
			test.Errorf("a different %s shares a tree", name)
		}
	}
	if forced := parses.ParseText(withForce(base, true, false), text); forced.ExternalModuleIndicator == nil ||
		first.ExternalModuleIndicator != nil {
		test.Errorf("force did not make the file a module and only it: %v, %v",
			forced.ExternalModuleIndicator, first.ExternalModuleIndicator)
	}
	if parses.Length() != 7 {
		test.Errorf("the cache holds %d parses, want 7", parses.Length())
	}
}

func withForce(options ast.SourceFileParseOptions, force bool, jsx bool) ast.SourceFileParseOptions {
	options.ExternalModuleIndicatorOptions = ast.ExternalModuleIndicatorOptions{Force: force, JSX: jsx}
	return options
}
