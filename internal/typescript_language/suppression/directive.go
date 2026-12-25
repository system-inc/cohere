package suppression

// Directive is one suppression comment, resolved to the lines and rules it covers.
type Directive struct {
	Kind Kind

	// Rules are the rule names the comment named. Empty means it named none, which silences
	// everything in its scope: a blanket, and the shape most worth being able to count.
	Rules []string

	// Reason is the text after ` -- `, trimmed. Empty means the author did not say why.
	Reason string

	// Line is the zero-based line the comment starts on.
	Line int

	// StartLine and EndLine are the inclusive zero-based line span this directive covers. A range's runs to the end
	// of the file, and the enables below it end it sooner, each for the rules it names.
	StartLine int
	EndLine   int

	// rangeStart and enables are a range's alone: the first offset it covers, and the enables after it. See
	// directive_range.go.
	rangeStart int
	enables    []enableSpan

	// Position and End are the comment's own byte range, so an unused directive can be reported where it
	// actually sits rather than at the finding it failed to silence.
	Position int
	End      int

	// applied counts the findings this directive actually withheld.
	applied int

	// appliedRules records the registry names whose findings this comment withheld.
	appliedRules map[string]bool

	// spelling is what this directive's names may name a rule by besides its registered name (SetSpelling).
	spelling Spelling
}

// HasReason is whether the author said why.
func (directive *Directive) HasReason() bool {
	return directive.Reason != ""
}

// Covers is whether this directive applies to ruleName on a zero-based line, or, for a range, on any part of it.
//
// It is for a caller that knows a line and no place in it. SuppressedBy judges a finding by where it starts.
//
// A directive naming no rules covers every rule; one naming rules covers only those, each named by its
// registered name or a spelling of it the index was given (SetSpelling): a declared alias such as Nexus's
// `nexus/require-await` for core `require-await`, or a key the configuration resolves onto the rule.
func (directive *Directive) Covers(ruleName string, line int) bool {
	if line < directive.StartLine || line > directive.EndLine || !directive.Names(ruleName) {
		return false
	}
	return !directive.endsFor(ruleName, func(enable enableSpan) bool { return enable.line < line })
}

// Names is whether this directive could silence ruleName on some line: it names that rule, or names none.
func (directive *Directive) Names(ruleName string) bool {
	if len(directive.Rules) == 0 {
		return true
	}
	for _, named := range directive.Rules {
		if NamesRule(directive.spelling, named, ruleName) {
			return true
		}
	}
	return false
}

// Withheld is whether this directive silenced a finding of ruleName, or any finding at all for one that names no rule.
func (directive *Directive) Withheld(ruleName string) bool {
	if len(directive.Rules) == 0 {
		return directive.applied > 0
	}
	return directive.appliedRules[ruleName]
}

// Spells reports whether a name, read with this directive's spelling, names ruleName.
func (directive *Directive) Spells(named string, ruleName string) bool {
	return NamesRule(directive.spelling, named, ruleName)
}

// AppliedTo reports whether this directive withheld a finding for the named rule, resolving
// its spelling just as Covers does. A live name must survive removal of a dead sibling name.
func (directive *Directive) AppliedTo(named string) bool {
	for registered := range directive.appliedRules {
		if NamesRule(directive.spelling, named, registered) {
			return true
		}
	}
	return false
}
