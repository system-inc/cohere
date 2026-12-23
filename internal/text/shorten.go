package text

import "unicode/utf8"

// Shorten is the longest start of value that is at most most bytes and ends on a whole character, so a message that
// quotes part of a longer text never ends in half of one. It is value itself when that fits.
func Shorten(value string, most int) string {
	if len(value) <= most {
		return value
	}
	cut := max(most, 0)
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}
