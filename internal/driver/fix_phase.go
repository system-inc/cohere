package driver

import (
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fixPhase is what the parts of one fix phase hand each other. It ends with the phase, so nothing it holds, the program
// from before a rebuild among it, is in memory beside the phases after it.
type fixPhase struct {
	// formatLeftOut is why nothing was formatted, when the run was told to leave formatting out.
	formatLeftOut string
	// record is which bytes cohere has already seen formatted. Every formatting run adds to it, and the default scope
	// is read from it. See format_record.go.
	record *formatRecord
	// recordUniverse is every file the default scope was drawn from, so the record can drop entries outside it. Nil for
	// a narrower scope, which says nothing about the files it did not look at.
	recordUniverse []string
	// scope is what the run may format, once scopeDrawn. The format phase gets its own universe, and this is where the
	// two narrowings part: a proposed fix comes from a rule that ran over the program, so its candidate must be in the
	// program, and a format candidate comes from the disk. Intersecting that with the type graph is what made css,
	// markdown, json and yaml invisible, since a tsconfig enumerates TypeScript by construction.
	scope      formatScope
	scopeDrawn bool
	formatting *formatClock

	// nestedPass is whether the submodules are formatted too, and nestedCheck their answer on a run that writes
	// nothing.
	nestedPass  bool
	nestedCheck <-chan nestedCheckResult

	// fixFiles and fixRules are what the first round walks. Neither is there while fixesHeld, since an input the
	// program was told to load is missing.
	fixFiles  []*ast.SourceFile
	fixRules  []rule.Entry
	fixesHeld bool

	writeRoot  write_root.WriteRoot
	rebuilding programRebuild
	outcome    fixOutcome
	fixed      fixedProgram
	fixSummary edit.Summary
	// filesChanged is how many files the phase wrote, and writtenSince those of them the program doesn't have.
	filesChanged int
	writtenSince int
	fixStart     time.Time
	fixDuration  time.Duration
}
