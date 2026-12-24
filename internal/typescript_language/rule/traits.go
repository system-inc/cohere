package rule

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// Traits is what a rule declares about itself apart from how it runs: the facts the walk, the findings cache,
// the coverage report and the docs read without running it. Each field means what the Rule field of the same
// name means, and traitsOf copies them, so the framework reads `subject.NeedsTypeChecker` off an Entry or a
// Bound without knowing the rule's options type. TestTraitsCarryEveryRuleField holds the two field lists equal.
type Traits struct {
	Name                    string
	Aliases                 []string
	NoListener              NoListenerKind
	NeedsTypeChecker        bool
	ProgramReads            ProgramRead
	TypeReach               TypeReach
	TypeReachReason         string
	ResolvesReactValueTypes bool
	Guards                  []string

	// HasProgramFingerprint is whether the rule declares a ProgramFingerprint, which the findings cache reads
	// before any options are decided.
	HasProgramFingerprint bool

	// KeepsParts is whether the rule declares AnswerKept, so the walk hands it what it kept (KeptParts).
	KeepsParts bool

	// FindsNothingIn is the rule's own, nil when it declares none (Rule.FindsNothingIn).
	FindsNothingIn func(sourceFile *ast.SourceFile) bool
}

// ReadsOtherFiles reports whether the rule judges a fact about files beyond the one it is handed, an importer, a
// reachable module, a sibling folder. Such a verdict is only as true as the program it is handed, so a runtime's
// partial program never runs it: the project's own program does.
func (traits Traits) ReadsOtherFiles() bool {
	return traits.ProgramReads&ReadsOtherFiles != 0
}
