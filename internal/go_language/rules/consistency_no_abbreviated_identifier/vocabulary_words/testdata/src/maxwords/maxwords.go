// Package maxwords declares `max` and `min` between two words and as a prefix, beside net/http's Cookie.MaxAge and the
// built-in max, which are Go's spellings, and words that open with the same letters.
package maxwords

import "net/http"

func getMaxAgeInMilliseconds() http.Cookie { // want `Identifier "getMaxAgeInMilliseconds" abbreviates "Max"\. Use "getMaximumAgeInMilliseconds"\.`
	return http.Cookie{MaxAge: max(60, 1)}
}

func minValueOf(values []int) int { // want `Identifier "minValueOf" should not be abbreviated\. Use "minimumValueOf"\.`
	return min(values[0], 0)
}

// Full words that open with `max`'s or `min`'s letters are no abbreviation.
type session struct {
	maximumAge    int
	readMinutes   int
	isAdminPanel  bool
	minimumLength int
}
