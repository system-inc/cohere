package program_test

import (
	"encoding/hex"
	"maps"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// heldTypeFingerprints are the type fingerprints of the files TestTypeFingerprintsHoldByteForByte builds, by path.
var heldTypeFingerprints = map[string]string{
	"/project/First.ts":         "9c657825e803fbc7e0d2ff3c835ccdcfa5275889804f69b5579357fb7e532e19",
	"/project/Global.ts":        "e0770ddb21a70d595493e9837ee8ca7536df88693489afd4394ba893750fc8b6",
	"/project/Library.d.ts":     "f1379a7610ed30a89282173f23617fe40e403b6407805c36bc04a815ece150eb",
	"/project/Mike.ts":          "b5ab777f6f2f72d50f193d9f0da30691bb45dbe5cfa862372c19122a2ed86baf",
	"/project/Missing.ts":       "daa31f5d84b60a00c5c01f4f0cf2879f3ad0134b3120c77e6169b8521359c85c",
	"/project/Referring.ts":     "d2f4bc7cfb3cef5fad2bc082973d8fa55ee49a1a058b6b41eda35108024de6fe",
	"/project/UsesInstalled.ts": "415a975b6119ebac0c4325102921103f7b9ffce123b7592265f3f62f795b61fa",
	"/project/UsesKit.ts":       "a9057e92467a86e4d4e3d75e3962e82615743e6fadcdddac3bba233e0fe8279c",
	"/project/Zulu.ts":          "b5ab777f6f2f72d50f193d9f0da30691bb45dbe5cfa862372c19122a2ed86baf",
	"/project/common/Kit.ts":    "2f9ff24825fb658bc33db9a6106a5d2b3f008f397dc76a5572899f1785afc14f",
}

// The type fingerprint of a file is the same bytes from one build of cohere to the next, so a change to the code that
// computes it, which means to change nothing, is shown to. A finding recorded under one is replayed under it, and one
// that moved unmeant costs every house a cold run. A change that means to move them writes the new ones here.
//
// The project holds each fact a fingerprint takes from the program rather than from a text: a module format a
// package.json sets, an import that resolves to nothing, a type reference, an installed file, a global, an import cycle
// and two modules in the order a third loads them. It declares the library's types itself, so TypeScript's own library
// is not among them and a new version of it moves nothing.
func TestTypeFingerprintsHoldByteForByte(test *testing.T) {
	test.Parallel()
	const root = "/project"
	files := map[string]string{
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "noLib": true, "noEmit": true, "target": "ES2022", ` +
			`"module": "NodeNext", "moduleResolution": "NodeNext", "types": [] }, "include": ["**/*.ts"] }`,
		"package.json": `{ "name": "fixture", "type": "module" }`,
		"Library.d.ts": "interface Array<T> {}\ninterface Boolean {}\ninterface CallableFunction {}\n" +
			"interface Function {}\ninterface IArguments {}\ninterface NewableFunction {}\ninterface Number {}\n" +
			"interface Object {}\ninterface RegExp {}\ninterface String {}\n",
		"First.ts":            "import './Zulu.js';\nimport './Mike.js';\n",
		"Mike.ts":             "import type { Z } from './Zulu.js';\nexport type M = Z | 1;\n",
		"Zulu.ts":             "import type { M } from './Mike.js';\nexport type Z = { mike: M };\n",
		"Missing.ts":          "import type { A } from './Nowhere.js';\nexport type B = A;\n",
		"Referring.ts":        "/// <reference types=\"ambient\" />\nexport type C = Ambient;\n",
		"Global.ts":           "import type { M } from './Mike.js';\ndeclare global { type Shared = M }\n",
		"common/package.json": `{ "type": "commonjs" }`,
		"common/Kit.ts":       "declare const kit: { a: 1 };\nexport default kit;\n",
		"UsesKit.ts":          "import kit from './common/Kit.js';\nexport const held = kit;\n",
		"UsesInstalled.ts":    "import type { I } from 'installed';\nexport type J = I;\n",
		"node_modules/installed/package.json": `{ "name": "installed", "version": "1.0.0", ` +
			`"types": "index.d.ts" }`,
		"node_modules/installed/index.d.ts": "export type I = 1;\n",
		"node_modules/@types/ambient/package.json": `{ "name": "@types/ambient", "version": "1.0.0", ` +
			`"types": "index.d.ts" }`,
		"node_modules/@types/ambient/index.d.ts": "interface Ambient { a: 1 }\n",
	}
	held := map[string]string{}
	for name, text := range files {
		held[root+"/"+name] = text
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: root + "/tsconfig.json",
		CurrentDirectory:      root,
		FileSystem:            program.NewMemoryFileSystem(held),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	fingerprints := map[string]string{}
	for path, fingerprint := range graph.TypeFingerprints() {
		fingerprints[string(path)] = hex.EncodeToString(fingerprint[:])
	}
	if !maps.Equal(fingerprints, heldTypeFingerprints) {
		for _, path := range slices.Sorted(maps.Keys(fingerprints)) {
			test.Logf("%q: %q,", path, fingerprints[path])
		}
		test.Error("the type fingerprints are the ones above, not the ones held")
	}
}
