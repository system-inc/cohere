package regexp

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Every expectation below is what `new RegExp(source, flags).test(subject)`
// answers in JavaScript.
func TestTest(test *testing.T) {
	test.Parallel()
	const lineSeparator = "\u2028"
	const paragraphSeparator = "\u2029"

	tests := []struct {
		name    string
		source  string
		flags   string
		subject string
		want    bool
	}{
		// ---- `.` stops at every line terminator, not just `\n` ----
		{name: "dot vs LF", source: "^.$", subject: "\n"},
		{name: "dot vs CR", source: "^.$", subject: "\r"},
		{name: "dot vs LS", source: "^.$", subject: lineSeparator},
		{name: "dot vs PS", source: "^.$", subject: paragraphSeparator},
		{name: "dot vs letter", source: "^.$", subject: "a", want: true},
		{name: "dotAll vs LS", source: "^.$", flags: "s", subject: lineSeparator, want: true},
		{name: "dotAll vs LF", source: "^.$", flags: "s", subject: "\n", want: true},

		// ---- anchors without `m` mean the very ends ----
		{name: "end before trailing LF", source: "^a$", subject: "a\n"},
		{name: "start after leading LF", source: "^a$", subject: "\na"},
		{name: "exact", source: "^a$", subject: "a", want: true},

		// ---- anchors with `m` break on all four terminators ----
		{name: "m start after LF", source: "^b", flags: "m", subject: "a\nb", want: true},
		{name: "m start after CR", source: "^b", flags: "m", subject: "a\rb", want: true},
		{name: "m start after LS", source: "^b", flags: "m", subject: "a" + lineSeparator + "b", want: true},
		{name: "m start after PS", source: "^b", flags: "m", subject: "a" + paragraphSeparator + "b", want: true},
		{name: "m start mid-word", source: "^b", flags: "m", subject: "ab"},
		{name: "m end before CR", source: "a$", flags: "m", subject: "a\rb", want: true},
		{name: "m end before LS", source: "a$", flags: "m", subject: "a" + lineSeparator + "b", want: true},
		{name: "m end mid-word", source: "a$", flags: "m", subject: "ab"},

		// ---- `i` compares the way JavaScript compares ----
		{name: "i ascii", source: "^a$", flags: "i", subject: "A", want: true},
		{name: "i sigma final", source: "^\u03a3$", flags: "i", subject: "\u03c2", want: true},
		{name: "i sigma small", source: "^\u03a3$", flags: "i", subject: "\u03c3", want: true},
		// A character outside ASCII never folds into ASCII, so these do not
		// match, which is where Unicode folding gives the other answer.
		{name: "i kelvin sign", source: "^k$", flags: "i", subject: "\u212a"},
		{name: "i long s", source: "^s$", flags: "i", subject: "\u017f"},
		{name: "i eszett", source: "^\u00df$", flags: "i", subject: "\u1e9e"},
		{name: "i range covers case", source: "^[a-z]$", flags: "i", subject: "K", want: true},
		{name: "i range excludes kelvin", source: "^[a-z]$", flags: "i", subject: "\u212a"},
		{name: "i escaped range", source: `^[\u0041-\u005A]$`, flags: "i", subject: "k", want: true},
		{name: "i negated class", source: "^[^a]$", flags: "i", subject: "A"},
		{name: "i trailing dash class", source: "^[a-]$", flags: "i", subject: "A", want: true},
		{name: "i trailing dash literal", source: "^[a-]$", flags: "i", subject: "-", want: true},
		{name: "i unicode escape", source: `^\u0041$`, flags: "i", subject: "a", want: true},
		// A group name is not text, so widening must leave it alone.
		{name: "i named group", source: "^(?<n>a)$", flags: "i", subject: "A", want: true},
		{name: "i named backreference", source: `^(?<w>a)\k<w>$`, flags: "i", subject: "aA", want: true},
		{name: "i numbered backreference", source: `^(a)\1$`, flags: "i", subject: "Aa", want: true},

		// ---- `u` switches `i` to simple case folding, which has no rule
		// about ASCII, so every pair the plain `i` cases above keep apart
		// joins back up ----
		{name: "iu kelvin sign", source: "^k$", flags: "iu", subject: "\u212a", want: true},
		{name: "iu long s", source: "^s$", flags: "iu", subject: "\u017f", want: true},
		{name: "iu angstrom sign", source: "^\u00e5$", flags: "iu", subject: "\u212b", want: true},
		{name: "iu ohm sign", source: "^\u03c9$", flags: "iu", subject: "\u2126", want: true},
		{name: "iu eszett", source: "^\u00df$", flags: "iu", subject: "\u1e9e", want: true},
		// What both readings agree on stays put.
		{name: "iu ascii", source: "^k$", flags: "iu", subject: "K", want: true},
		{name: "iu sigma final", source: "^\u03a3$", flags: "iu", subject: "\u03c2", want: true},
		{name: "iu unicode escape", source: `^\u0041$`, flags: "iu", subject: "a", want: true},
		// A class is widened by the same reading as a literal.
		{name: "iu class covers kelvin", source: "^[k]$", flags: "iu", subject: "\u212a", want: true},
		{name: "iu range covers kelvin", source: "^[a-z]$", flags: "iu", subject: "\u212a", want: true},
		{name: "iu range covers long s", source: "^[a-z]$", flags: "iu", subject: "\u017f", want: true},
		// A negated class goes on negating whatever the widened class covers.
		{name: "iu negated class", source: "^[^a]$", flags: "iu", subject: "A"},
		{name: "iu negated class kelvin", source: "^[^k]$", flags: "iu", subject: "\u212a"},

		// ---- property sets are expanded from pinned Unicode tables and widened;
		// their names must not be widened as text ----
		{name: "u property escape", source: `^\p{Ll}$`, flags: "u", subject: "a", want: true},
		{name: "u property escape is exact", source: `^\p{Ll}$`, flags: "u", subject: "A"},
		{name: "iu property escape", source: `^\p{Ll}$`, flags: "iu", subject: "A", want: true},
		{name: "iu property escape in class", source: `^[\p{Ll}]$`, flags: "iu", subject: "A", want: true},
		{name: "iu property escape beside a literal", source: `^[\p{Ll}x]$`, flags: "iu", subject: "X", want: true},
		{name: "iu property escape the other way", source: `^\p{Lu}$`, flags: "iu", subject: "a", want: true},

		// ---- `(?i-m:…)` turns a flag on or off over one group ----
		{name: "modifier group turns i on", source: "^(?i:a)$", subject: "A", want: true},
		{name: "modifier group ends at its close", source: "^(?i:a)b$", subject: "AB"},
		{name: "modifier group restores at its close", source: "^(?i:a)b$", subject: "Ab", want: true},
		{name: "modifier group turns i off", source: "^(?-i:b)$", flags: "i", subject: "B"},
		{name: "modifier group turns i off and matches", source: "^(?-i:b)$", flags: "i", subject: "b", want: true},
		{name: "modifier group nests", source: "^(?i:a(?-i:b)c)$", subject: "AbC", want: true},
		{name: "modifier group nests and holds", source: "^(?i:a(?-i:b)c)$", subject: "ABC"},
		{name: "modifier group turns s on", source: "^(?s:.)$", subject: "\n", want: true},
		{name: "modifier group turns s off", source: "^(?-s:.)$", flags: "s", subject: "\n"},
		{name: "modifier group turns m on", source: "(?m:^b)", subject: "a\nb", want: true},
		{name: "modifier group turns m off", source: "(?-m:^b)", flags: "m", subject: "a\nb"},
		{name: "modifier group takes both sides", source: "^(?i-m:a)$", flags: "m", subject: "A", want: true},
		{name: "modifier group takes an empty second side", source: "^(?i-:a)$", subject: "A", want: true},
		{name: "modifier group reaches a word boundary", source: `(?i:\b)`, flags: "u", subject: "\u017f", want: true},

		// ---- an escape that resolves to a character is written as that
		// character; passed through, `.NET` would read its own meaning ----
		{name: "identity A anchor", source: `\A`, flags: "", subject: "B"},
		{name: "identity A anchor matches A", source: `\A`, flags: "", subject: "A", want: true},
		{name: "identity alarm", source: `\a`, flags: "", subject: "a", want: true},
		{name: "identity escape char", source: `\e`, flags: "", subject: "e", want: true},
		{name: "identity in class", source: `[\a]`, flags: "", subject: "a", want: true},
		{name: "property escape without u", source: `[\p]`, flags: "", subject: "p", want: true},
		// Annex B: a `\c` no control letter follows is a backslash and a `c`.
		{name: "bare control escape in class", source: `[\c]`, flags: "", subject: "c", want: true},
		{name: "bare control escape in class takes backslash", source: `[\c]`, flags: "", subject: "\\", want: true},
		{name: "control escape still works", source: `\cA`, flags: "", subject: "\x01", want: true},
		// ---- a word boundary is ASCII, where `.NET` reads a Unicode word set ----
		{name: "boundary between two greek letters", source: `\b`, flags: "", subject: "\u03a3\u03c3"},
		{name: "boundary after a non-ascii letter", source: `\bfoo`, flags: "", subject: "\u00e9foo", want: true},
		{name: "non-boundary between greek letters", source: `\B`, flags: "", subject: "\u03a3\u03c3", want: true},
		{name: "boundary inside a word", source: `a\bb`, flags: "", subject: "ab"},
		{name: "underscore is a word character", source: `^_\b`, flags: "", subject: "_", want: true},
		// Under `u` and `i` the two characters that fold into ASCII join the set.
		{name: "long s is a word character under iu", source: `\b`, flags: "iu", subject: "\u017f", want: true},
		{name: "long s is not one otherwise", source: `\b`, flags: "", subject: "\u017f"},
		// ---- a sticky pattern anchors at lastIndex, which is 0 here ----
		{name: "sticky anchors at the start", source: `b`, flags: "y", subject: "ab"},
		{name: "sticky matches at the start", source: `b`, flags: "y", subject: "ba", want: true},
		{name: "sticky anchors every branch", source: `a|b`, flags: "y", subject: "ba", want: true},

		// ---- classes only JavaScript spells ----
		{name: "empty class never matches", source: "[]", subject: "a"},
		{name: "negated empty class", source: "^[^]$", subject: "\n", want: true},

		// ---- syntax RE2 cannot take at all ----
		{name: "lookahead", source: "^(?=.*b)a", subject: "ab", want: true},
		{name: "lookahead negative", source: "^(?!.*x)a", subject: "ab", want: true},
		{name: "lookbehind", source: "(?<=a)b", subject: "ab", want: true},
		{name: "backreference", source: `^(a)\1$`, subject: "aa", want: true},

		// ---- `\d` and `\w` stay ASCII, as they do without `u` ----
		{name: "digit vs arabic-indic", source: `^\d$`, subject: "\u0660"},
		{name: "word vs e-acute", source: `^\w$`, subject: "\u00e9"},
		// Under `u` and `i` together `\w` gains the two characters that fold
		// into it, the same two a word boundary gains.
		{name: "iu word vs kelvin sign", source: `^\w$`, flags: "iu", subject: "\u212a", want: true},
		{name: "iu word vs long s", source: `^\w$`, flags: "iu", subject: "\u017f", want: true},
		{name: "iu non-word vs kelvin sign", source: `^\W$`, flags: "iu", subject: "\u212a"},
		{name: "iu word class vs kelvin sign", source: `^[\w]$`, flags: "iu", subject: "\u212a", want: true},
		{name: "iu non-word class vs long s", source: `^[\W]$`, flags: "iu", subject: "\u017f"},
		{name: "iu non-word class vs a space", source: `^[\W]$`, flags: "iu", subject: " ", want: true},
		{name: "iu word class beside a literal", source: `^[\wx]$`, flags: "iu", subject: "\u212a", want: true},
		{name: "i word vs kelvin sign", source: `^\w$`, flags: "i", subject: "\u212a"},
		{name: "u word vs kelvin sign", source: `^\w$`, flags: "u", subject: "\u212a"},

		// ---- an escape is read whole, and only then widened ----
		{name: "i control escape", source: `^\cA$`, flags: "i", subject: "\x01", want: true},
		{name: "i control escape is not its letter", source: `^\cA$`, flags: "i", subject: "a"},
		{name: "i control escape in class", source: `^[\cA]$`, flags: "i", subject: "\x01", want: true},
		{name: "i control escape on a lowercase letter", source: `^\ca$`, flags: "i", subject: "\x01", want: true},
		// A class is the one place Annex B lets a digit or an underscore name
		// the control character.
		{name: "control escape on a digit in class", source: `^[\c1]$`, subject: "\x11", want: true},

		// ---- Annex B's legacy octal escapes, which `u` has no room for ----
		{name: "legacy octal of two digits", source: `^\07$`, subject: "\a", want: true},
		{name: "legacy octal of three", source: `^\077$`, subject: "?", want: true},
		{name: "legacy octal stops at three", source: `^\0777$`, subject: "?7", want: true},
		{name: "legacy octal past the third", source: `^\47$`, subject: "'", want: true},
		{name: "legacy octal in class", source: `^[\07]$`, subject: "\a", want: true},
		{name: "nul then a digit", source: `^\08$`, subject: "\x008", want: true},
		// A number no group answers to is an octal escape rather than a
		// backreference.
		{name: "octal where no group answers", source: `^\1$`, subject: "\x01", want: true},
		{name: "octal in class where a group does", source: `^(a)[\1]$`, subject: "a\x01", want: true},

		// ---- without `u`, an escape no hex digits complete is its letter ----
		{name: "i incomplete hex escape", source: `^\x$`, flags: "i", subject: "X", want: true},
		{name: "i incomplete unicode escape", source: `^\u$`, flags: "i", subject: "U", want: true},
		{name: "i incomplete hex escape in class", source: `^[\x]$`, flags: "i", subject: "X", want: true},
		{name: "i hex escape on no hex digits", source: `^\xZZ$`, flags: "i", subject: "XZZ", want: true},

		// ---- inside a class `\b` is a backspace and `\B` is a letter ----
		{name: "i negated boundary in class", source: `^[\B]$`, flags: "i", subject: "b", want: true},
		{name: "backspace in class", source: `^[\b]$`, subject: "\b", want: true},
		{name: "backspace bounds a range", source: `^[\b-\r]$`, subject: "\n", want: true},

		// ---- a set escape bounds no range, so the `-` beside it is a `-` ----
		{name: "i set then dash", source: `^[\d-A]$`, flags: "i", subject: "a", want: true},
		{name: "i set then dash takes the dash", source: `^[\d-A]$`, flags: "i", subject: "-", want: true},
		{name: "i set then dash takes the set", source: `^[\d-A]$`, flags: "i", subject: "5", want: true},
		{name: "i dash then set", source: `^[A-\d]$`, flags: "i", subject: "a", want: true},
		{name: "i word set then dash", source: `^[\w-A]$`, flags: "i", subject: "a", want: true},
		{name: "i range is still a range", source: `^[A-C]$`, flags: "i", subject: "b", want: true},

		// ---- what a quantifier may follow ----
		{name: "quantified lookahead without u", source: `^(?=a)*a$`, subject: "a", want: true},
		{name: "brace that no bound closes", source: "^{", subject: "{", want: true},
		{name: "quantified escaped anchor", source: `^\^?a$`, subject: "a", want: true},
		{name: "anchor in a class", source: "^[$^]$", subject: "^", want: true},
	}

	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			re, compileError := Compile(testCase.source, testCase.flags)
			if compileError != nil {
				test.Fatalf("Compile(%q, %q) = %v", testCase.source, testCase.flags, compileError)
			}
			if got := re.Test(testCase.subject, nil); got != testCase.want {
				test.Errorf(
					"/%s/%s.test(%q) = %v, want %v",
					testCase.source,
					testCase.flags,
					testCase.subject,
					got,
					testCase.want,
				)
			}
		})
	}
}

func TestCompileRejects(test *testing.T) {
	test.Parallel()
	tests := []struct {
		name   string
		source string
		flags  string
		is     error
	}{
		{name: "unknown flag", source: "a", flags: "q", is: ErrorUnsupportedFlag},
		{name: "repeated flag", source: "a", flags: "ii", is: ErrorUnsupportedFlag},
		{name: "v flag", source: "a", flags: "v", is: ErrorUnsupportedFlag},
		// `(?i)` sets a flag in `.NET` and is a syntax error in JavaScript.
		// Taking it would give the pattern a meaning its author never wrote.
		{name: "inline flags", source: "(?i)a", is: ErrorUnsupportedSyntax},
		{name: "atomic group", source: "(?>a)", is: ErrorUnsupportedSyntax},
		// A modifier group names each of `i`, `m` and `s` once at most, over
		// both of its sides, and names at least one of them.
		{name: "modifier repeated", source: "(?ii:a)", is: ErrorUnsupportedSyntax},
		{name: "modifier on both sides", source: "(?i-i:a)", is: ErrorUnsupportedSyntax},
		{name: "modifier group naming none", source: "(?-:a)", is: ErrorUnsupportedSyntax},
		{name: "modifier group naming a flag it cannot turn", source: "(?u:a)", is: ErrorUnsupportedSyntax},

		// A quantifier has to have something to repeat, which has to be judged
		// before an assertion is lowered into syntax regexp2 reads otherwise.
		{name: "quantified start anchor", source: "^*", is: ErrorUnsupportedSyntax},
		{name: "quantified end anchor", source: "$+", is: ErrorUnsupportedSyntax},
		{name: "quantified boundary", source: `\b{1}`, is: ErrorUnsupportedSyntax},
		{name: "quantified negated boundary", source: `\B?`, is: ErrorUnsupportedSyntax},
		{name: "quantified anchor after an identity escape", source: `\p^?`, is: ErrorUnsupportedSyntax},
		{name: "quantified lookbehind", source: `(?<=a)*`, is: ErrorUnsupportedSyntax},
		{name: "quantified lookahead under u", source: `(?=a)*`, flags: "u", is: ErrorUnsupportedSyntax},

		// `u` takes back what Annex B allows.
		{name: "u incomplete hex escape", source: `\x`, flags: "u", is: ErrorUnsupportedSyntax},
		{name: "u incomplete unicode escape", source: `\u12`, flags: "u", is: ErrorUnsupportedSyntax},
		{name: "u unicode escape naming no character", source: `\u{110000}`, flags: "u", is: ErrorUnsupportedSyntax},
		{name: "u legacy octal", source: `\07`, flags: "u", is: ErrorUnsupportedSyntax},
		{name: "u backreference no group answers", source: `\1`, flags: "u", is: ErrorUnsupportedSyntax},
		{name: "u control escape naming nothing", source: `\c`, flags: "u", is: ErrorUnsupportedSyntax},
		{name: "u identity escape", source: `\a`, flags: "u", is: ErrorUnsupportedSyntax},
		{name: "u set at the end of a range", source: `[\d-A]`, flags: "u", is: ErrorUnsupportedSyntax},

		{name: "range running backwards", source: "[b-a]", is: ErrorUnsupportedSyntax},
		{name: "class that no bracket closes", source: "[abc", is: ErrorUnsupportedSyntax},
		{name: "backslash at the end", source: `a\`, is: ErrorUnsupportedSyntax},
	}

	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			_, compileError := Compile(testCase.source, testCase.flags)
			if !errors.Is(compileError, testCase.is) {
				test.Errorf(
					"Compile(%q, %q) error = %v, want %v",
					testCase.source,
					testCase.flags,
					compileError,
					testCase.is,
				)
			}
		})
	}
}

func TestAccessorsKeepTheWrittenForm(test *testing.T) {
	test.Parallel()
	re := MustCompile("^a.b$", "im")
	if re.Source() != "^a.b$" {
		test.Errorf("Source() = %q, want the pattern as written", re.Source())
	}
	if re.Flags() != "im" {
		test.Errorf("Flags() = %q, want %q", re.Flags(), "im")
	}
	if re.String() != "/^a.b$/im" {
		test.Errorf("String() = %q, want %q", re.String(), "/^a.b$/im")
	}
}

// TestMatchingIsBounded covers the bound on how long one subject may spend in
// one pattern. A pattern a user wrote can backtrack exponentially, so this
// reads the bound off the compiled pattern rather than handing it one that
// needs it: running the pathological case to watch it stop costs a core for
// as long as the bound allows, every time the suite runs.
func TestMatchingIsBounded(test *testing.T) {
	test.Parallel()
	if MatchTimeout <= 0 {
		test.Fatalf("MatchTimeout = %s, want a finite bound", MatchTimeout)
	}
	for _, source := range []string{"(a|aa)+$", "^a$", "[a-z]+", `(?<n>x)\k<n>`} {
		re := MustCompile(source, "")
		if got := re.Unwrap().MatchTimeout; got != MatchTimeout {
			test.Errorf("%q compiled with MatchTimeout %s, want %s", source, got, MatchTimeout)
		}
	}
}

// TestOverrunIsNamedEitherWay covers the answer each caller wants when a match
// overruns, and that the overrun is told either way. The bound is pulled in
// rather than waited out, so the pathological pattern stops at regexp2's first
// tick rather than costing a core for MatchTimeout.
func TestOverrunIsNamedEitherWay(test *testing.T) {
	test.Parallel()
	re := MustCompile(`^(?:(a+)+b|a+)$`, "")
	re.Unwrap().MatchTimeout = time.Nanosecond
	subject := strings.Repeat("a", 200)

	var overran []string
	overrun := func(pattern string) { overran = append(overran, pattern) }

	if re.Test(subject, overrun) {
		test.Error("Test read a bound match as a match, which is a restricting pattern reporting what it never matched")
	}
	if !re.TestOrTimeout(subject, overrun) {
		test.Error(
			"TestOrTimeout read a bound match as no match, which is what turns a skipped report into a false positive",
		)
	}
	if want := []string{re.String(), re.String()}; strings.Join(overran, ",") != strings.Join(want, ",") {
		test.Errorf("overrun was told %q, want the pattern once for each overrun, %q", overran, want)
	}
}

// TestAStaleClockIsNoOverrun covers regexp2's clock running behind, which
// hands a match a deadline already past, so `Base` against `XBaseY` timed out on
// its first step (dlclark/regexp2#117, and a ticking goroutine starved under
// load). Measured on v2.5.2 over twenty rounds of 128 callers racing to restart
// a clock gone idle, regexp2 alone timed out 2 of 1,280 such matches, and 7 under
// -race; through TestOrError none did. An overrun is believed only once the bound
// has passed on Go's clock, so here that clock is injected and regexp2 is stood
// in for by an attempt that says it timed out: before the bound has passed it is
// asked again and its answer stands, and once the bound has passed its overrun
// is believed, so a pathological pattern still stops.
func TestAStaleClockIsNoOverrun(test *testing.T) {
	test.Parallel()
	const bound = time.Second
	errorTimedOut := errors.New("match timeout")
	cases := []struct {
		name string
		// staleAttempts is how many attempts say they timed out before one answers, and step is how far the
		// injected clock moves on each reading.
		staleAttempts int
		step          time.Duration
		wantAnswer    bool
		wantError     error
		wantAttempts  int
	}{
		{"a stale clock is asked again", 3, time.Millisecond, true, nil, 4},
		{"an overrun past the bound is believed", -1, bound / 2, false, errorTimedOut, 2},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			readings := 0
			now := func() time.Time {
				readings++
				return time.Unix(0, 0).Add(time.Duration(readings) * testCase.step)
			}
			attempts := 0
			answer, attemptError := untilSettled(bound, now, func() (bool, error) {
				attempts++
				// Past a hundred attempts an overrun was never believed; answering ends the loop so the test
				// fails rather than hangs.
				if attempts > 100 || (testCase.staleAttempts >= 0 && attempts > testCase.staleAttempts) {
					return true, nil
				}
				return false, errorTimedOut
			})
			if answer != testCase.wantAnswer || !errors.Is(attemptError, testCase.wantError) ||
				attempts != testCase.wantAttempts {
				test.Errorf(
					"untilSettled = %t, %v after %d attempts, want %t, %v after %d",
					answer,
					attemptError,
					attempts,
					testCase.wantAnswer,
					testCase.wantError,
					testCase.wantAttempts,
				)
			}
		})
	}
}

// TestASettledMatchIsNoOverrun covers the other side: a pattern that settles is
// never named, whichever answer stands in for an overrun.
func TestASettledMatchIsNoOverrun(test *testing.T) {
	test.Parallel()
	re := MustCompile("Base", "u")
	overrun := func(pattern string) { test.Errorf("%s was named as overrunning on a match that settled", pattern) }
	if !re.Test("XBaseY", overrun) || !re.TestOrTimeout("XBaseY", overrun) {
		test.Error("/Base/u did not match XBaseY")
	}
	if re.Test("Derived", overrun) || re.TestOrTimeout("Derived", overrun) {
		test.Error("/Base/u matched Derived")
	}
}

func TestNilIsSafe(test *testing.T) {
	test.Parallel()
	var re *RegExp
	if re.Test("anything", nil) {
		test.Error("a nil RegExp matched")
	}
	if re.Unwrap() != nil {
		test.Error("a nil RegExp unwrapped to something")
	}
}
