package main

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/system-inc/steward-go/steward"
)

// typeScriptShimsProgram is the program that writes the shims of TypeScript's Go internals under
// libraries/typescript_shim, one directory for each package it shims.
const typeScriptShimsProgram = "./internal/typescript_language/tools/generate_shims"

// typeScriptShimsGenerator writes the shim of each package generate_shims shims: shim.go, or shim_part_<n>.go from 1
// when the shim is longer than a file may be. Each is owned by name, since every shim directory also holds go.mod,
// go.sum and files written by hand, and libraries/typescript_shim holds hand-written shim.go files of its own.
var typeScriptShimsGenerator = typeScriptShimsGeneratorOwning([]string{
	"libraries/typescript_shim/ast/shim_part_1.go",
	"libraries/typescript_shim/ast/shim_part_2.go",
	"libraries/typescript_shim/bundled/shim.go",
	"libraries/typescript_shim/checker/shim.go",
	"libraries/typescript_shim/compiler/shim.go",
	"libraries/typescript_shim/core/shim.go",
	"libraries/typescript_shim/scanner/shim.go",
	"libraries/typescript_shim/tsoptions/shim.go",
	"libraries/typescript_shim/tspath/shim.go",
	"libraries/typescript_shim/vfs/cachedvfs/shim.go",
	"libraries/typescript_shim/vfs/osvfs/shim.go",
	"libraries/typescript_shim/vfs/shim.go",
})

// typeScriptShimsGeneratorOwning is the shims' generator owning owns, built by hand rather than by goRunGenerator for
// two reasons. The program reads no flags, so `-check` would write the tree rather than judge it, and the generator
// has no Check. And how many parts a shim is split into follows its length, so the program can write a part no name in
// Owns holds, which generate would never read back. Its RunTool lists every shim file in each directory Owns names
// once the program has run, and fails the generator naming any that Owns doesn't, so a new part is said rather than
// left in the tree unseen. A part the program no longer writes it removes itself, and generate finds it stale.
func typeScriptShimsGeneratorOwning(owns []string) steward.Generator {
	return steward.Generator{
		Name:    "typescript_shims",
		Owns:    owns,
		InPlace: &steward.Tool{Name: "go", Arguments: []string{"run", typeScriptShimsProgram}},
		Rerun:   "go run ./command/steward exec -- go run " + typeScriptShimsProgram,
		RunTool: func(stepContext *steward.Context, tool steward.Tool) (steward.ToolResult, error) {
			result, runError := stepContext.RunTool(tool)
			if runError != nil || result.Failed() {
				return result, runError
			}
			unowned, listError := unownedShimFiles(stepContext, owns)
			if listError != nil {
				return result, listError
			}
			if len(unowned) > 0 {
				return result, &steward.GeneratorFailure{
					Message: fmt.Sprintf("%s left shim files its generator doesn't own, so generate would never "+
						"read them back; name each in command/steward/generate_typescript_shims.go",
						typeScriptShimsProgram),
					Lines: unowned,
				}
			}
			return result, nil
		},
	}
}

// unownedShimFiles are the shim files, shim.go and shim_part_<n>.go, that each directory owns names holds and owns
// doesn't, in lexical order. They are listed with find run through the Context, so they are read from the tree the
// program ran in, which is a scratch tree rather than the project's root when the generator is judged without a Check.
func unownedShimFiles(stepContext *steward.Context, owns []string) ([]string, error) {
	directories := []string{}
	for _, owned := range owns {
		if directory := path.Dir(owned); !slices.Contains(directories, directory) {
			directories = append(directories, directory)
		}
	}
	var listed bytes.Buffer
	arguments := append(slices.Clone(directories), "-maxdepth", "1", "-type", "f",
		"(", "-name", "shim.go", "-o", "-name", "shim_part_*.go", ")")
	result, findError := stepContext.RunTool(steward.Tool{Name: "find", Arguments: arguments, StandardOutput: &listed})
	if findError != nil {
		return nil, findError
	}
	if result.Failed() {
		return nil, &steward.GeneratorFailure{
			Message: fmt.Sprintf("find exited %d listing the shim files", result.ExitCode),
			Lines:   result.Lines(),
		}
	}
	unowned := []string{}
	for line := range strings.Lines(listed.String()) {
		if file := strings.TrimSpace(line); file != "" && !slices.Contains(owns, file) {
			unowned = append(unowned, file)
		}
	}
	slices.Sort(unowned)
	return unowned, nil
}
