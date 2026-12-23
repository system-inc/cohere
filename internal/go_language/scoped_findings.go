package go_language

import (
	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
)

// scopedFindings are one check's findings in the files the run writes for, in order, before any //cohere:ignore
// comment, with the check's account of every finding, those left out here among them.
type scopedFindings struct {
	found   []check.Finding
	account *findings_account.Account
}

// scopeFindings is result's findings in the files inScope answers true of, each other dropped for the reason
// outOfScope gives its file, or for none, when the account names it as lost unless it knows the file by name (#p34jyy2,
// findings_account.Account.Settle). The account is a new one, since
// the host's result is scoped once for its own pass and once for the merge, and each counts its own drops.
func scopeFindings(
	result *check.Result,
	inScope func(file string) bool,
	outOfScope func(file string) findings_account.Reason,
) scopedFindings {
	scoped := scopedFindings{found: make([]check.Finding, 0, len(result.Findings)), account: findings_account.New()}
	scoped.account.Join(result.Account)
	for _, each := range result.Findings {
		if inScope(each.File) {
			scoped.found = append(scoped.found, each)
			continue
		}
		scoped.account.Dropped(outOfScope(each.File), each.Rule, each.File, 1)
	}
	return scoped
}
