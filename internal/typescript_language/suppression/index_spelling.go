package suppression

// Spelling answers whether a rule name a directive wrote names a registered rule by a spelling other than the
// rule's own: an alias the rule declares (rule.Rule.Aliases), or a key the file's configuration resolves onto it
// (#hprjh4s). Nil answers no to every name, so a directive names a rule only by its registered name.
//
// A name is never matched by its shape alone. `<anything>/require-await` once silenced core `require-await`,
// since any plugin prefix on a `/` boundary qualified the core name, so a mistyped or invented prefix silenced a
// real rule and nothing reported it (#gkw218q). Only the registry and the configuration know which spellings
// are real, so the index is told rather than guessing.
type Spelling func(named string, ruleName string) bool

// SetSpelling gives every directive in the index the spellings it may name a rule by besides the rule's own. Set
// once, after Build and before any finding is filtered, by the caller that knows the registry and the file's
// configuration.
func (suppressionIndex *Index) SetSpelling(spelling Spelling) {
	if suppressionIndex == nil {
		return
	}
	for _, directive := range suppressionIndex.directives {
		directive.spelling = spelling
	}
}

// NamesRule reports whether a name a directive wrote names ruleName: the same name, or a spelling of it.
func NamesRule(spelling Spelling, named string, ruleName string) bool {
	return named == ruleName || spelling != nil && spelling(named, ruleName)
}
