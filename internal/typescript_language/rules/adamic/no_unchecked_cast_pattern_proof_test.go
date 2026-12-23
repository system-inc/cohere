package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// stampDeclarations is a template of `${number}` placeholders and the anchored pattern that proves it, the shape of
// a timestamp a database writes.
const stampDeclarations = "type StampType = `${number}-${number}-${number} ${number}:${number}:${number}`;\n" +
	"const stampPattern = /^\\d{4}-\\d{2}-\\d{2} \\d{2}:\\d{2}:\\d{2}(\\.\\d+)?$/;\n"

// stampType is the template alone, for a fixture writing its own pattern.
const stampType = "type StampType = `${number}-${number}-${number} ${number}:${number}:${number}`;\n"

// pairType is a template of two placeholders and one text between them.
const pairType = "type PairType = `${number}-${number}`;\n"

// TestNoUncheckedCastAdmitsAPatternProvenDecoder: a cast in the true arm of a pattern test that proves the template,
// under Adamic's meaning and under tsc's alike.
func TestNoUncheckedCastAdmitsAPatternProvenDecoder(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a decoder over a module const": stampDeclarations +
			`export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`,
		"a decoder over a literal written in the test": stampType +
			`export function stampFrom(value: string): StampType | undefined {
    return /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(value) ? (value as StampType) : undefined;
}`,
		"an if statement's then side": stampDeclarations +
			`export function stampFrom(value: string): StampType | undefined {
    if (stampPattern.test(value)) {
        return value as StampType;
    }
    return undefined;
}`,
		"a test after typeof in an and chain": stampDeclarations +
			`export function stampFrom(value: unknown): StampType | undefined {
    return typeof value === 'string' && stampPattern.test(value) ? (value as StampType) : undefined;
}`,
		"an arrow's body": stampDeclarations +
			`export const stampFrom = (value: string): StampType | undefined =>
    stampPattern.test(value) ? (value as StampType) : undefined;`,
		"a local const": stampDeclarations +
			`declare function read(): string;
export function readStamp(): StampType | undefined {
    const raw = read();
    return stampPattern.test(raw) ? (raw as StampType) : undefined;
}`,
		"a cast held in the true arm": stampDeclarations +
			`export function stampFrom(value: string): { readonly stamp: StampType } | undefined {
    return stampPattern.test(value) ? { stamp: value as StampType } : undefined;
}`,
		"a pattern under u": "type YearType = `${number}`;\nconst yearPattern = /^\\d{4}$/u;\n" +
			`export function yearFrom(value: string): YearType | undefined {
    return yearPattern.test(value) ? (value as YearType) : undefined;
}`,
		"a pattern under v": "type YearType = `${number}`;\nconst yearPattern = /^\\d{4}$/v;\n" +
			`export function yearFrom(value: string): YearType | undefined {
    return yearPattern.test(value) ? (value as YearType) : undefined;
}`,
		"leading zeros": "type CodeType = `${number}`;\n" +
			`export function codeFrom(value: string): CodeType | undefined {
    return /^007$/.test(value) ? (value as CodeType) : undefined;
}`,
	} {
		test.Run(name+", by default", func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoUncheckedCast, source))
		})
		test.Run(name+", without runtime checks", func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamicWithOptions(test, NoUncheckedCast, source, noRuntimeChecks))
		})
	}
}

// TestNoTypePredicateStillRefusesAPatternPredicate: the same test as a type predicate claims its false side too, that
// a string the pattern rejects isn't a stamp, which `1-2-3 4:5:6` makes false, so it stays refused.
func TestNoTypePredicateStillRefusesAPatternPredicate(test *testing.T) {
	test.Parallel()
	source := stampDeclarations + `export function isStamp(value: string): value is StampType {
    return stampPattern.test(value);
}`
	result := runAdamic(test, NoTypePredicate, source)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("got %d findings, want the predicate refused once", len(result.Diagnostics))
	}
	expectSpans(test, source, result, "value is StampType")
}

// TestNoUncheckedCastRefusesAPatternThatDoesNotProve: a cast in the true arm of a pattern test of its value that
// doesn't prove the template reports patternDoesNotProve, naming why.
func TestNoUncheckedCastRefusesAPatternThatDoesNotProve(test *testing.T) {
	test.Parallel()
	decoder := func(pattern string) string {
		return stampType + "const stampPattern = " + pattern + ";\n" +
			`export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`
	}
	for name, fixture := range map[string]struct {
		source string
		says   string
	}{
		"a pattern built at run time": {
			decoder(`new RegExp('^\\d{4}-\\d{2}-\\d{2} \\d{2}:\\d{2}:\\d{2}$')`),
			"isn't a regular expression literal",
		},
		"a pattern in a let": {
			stampType + `let stampPattern = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/;
export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`,
			"isn't a regular expression literal",
		},
		"a pattern in a function's const": {
			stampType + `export function stampFrom(value: string): StampType | undefined {
    const stampPattern = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/;
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`,
			"isn't a regular expression literal",
		},
		"a pattern passed as a parameter": {
			stampType + `export function stampFrom(stampPattern: RegExp, value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`,
			"isn't a regular expression literal",
		},
		"an exported pattern": {
			stampType + `export const stampPattern = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/;
export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`,
			"is exported",
		},
		"a pattern exported by name": {
			decoder(`/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/`) + "\nexport { stampPattern };",
			"is used for more than calling `test`",
		},
		"a pattern recompiled": {
			decoder(`/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/`) + "\nstampPattern.compile('.*');",
			"is used for more than calling `test`",
		},
		"a pattern's test replaced": {
			decoder(`/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/`) + "\nstampPattern.test = (): boolean => true;",
			"is used for more than calling `test`",
		},
		"the flag g": {decoder(`/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/g`), "the flag `g` makes `test` stateful"},
		"the flag y": {decoder(`/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/y`), "the flag `y` makes `test` stateful"},
		"the flag m": {decoder(`/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/m`), "the flag `m` lets `^` and `$` meet"},
		"an unanchored start": {
			decoder(`/\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/`),
			"isn't anchored at its start",
		},
		"an unanchored end": {decoder(`/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}/`), "isn't anchored at its end"},
		"an alternation": {
			decoder(`/^(\d{4}|\d{2})-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/`),
			"an alternation",
		},
		"a word class for a number": {
			"type CodeType = `${number}`;\n" + `export function codeFrom(value: string): CodeType | undefined {
    return /^\w+$/.test(value) ? (value as CodeType) : undefined;
}`,
			"the escape `\\w`",
		},
		"a plus count on a digit class": {
			decoder(`/^\d+-\d+-\d+ \d+:\d+:\d+(\.\d+)?$/`),
			"more than 308 digits",
		},
		"a sign the first delimiter takes": {
			pairType + `export function pairFrom(value: string): PairType | undefined {
    return /^-?\d{1,3}-\d{1,3}$/.test(value) ? (value as PairType) : undefined;
}`,
			"leave a `${number}` placeholder empty",
		},
		"an optional delimiter": {
			pairType + `export function pairFrom(value: string): PairType | undefined {
    return /^\d{2}-?\d{2}$/.test(value) ? (value as PairType) : undefined;
}`,
			"lack the template's text '-'",
		},
		"a string placeholder": {
			"type TagType = `v${string}`;\n" + `export function tagFrom(value: string): TagType | undefined {
    return /^v\d{2}$/.test(value) ? (value as TagType) : undefined;
}`,
			"a placeholder other than `${number}`",
		},
		"a target that isn't a template": {
			`type StateType = 'Open' | 'Closed';
export function stateFrom(value: string): StateType | undefined {
    return /^Open$/.test(value) ? (value as StateType) : undefined;
}`,
			"the target isn't one template literal type",
		},
		"a cast through unknown": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as unknown as StampType) : undefined;
}`,
			"",
		},
		"a parameter written in its function": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    if (stampPattern.test(value)) {
        value = 'nothing like a stamp';
        return value as StampType;
    }
    return undefined;
}`,
			"is written in its file",
		},
		"a parameter written through a cast": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    if (stampPattern.test(value)) {
        (value as unknown) = 'nothing like a stamp';
        return value as StampType;
    }
    return undefined;
}`,
			"is written in its file",
		},
		"a parameter a closure writes": {
			stampDeclarations + `export function stampFrom(
    value: string,
    later: (reset: () => void) => void,
): StampType | undefined {
    later(() => {
        value = '';
    });
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`,
			"is written in its file",
		},
		"a module let written elsewhere": {
			stampDeclarations + `let current = '';
export function setCurrent(next: string): void {
    current = next;
}
export function currentStamp(): StampType | undefined {
    return stampPattern.test(current) ? (current as StampType) : undefined;
}`,
			"is written in its file",
		},
		"a function naming arguments": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    const count = arguments.length;
    return count === 1 && stampPattern.test(value) ? (value as StampType) : undefined;
}`,
			"names `arguments`",
		},
		"a test that isn't RegExp's": {
			stampType + `const stampPattern = { test(value: string): boolean { return value.length > 0; } };
export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`,
			"isn't the default library's RegExp method",
		},
		"an optional call": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    return stampPattern?.test(value) ? (value as StampType) : undefined;
}`,
			"an optional call",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamicWithOptions(test, NoUncheckedCast, fixture.source, noRuntimeChecks)
			if fixture.says == "" {
				rule_testing.ExpectFindings(test, result, "uncheckedCastUnderTsc")
				return
			}
			rule_testing.ExpectFindings(test, result, "patternDoesNotProve")
			if len(result.Diagnostics) == 1 &&
				!strings.Contains(result.Diagnostics[0].Message.Description, fixture.says) {
				test.Errorf("message %q does not say %q", result.Diagnostics[0].Message.Description, fixture.says)
			}
		})
	}
}

// TestNoUncheckedCastKeepsItsRefusalOutsideAProvingArm: a cast no pattern test of its value guards is no decoder,
// so it keeps the plain refusal: a false arm, a test of another binding, and a property path, which is never a
// binding.
func TestNoUncheckedCastKeepsItsRefusalOutsideAProvingArm(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"the false arm": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? undefined : (value as StampType);
}`,
			"value as StampType",
		},
		"another binding tested": {
			stampDeclarations + `export function stampFrom(value: string, other: string): StampType | undefined {
    return stampPattern.test(other) ? (value as StampType) : undefined;
}`,
			"value as StampType",
		},
		"a property path": {
			stampDeclarations + `export function stampFrom(row: { readonly stamp: string }): StampType | undefined {
    return stampPattern.test(row.stamp) ? (row.stamp as StampType) : undefined;
}`,
			"row.stamp as StampType",
		},
		"an else side": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    if (stampPattern.test(value)) {
        return undefined;
    } else {
        return value as StampType;
    }
}`,
			"value as StampType",
		},
		"a test in a closure the cast sits beside": {
			stampDeclarations + `export function stampFrom(value: string): StampType | undefined {
    const check = (): boolean => stampPattern.test(value);
    return check() ? (value as StampType) : undefined;
}`,
			"value as StampType",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoUncheckedCast, fixture.source)
			rule_testing.ExpectFindings(test, result, "uncheckedCast")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoUncheckedCastNamesWhyAPatternDoesNotProve: the message names the cast, the reason and the form that proves.
func TestNoUncheckedCastNamesWhyAPatternDoesNotProve(test *testing.T) {
	test.Parallel()
	source := stampType + `const stampPattern = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/g;
export function stampFrom(value: string): StampType | undefined {
    return stampPattern.test(value) ? (value as StampType) : undefined;
}`
	result := runAdamic(test, NoUncheckedCast, source)
	rule_testing.ExpectFindings(test, result, "patternDoesNotProve")
	expectSpans(test, source, result, "value as StampType")
	if len(result.Diagnostics) != 1 {
		return
	}
	description := result.Diagnostics[0].Message.Description
	for _, wanted := range []string{
		"'string' can't be cast to '`${number}-${number}-${number} ${number}:${number}:${number}`' here",
		"since the flag `g` makes `test` stateful, so its answer depends on the call before it.",
		"anchored by `^` and `$`",
	} {
		if !strings.Contains(description, wanted) {
			test.Errorf("message %q does not say %q", description, wanted)
		}
	}
}
