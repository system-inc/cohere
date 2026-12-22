package import_closure_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/import_closure"
)

// Two programs that share a parsed file each read their own imports of it. A batch parses a file on disk once for
// every program it builds (program.BatchParses), so Root.ts is one tree in both, while Barrel.ts, which each program
// overlays its own way, leads to One.ts in the first and Two.ts in the second. What the walk keeps of a file is keyed
// on that tree, so kept past its program it would answer the second program with the first's Barrel.ts and what it
// leads to, in a fingerprint and in Reaches alike.
func TestTwoProgramsSharingAParsedFileEachReadTheirOwnImports(test *testing.T) {
	test.Parallel()
	const root = "/project"
	files := map[string]string{
		root + "/tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "bundler", "types": [], "noEmit": true }, "include": ["*.ts"] }`,
		root + "/Root.ts":   "export * from './Barrel';\n",
		root + "/Barrel.ts": "export {};\n",
		root + "/One.ts":    "export type A = 1;\n",
		root + "/Two.ts":    "export type A = 2;\n",
	}
	disk, parses := program.NewBatchFiles(program.NewMemoryFileSystem(files)), program.NewBatchParses()
	build := func(barrel string, shared *program.BatchParses) (rule.Program, *ast.SourceFile) {
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: root + "/tsconfig.json",
			CurrentDirectory:      root,
			Batch:                 disk,
			BatchParses:           shared,
			Overlay:               map[string]string{root + "/Barrel.ts": barrel},
		})
		if buildError != nil {
			test.Fatal(buildError)
		}
		view := rule.ViewProgram(graph.Program, nil, rule.Traits{
			Name:         "probe/shared-parses",
			ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
		})
		return view, graph.Program.GetSourceFile(tspath.RootedFilePath(root + "/Root.ts"))
	}
	first, firstRoot := build("export type { A } from './One';\n", parses)
	second, secondRoot := build("export type { A } from './Two';\n", parses)
	if firstRoot == nil || firstRoot != secondRoot {
		test.Fatal("the two programs hold different trees for Root.ts, so nothing is shared for one to read wrongly")
	}
	alone, aloneRoot := build("export type { A } from './Two';\n", nil)
	fingerprint := func(view rule.Program, file *ast.SourceFile) [32]byte {
		return import_closure.Fingerprint(view, []*ast.SourceFile{file})
	}

	if fingerprint(first, firstRoot) == fingerprint(alone, aloneRoot) {
		test.Fatal("the two overlays fingerprint alike, so this can't tell one program's answer from the other's")
	}
	fingerprint(first, firstRoot)
	if fingerprint(second, secondRoot) != fingerprint(alone, aloneRoot) {
		test.Error("the second program's fingerprint, read after the first's, isn't what it is with nothing shared")
	}
	import_closure.Reaches(first, firstRoot, first.GetSourceFile(root+"/One.ts"))
	if import_closure.Reaches(second, secondRoot, second.GetSourceFile(root+"/One.ts")) ||
		!import_closure.Reaches(second, secondRoot, second.GetSourceFile(root+"/Two.ts")) {
		test.Error("in the second program Root.ts reaches what the first program's Barrel.ts leads to, not its own")
	}
}
