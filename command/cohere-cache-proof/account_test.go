package main

import "testing"

// TestLintIsReachedOnlyWhereASummarySaysSo: a summary that names no phase proves nothing of lint, unless the run cache
// answered it whole, which names none by design.
func TestLintIsReachedOnlyWhereASummarySaysSo(test *testing.T) {
	test.Parallel()
	for summary, want := range map[string]bool{
		`,"phases":[{"name":"types","outcome":"ran"},{"name":"lint","outcome":"ran"}]`: true,
		`,"phases":[{"name":"lint","outcome":"not reached"}]`:                          false,
		``:                             false,
		`,"phases":"another shape"`:    false,
		`,"cache":{"replayed":true}`:   true,
		`,"cache":{"filesReplayed":3}`: false,
	} {
		if got := answerOf(test, summary).account.LintReached; got != want {
			test.Errorf("a summary holding %q reached lint: %t, want %t", summary, got, want)
		}
	}
}

// TestAFieldOfAnotherShapeIsComparedWhole: a field this command knows, held in a shape it doesn't, is compared as it
// was printed and never dropped with the account.
func TestAFieldOfAnotherShapeIsComparedWhole(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ cached, cold string }{
		{`,"phases":"one"`, `,"phases":"other"`},
		{`,"builds":{"visited":1}`, `,"builds":{"visited":2}`},
		{`,"builds":[1]`, `,"builds":[2]`},
		{`,"swift":"one"`, `,"swift":"other"`},
	} {
		if len(differences(answerOf(test, row.cached), answerOf(test, row.cold))) != 1 {
			test.Errorf("%s against %s wasn't said to differ", row.cached, row.cold)
		}
	}
}
