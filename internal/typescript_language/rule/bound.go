package rule

import "crypto/sha256"

// Bound is a rule with its options decided, ready to run on files.
type Bound struct {
	Traits

	// Run is the rule's Run with its options already handed in.
	Run func(ruleContext Context) Listeners

	// ProgramFingerprint is the rule's ProgramFingerprint with its options already handed in, and nil when the
	// rule declares none (Traits.HasProgramFingerprint is false).
	ProgramFingerprint func(program Program) [sha256.Size]byte

	// AnswerKept is the rule's AnswerKept with its options already handed in, and nil when the rule declares none
	// (Traits.KeepsParts is false).
	AnswerKept func(ruleContext Context, asked []byte) (digest [sha256.Size]byte, isAnswered bool)

	// options is the Given that Run and ProgramFingerprint are closed over, kept to be compared (HasOptionsOf) and
	// never handed out, so no caller reads a rule's options past their type. Nil for a Bound that Bind did not make.
	options boundOptions
}

// boundOptions is a Given whatever its options' type, as far as a Bound uses it.
type boundOptions interface {
	// equals is whether other is a Given of the same options type holding an equal value.
	equals(other boundOptions) bool
	// text spells the options' type and value (Bound.OptionsText).
	text() string
}

// HasOptionsOf is whether bound and other are one rule under options that decoded to equal values, so that everything
// the two closed over is the same and either stands in for the other. Two that can't be told equal are different:
// options holding a function, and a Bound that Bind did not make.
func (bound Bound) HasOptionsOf(other Bound) bool {
	return bound.Name == other.Name && bound.options != nil && bound.options.equals(other.options)
}

// OptionsText spells the options bound was made with, as they decoded: everything a rule reads of its settings,
// whatever a decoder made it from. Two with one text hold equal values. Options that hold a pointer, which a
// fingerprinted rule's never do, are spelled by its address, so no other run's text is equal. Empty for a Bound that
// Bind did not make.
func (bound Bound) OptionsText() string {
	if bound.options == nil {
		return ""
	}
	return bound.options.text()
}

// Bind is the rule with its options decided: Run and ProgramFingerprint closed over options, so the walk hands
// a file to Bound.Run and never sees the options' type. The framework binds through an Entry; a test harness
// holding the Rule itself binds it here.
func Bind[Options any](subject Rule[Options], options Given[Options]) Bound {
	bound := Bound{
		Traits:  traitsOf(subject),
		options: options,
		Run: func(ruleContext Context) Listeners {
			return subject.Run(ruleContext, options)
		},
	}
	if subject.ProgramFingerprint != nil {
		bound.ProgramFingerprint = func(program Program) [sha256.Size]byte {
			return subject.ProgramFingerprint(program, options)
		}
	}
	if subject.AnswerKept != nil {
		bound.AnswerKept = func(ruleContext Context, asked []byte) ([sha256.Size]byte, bool) {
			return subject.AnswerKept(ruleContext, options, asked)
		}
	}
	return bound
}
