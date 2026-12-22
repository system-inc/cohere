package go_language

import (
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
)

// findingsAccountRecord is settled as the lint record writes it.
func findingsAccountRecord(settled findings_account.Settlement) *contract.FindingsAccount {
	record := &contract.FindingsAccount{Made: settled.Made, Taken: settled.Taken, Printed: settled.Printed,
		Dropped: make(map[string]int, len(settled.Dropped))}
	for reason, count := range settled.Dropped {
		record.Dropped[string(reason)] = count
	}
	for _, each := range settled.Unaccounted {
		record.Unaccounted = append(record.Unaccounted,
			contract.UnaccountedFindings{Rule: each.Rule, File: each.File, Count: each.Count})
	}
	return record
}
