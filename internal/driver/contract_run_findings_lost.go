package driver

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/contract"
)

// noFindingsAccount is what a Go run that linted says when its child gave no account of its findings: nothing says
// whether one was lost, so it never reads as none was.
const noFindingsAccount = "no account of what became of the findings"

// findingPlacesNamed is how many of the places whose findings don't add up the footer names before it counts the rest.
// The account names every one.
const findingPlacesNamed = 2

// acceptFindingsAccount keeps the lint record's account of its findings (#p34jyy2), and refuses one that contradicts
// itself or the record it came in: an account whose sides don't add up with what it calls unaccounted, one that
// printed another number of findings than the record counts, whose own count the finding records were held to, or one
// that calls a place unaccounted by nothing. Each unaccounted place is printed by its rule and whole path.
func (run *contractRun) acceptFindingsAccount(record *contractLintRecord) error {
	account := record.FindingsAccount
	if account == nil {
		return nil
	}
	out := account.Printed
	for _, count := range account.Dropped {
		out += count
	}
	for _, each := range account.Unaccounted {
		if each.Count == 0 {
			return fmt.Errorf("the lint record's findings account names %s in %s as unaccounted by none", each.Rule,
				each.File)
		}
		out += each.Count
	}
	if came := account.Made + account.Taken; out != came {
		return fmt.Errorf("the lint record's findings account has %d findings made and taken, and accounts for %d",
			came, out)
	}
	if account.Printed != record.Findings {
		return fmt.Errorf("the lint record counts %d findings, and its findings account printed %d", record.Findings,
			account.Printed)
	}
	run.findingsAccount = account
	for _, each := range account.Unaccounted {
		fmt.Fprintf(accountOutput(run.invocation, run.out), "  lint: %s\n", unaccountedSentence(each))
	}
	return nil
}

// unaccountedSentence is one place whose findings don't add up, whole, for the account.
func unaccountedSentence(each contract.UnaccountedFindings) string {
	if each.Count < 0 {
		return fmt.Sprintf("counted %s of %s in %s more than the rule made",
			counted(-each.Count, "finding", "findings"), each.Rule, each.File)
	}
	return fmt.Sprintf("lost %s of %s in %s", counted(each.Count, "finding", "findings"), each.Rule, each.File)
}

// findingsNotAccountedFor is why a Go run that linted never counts as complete for what became of its findings: its
// child gave no account of them, or gave one that doesn't add up. Empty for a run whose every finding is accounted
// for, one whose lint phase did not run, and one of a child that keeps no account
// (contractLanguage.AccountsForFindings).
func (run *contractRun) findingsNotAccountedFor() string {
	if !run.language.AccountsForFindings || !run.linted {
		return ""
	}
	if run.findingsAccount == nil {
		return run.language.programName() + " gave " + noFindingsAccount
	}
	if len(run.findingsAccount.Unaccounted) == 0 {
		return ""
	}
	return strings.Join(findingsLostSegments(run.findingsAccount.Unaccounted), ", and ")
}

// findingsLostSegments is what the footer says of the places whose findings don't add up, a sentence for the findings
// lost and one for those counted twice, each naming the first places and counting the findings of the rest:
//
//	3 findings lost: cohere-go/asmdecl in a_arm64.s and 2 more
//	4 findings lost: cohere-go/asmdecl in a_arm64.s (2), cohere-go/printf in b.go and 1 more
//	1 finding counted twice: cohere-go/printf in b.go
func findingsLostSegments(unaccounted []contract.UnaccountedFindings) []string {
	var lost []contract.UnaccountedFindings
	var twice []contract.UnaccountedFindings
	for _, each := range unaccounted {
		if each.Count < 0 {
			each.Count = -each.Count
			twice = append(twice, each)
			continue
		}
		lost = append(lost, each)
	}
	var segments []string
	for _, side := range []struct {
		places []contract.UnaccountedFindings
		said   string
	}{{lost, "lost"}, {twice, "counted twice"}} {
		if len(side.places) == 0 {
			continue
		}
		findings, unnamed := 0, 0
		var named []string
		for index, each := range side.places {
			findings += each.Count
			if index >= findingPlacesNamed {
				unnamed += each.Count
				continue
			}
			place := each.Rule + " in " + filepath.Base(each.File)
			if each.Count > 1 {
				place += fmt.Sprintf(" (%d)", each.Count)
			}
			named = append(named, place)
		}
		segment := counted(findings, "finding", "findings") + " " + side.said + ": " + strings.Join(named, ", ")
		if unnamed > 0 {
			segment += fmt.Sprintf(" and %d more", unnamed)
		}
		segments = append(segments, segment)
	}
	return segments
}
