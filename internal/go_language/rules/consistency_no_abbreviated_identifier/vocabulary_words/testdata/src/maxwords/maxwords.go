// Package maxwords declares `max` and `min` between two words and as a prefix, beside net/http's Cookie.MaxAge and the
// built-in max, which are Go's spellings, and words that open with the same letters.
package maxwords

import "net/http"

func getMaxAgeInMilliseconds() http.Cookie { // want `Identifier "getMaxAgeInMilliseconds" abbreviates "Max"\. Use "getMaximumAgeInMilliseconds"\.`
	return http.Cookie{MaxAge: max(60, 1)}
}

func minValueOf(values []int) int { // want `Identifier "minValueOf" should not be abbreviated\. Use "minimumValueOf" or "minutesValueOf", whichever it means\.`
	return min(values[0], 0)
}

// A product function can't borrow a rule's name, max-lines' here: only a test function in a _test.go file is read for
// one, so this is judged whole.
func TestMaxLinesOptions() {} // want `Identifier "TestMaxLinesOptions" abbreviates "Max"\. Use "TestMaximumLinesOptions"\.`

// Full words that open with `max`'s or `min`'s letters are no abbreviation.
type session struct {
	maximumAge           int
	readMinutes          int
	isAdministratorPanel bool
	minimumLength        int
}
