package program

import (
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// RuleSpelling is what a directive in a file may name a registered rule by besides its own name
// (suppression.Spelling), and nothing else (#gkw218q):
//   - an alias the rule declares, from aliases (Graph.RuleAliases), such as Nexus's `nexus/require-await` for
//     core `require-await`, which one directive must name in both linters (#004vj72);
//   - a key the file's configuration configures the rule through, as `@typescript-eslint/require-await`
//     configures core `require-await` where no key names it exactly (#hprjh4s), so an ESLint repository's
//     directives silence what its config turned on under that name.
//
// Any other plugin prefix is no spelling of the rule, so `structure/require-await` silences nothing, and
// reportUnknownRuleReferences says what it is.
func RuleSpelling(aliases map[string]string, resolution settings.Resolved) suppression.Spelling {
	return func(named string, ruleName string) bool {
		if aliases[named] == ruleName {
			return true
		}
		// Asked only of a name that could be a key reaching the rule, since the resolution's answer walks its
		// keys, and only a rule's own spelling with a plugin prefix can be.
		if !settings.KeyReachesRule(named, ruleName) {
			return false
		}
		return resolution.RuleAliases([]string{ruleName})[named] == ruleName
	}
}
