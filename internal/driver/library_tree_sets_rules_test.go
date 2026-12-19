//go:build cohere_rules

package driver

import (
	"strings"
	"testing"
)

// structureTailwindStylesheet is Structure's own stylesheet at the root of its repository, declaring a utility no
// framework holds, so a class read as known there was read from it rather than from Tailwind's default theme.
const structureTailwindStylesheet = `@import "tailwindcss";

@utility structure-card {
    display: grid;
}
`

// Structure's own repository, recognized by its tree, has its Tailwind rules read Structure's own stylesheet,
// source/theme/styles/global.css, which structure-library's settings name: they run on a Structure file rather than
// skipping it, a class Structure's stylesheet declares is known, and one no stylesheet declares is reported (#c8hbhd2).
func TestStructuresOwnRepositoryReadsItsTailwindClassesFromItsOwnStylesheet(test *testing.T) {
	test.Parallel()
	root := zeroConfigTailwindProject(test, map[string]string{
		"source/services/network/NetworkService.ts": "export class NetworkService {}\n",
		"source/theme/styles/global.css":            structureTailwindStylesheet,
		// structure-library's settings read a variable whose name ends in className as a class list.
		"source/components/Card.ts": "export const cardClassName = 'structure-card not-a-real-class-xyz';\n",
	})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--no-cache", "--verbose")
	requireSetsLine(test, output, "sets: extends cohere:system-inc/structure-library, since "+
		"source/services/network/NetworkService.ts exports NetworkService and source/components and source/theme "+
		"are directories, and there is no Cohere.ts")
	if !strings.Contains(output, `The class "not-a-real-class-xyz" is not one Tailwind knows`) {
		test.Fatalf("a class no stylesheet declares went unreported on Structure's own file:\n%s", output)
	}
	if strings.Contains(output, `The class "structure-card"`) {
		test.Fatalf("a class Structure's own stylesheet declares was reported, so its stylesheet was not read:\n%s",
			output)
	}
	for _, skip := range []string{"no Tailwind entry point is configured", "tailwindcss does not resolve"} {
		if strings.Contains(output, skip) {
			test.Fatalf("the Tailwind rules skipped Structure's file, %q:\n%s", skip, output)
		}
	}
}
