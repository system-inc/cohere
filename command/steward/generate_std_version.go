package main

import "github.com/system-inc/steward-go/steward"

// stdVersionProgram is the program that writes std_version's table, run from the root.
const stdVersionProgram = "./internal/go_language/rules/vet/std_version/tools/generate_symbols"

// stdVersionGenerator writes std_version's table of the standard library's symbols from the toolchain's
// `$GOROOT/api/go1.*.txt`: its parts and the file that joins them, each owned by name, since the package's directory
// also holds the analyzer and its tests, which are written by hand. It is built here rather than with goRunGenerator
// because its program takes no -check, so it has no Check, and verify judges it by running the program in a scratch
// tree laid from the candidate.
//
// The number of parts follows the toolchain's API, so a run can write one more part or one fewer. Either moves
// symbols_generated.go, which names every part and is owned, so generate fails on its drift. A part the program stops
// writing it removes, and that owned file is no longer made. TestTheStdVersionGeneratorOwnsTheCommittedTable holds
// Owns to the table's committed files, and TestTheCommittedTableIsTheToolchainsTable beside the program holds those
// files to exactly what it writes, so a change in the count fails one or the other until Owns names every part.
var stdVersionGenerator = steward.Generator{
	Name: "std_version",
	Owns: []string{
		"internal/go_language/rules/vet/std_version/symbols_generated.go",
		"internal/go_language/rules/vet/std_version/symbols_part_1_generated.go",
		"internal/go_language/rules/vet/std_version/symbols_part_2_generated.go",
		"internal/go_language/rules/vet/std_version/symbols_part_3_generated.go",
		"internal/go_language/rules/vet/std_version/symbols_part_4_generated.go",
		"internal/go_language/rules/vet/std_version/symbols_part_5_generated.go",
	},
	InPlace: &steward.Tool{Name: "go", Arguments: []string{"run", stdVersionProgram}},
	Rerun:   "go run ./command/steward exec -- go run " + stdVersionProgram,
}
