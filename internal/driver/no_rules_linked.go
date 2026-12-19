package driver

import (
	"errors"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// refuseNoRulesLinked is the run's answer when the catalog holds no TypeScript rule. A run over no rules lints
// nothing and says nothing was wrong, which is indistinguishable from a clean tree, and the config loader would only
// say a set names a rule nobody answers to. The driver links no rule itself, so a binary that runs it carries them in
// by importing every_rule, and one that forgot is told so before anything is read.
func refuseNoRulesLinked(catalog []rule.Entry) error {
	if len(catalog) > 0 {
		return nil
	}
	return errors.New("no TypeScript rule is linked into this binary, and a binary that runs the driver imports " +
		"internal/typescript_language/every_rule")
}
