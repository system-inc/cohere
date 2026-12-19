package file_name_words

import (
	"strings"
	"unicode"

	"github.com/system-inc/cohere/policy"
)

// The house's PascalCase test of a file's name, in one place (#c3rekvk, #jgqqgmw): its stem, the name up to its first
// dot, is PascalCase, and so is every role segment between the stem and the extension. Two readers ask it.
// nexus/consistency-require-pascal-case-file-name asks it of a TypeScript file, and lays the names a framework or a
// tool chooses over it as exemptions. The driver's discovery-time folder check asks it of every file directly in a
// `tests` folder, whatever its extension, with no exemption (Kirk, Dec 18). Both read the same verdict, so a fixture
// and the test beside it are named by one judgment.

// IsPascalCase reports whether a name is PascalCase: a capital letter first, then letters and digits only. A leading
// underscore is refused, as both casing rules and cohere-go and cohere-swift refuse one on every name we declare
// (Kirk, 2026-11-06, #4b337jk, case us05): it is a convention for private or for unused, and TypeScript says private
// with `#` or `private`, which the compiler checks, while an unused name is deleted, or written as the bare `_`, which
// is no name and is never judged. An underscore or a hyphen anywhere refuses the name too.
func IsPascalCase(name string) bool {
	return MatchesCasing(name, unicode.IsUpper)
}

// MatchesCasing checks the shape a casing shares: a first letter the caller judges, then letters and digits only. An
// underscore anywhere disqualifies the name, which is what sends snake_case and `_cache` to a converter rather than
// letting either pass as a casing.
func MatchesCasing(name string, firstLetterMatches func(rune) bool) bool {
	if name == "" {
		return false
	}
	for index, character := range name {
		if index == 0 {
			if !unicode.IsLetter(character) || !firstLetterMatches(character) {
				return false
			}
			continue
		}
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) {
			return false
		}
	}
	return true
}

// OpensOnListedBrand reports whether a name opens on a brand policy/Brands.json lists, spelled exactly as listed, with
// a PascalCase rest or none: `iMessageWherePlace` keeps the brand as its owner spells it.
func OpensOnListedBrand(name string) bool {
	brand, opensOnBrand := policy.Brands.LeadingBrand(name)
	if !opensOnBrand {
		return false
	}
	rest := strings.TrimPrefix(name, brand)
	return rest == "" || IsPascalCase(rest)
}

// declarationMarker is the dotted part tsc reads before a declaration file's extension, `.d.ts`, `.d.mts` and
// `.d.cts`, in lowercase only, so it is the compiler's grammar and no role segment.
const declarationMarker = "d"

// PascalCaseFileName is what the house's PascalCase test reads of a file's name.
type PascalCaseFileName struct {
	// Stem is the name up to its first dot, and Rest everything after it, its role segments then its extension, empty
	// for a name with no dot.
	Stem string
	Rest string
	// StemPascalCase reports whether the stem is PascalCase (IsPascalCase).
	StemPascalCase bool
	// FailingSegments are the indexes, into Rest's dotted parts, of the role segments that are not PascalCase. The last
	// part is the extension, the compiler's grammar and no segment, and so is a declaration file's `d` before it. A
	// segment opening on a brand policy/Brands.json lists, spelled as listed, is PascalCase as a stem is.
	FailingSegments []int
}

// ReadPascalCaseFileName reads a file's name, its last path segment, by the house's PascalCase test: `Board.Test.ts`
// passes, `board.ts` fails on its stem, `Board.node.test.ts` on its two segments, and `VerdictCases.json`,
// `StackGiftAnswers.golden` and `WebBrowserPage.html` pass as a test's fixtures.
func ReadPascalCaseFileName(fileName string) PascalCaseFileName {
	stem, rest, _ := strings.Cut(fileName[strings.LastIndexAny(fileName, "/\\")+1:], ".")
	read := PascalCaseFileName{Stem: stem, Rest: rest, StemPascalCase: IsPascalCase(stem)}
	if rest == "" {
		return read
	}
	parts := strings.Split(rest, ".")
	for index, segment := range parts[:len(parts)-1] {
		if (segment == declarationMarker && index == len(parts)-2) || IsPascalCase(segment) ||
			OpensOnListedBrand(segment) {
			continue
		}
		read.FailingSegments = append(read.FailingSegments, index)
	}
	return read
}

// Passes reports whether the name passes the test whole: a PascalCase stem and every role segment PascalCase.
func (name PascalCaseFileName) Passes() bool {
	return name.StemPascalCase && len(name.FailingSegments) == 0
}
