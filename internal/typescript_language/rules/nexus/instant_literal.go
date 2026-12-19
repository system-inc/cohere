package nexus

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What nexus/correctness-require-instant reads of a literal to know its fix is exact: whether text names an instant the
// way Instant.fromRfc3339DateTime and the Date constructor read it alike, what number a numeric literal holds, and the
// text of the instant `Date.UTC` makes of literal parts.

// zonedDateTimePattern is an RFC 3339 date-time with its zone, as Instant.fromRfc3339DateTime holds one:
// `YYYY-MM-DDThh:mm:ss`, an optional fraction, then `Z` or an offset of hours and minutes, each field held to its range
// but the day to its month, which isZonedDateTimeText checks with the year in hand. Instant.fromRfc3339DateTime takes a
// lowercase `t` or `z` too and uppercases it, but the Date constructor's own format is written uppercase and an engine
// may read the lowercase another way, so only the uppercase spelling is fixed. A leap second, `60`, is no instant to
// either.
var zonedDateTimePattern = regexp.MustCompile(
	`^(\d{4})-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?` +
		`(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$`,
)

// isZonedDateTimeText says whether text is an RFC 3339 date-time that names its zone and a day its month has, so
// `new Date(text)` and `Instant.fromRfc3339DateTime(text)` make the same instant of it. Text with no zone means the
// host's wall clock to the Date constructor, and Instant.fromRfc3339DateTime refuses it.
func isZonedDateTimeText(text string) bool {
	match := zonedDateTimePattern.FindStringSubmatch(text)
	if match == nil {
		return false
	}
	year, _ := strconv.Atoi(match[1])  // Ignored: the pattern matched four digits, which always convert.
	month, _ := strconv.Atoi(match[2]) // Ignored: the pattern matched two digits, which always convert.
	day, _ := strconv.Atoi(match[3])   // Ignored: the pattern matched two digits, which always convert.
	return day <= daysInMonth(year, month)
}

// daysInMonth is how many days a month has in a year of the proleptic Gregorian calendar, which Date and Go's time
// both count by, month from 1.
func daysInMonth(year int, month int) int {
	return time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// numericLiteralValue is the number a numeric literal's text holds, the text the parser keeps for it, and false for
// text that isn't one.
func numericLiteralValue(text string) (float64, bool) {
	digits := strings.ReplaceAll(text, "_", "")
	if integer, integerError := strconv.ParseInt(digits, 0, 64); integerError == nil {
		return float64(integer), true
	}
	value, floatError := strconv.ParseFloat(digits, 64)
	if floatError != nil && !errors.Is(floatError, strconv.ErrRange) {
		return 0, false
	}
	// A literal past the largest double, `1e400`, is Infinity to JavaScript and an out-of-range error here.
	return value, true
}

// utcPartsLimits are the parts `Date.UTC` takes after the year, each with the least and the most it takes without
// rolling into the next: month counted from 0, day from 1 to its month's length (checked apart), hours, minutes,
// seconds and milliseconds.
var utcPartsLimits = []struct {
	least int
	most  int
}{
	{0, 11},
	{1, 31},
	{0, 23},
	{0, 59},
	{0, 59},
	{0, 999},
}

// utcInstantText is the instant `Date.UTC(parts...)` makes, written as the Date's own `toISOString` writes it,
// `2025-01-16T09:00:00.000Z`, which Instant.fromRfc3339DateTime reads back as the same instant, and why there is none
// where there isn't: two to seven parts, the most Date.UTC reads and the fewest this fix takes, every one an integer in
// its range, and a year from 100 to 9999. Date.UTC reads a year from 0 to 99 as one in the 1900s, rolls a part out of
// range into the next, and a year past 9999 is written with six digits RFC 3339 has no room for.
func utcInstantText(parts []float64) (string, string) {
	if len(parts) < 2 || len(parts) > 7 {
		return "", "no fix: Date.UTC given other than two to seven parts"
	}
	whole := make([]int, len(parts))
	for index, part := range parts {
		if part != math.Trunc(part) || math.IsInf(part, 0) {
			return "", "no fix: a part that isn't an integer"
		}
		whole[index] = int(part)
	}
	year := whole[0]
	if year >= 0 && year <= 99 {
		return "", "no fix: a year Date.UTC reads in the 1900s"
	}
	if year < 100 || year > 9999 {
		return "", "no fix: a year RFC 3339 can't write"
	}
	// Each part not given is Date.UTC's own default: the first day, and midnight.
	values := []int{0, 1, 0, 0, 0, 0}
	for index, part := range whole[1:] {
		limits := utcPartsLimits[index]
		if part < limits.least || part > limits.most {
			return "", "no fix: a part out of its range, which Date.UTC rolls over"
		}
		values[index] = part
	}
	month, day := values[0]+1, values[1]
	if day > daysInMonth(year, month) {
		return "", "no fix: a part out of its range, which Date.UTC rolls over"
	}
	return fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d.%03dZ", year, month, day, values[2], values[3], values[4],
		values[5]), ""
}
