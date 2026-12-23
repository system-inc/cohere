package program_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/program_facts"
)

// Every file an import or a type reference reaches is one its program lists, so each has a place in the load order
// (program_facts.LoadOrder.Place) and an edge in the type graph. A file with neither would leave a fingerprint
// without a sign, and a cached run could replay a stale clean.
//
// A package installed twice at one version is where an import names a file the program doesn't list: the compiler keeps
// the first copy it loads and answers it for both paths. So the fixture holds two such packages, one imported and one
// named by a type reference, and the test first holds that the second copy of each was named and dropped, without which
// it would show nothing.
func TestEveryFileAnImportReachesIsOneItsProgramLists(test *testing.T) {
	test.Parallel()
	const root = "/project/"
	const installed = root + "node_modules/"
	held := map[string]string{
		root + "tsconfig.json": `{ "compilerOptions": { "strict": true, "noLib": true, "noEmit": true, ` +
			`"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler", "types": [] }, ` +
			`"files": ["Library.d.ts", "Root.ts"] }`,
		root + "Library.d.ts": "interface Array<T> {}\ninterface Boolean {}\ninterface CallableFunction {}\n" +
			"interface Function {}\ninterface IArguments {}\ninterface NewableFunction {}\ninterface Number {}\n" +
			"interface Object {}\ninterface RegExp {}\ninterface String {}\n",
		root + "Root.ts": "import type { Used as First } from 'first';\n" +
			"import type { Used as Second } from 'second';\nexport type Both = First | Second;\n",
	}
	for _, user := range []string{"first", "second"} {
		folder := installed + user + "/"
		held[folder+"package.json"] = `{ "name": "` + user + `", "version": "1.0.0", "types": "index.d.ts" }`
		held[folder+"index.d.ts"] = "/// <reference types=\"ambient\" />\nimport type { Shared } from 'shared';\n" +
			"export type Used = Shared | Ambient;\n"
		shared, ambient := folder+"node_modules/shared/", folder+"node_modules/@types/ambient/"
		held[shared+"package.json"] = `{ "name": "shared", "version": "1.0.0", "types": "index.d.ts" }`
		held[shared+"index.d.ts"] = "export interface Shared { a: 1 }\n"
		held[ambient+"package.json"] = `{ "name": "@types/ambient", "version": "1.0.0", "types": "index.d.ts" }`
		held[ambient+"index.d.ts"] = "interface Ambient { b: 1 }\n"
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: root + "tsconfig.json",
		CurrentDirectory:      "/project",
		FileSystem:            program.NewMemoryFileSystem(held),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}

	listed := map[tspath.PathKey]bool{}
	for _, file := range graph.Program.GetSourceFiles() {
		listed[file.PathKey()] = true
	}
	dropped := map[string]bool{}
	for _, resolutions := range graph.Program.GetResolvedModules() {
		for _, resolution := range resolutions {
			if !listed[graph.Program.PathKeyForFileName(resolution.ResolvedFileName)] {
				dropped[resolution.ResolvedFileName.AsString()] = true
			}
		}
	}
	for _, references := range graph.Program.GetResolvedTypeReferenceDirectives() {
		for _, reference := range references {
			if !listed[graph.Program.PathKeyForFileName(reference.ResolvedFileName)] {
				dropped[reference.ResolvedFileName.AsString()] = true
			}
		}
	}
	const ambientCopy = "/node_modules/@types/ambient/index.d.ts"
	const sharedCopy = "/node_modules/shared/index.d.ts"
	wantDropped := []string{installed + "second" + ambientCopy, installed + "second" + sharedCopy}
	if got := slices.Sorted(maps.Keys(dropped)); !slices.Equal(got, wantDropped) {
		test.Fatalf("the imports name %q, which the program doesn't list, want %q: the compiler no longer folds the "+
			"two copies as this test needs", got, wantDropped)
	}

	for path := range listed {
		_, reached := program_facts.FileResolutions(graph.Program, path, func(path string) string { return path })
		for _, target := range reached {
			if !listed[target] {
				test.Errorf("%s reaches %s, which the program doesn't list", path, target)
			}
		}
		// The second copy's importer reaches the first copy, rather than nothing.
		if path != installed+"second/index.d.ts" {
			continue
		}
		slices.Sort(reached)
		want := []tspath.PathKey{installed + "first" + ambientCopy, installed + "first" + sharedCopy}
		if !slices.Equal(reached, want) {
			test.Errorf("%s reaches %q, want the copies the program kept, %q", path, reached, want)
		}
	}
}
