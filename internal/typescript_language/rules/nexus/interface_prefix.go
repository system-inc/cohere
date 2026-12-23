package nexus

import (
	"strings"
	"unicode"

	"github.com/system-inc/cohere/policy"
)

// interfacePrefix is the letter some codebases open an interface's name with, `IOrder`.
const interfacePrefix = "I"

// inlineFrameWord opens a name that says HTML's iframe, `IFrameProperties`, as TypeScript's own HTMLIFrameElement
// spells it. The I is a word of the element's name, inline, so taking it off would name some other frame. It is no
// brand, so policy/Brands.json, whose bar is an owner's spelling, does not hold it.
const inlineFrameWord = "IFrame"

// withoutInterfacePrefix is a type's name with the `I` that only says interface taken off, `Order` for `IOrder`, or
// name as it is when it opens with none. nexus/consistency-no-interface-prefix reports a name this changes, and
// nexus/consistency-require-type-suffix takes the prefix off every name it suggests, so neither asks for a name the
// other refuses.
//
// The prefix is an `I`, then a capital, then two small letters: the opening of a word of its own. So `Identifier`,
// `IpAddress`, `IDs` and `IOStream` open with none. Two kinds of name have those letters and keep them: one opening
// with a brand policy/Brands.json lists, its small i written as the capital a type opens with, `IPhoneModel`, and one
// opening with inlineFrameWord.
func withoutInterfacePrefix(name string) string {
	plainName, opensWithLetter := strings.CutPrefix(name, interfacePrefix)
	if !opensWithLetter || !opensWithWord(plainName) {
		return name
	}
	spelledAsOwned := strings.ToLower(interfacePrefix) + plainName
	if brand, opensOnBrand := policy.Brands.LeadingBrand(spelledAsOwned); opensOnBrand &&
		endsWord(strings.TrimPrefix(spelledAsOwned, brand)) {
		return name
	}
	if rest, opensOnFrame := strings.CutPrefix(name, inlineFrameWord); opensOnFrame && endsWord(rest) {
		return name
	}
	return plainName
}

// opensWithWord is whether text opens with a capital and two small letters.
func opensWithWord(text string) bool {
	characters := []rune(text)
	return len(characters) >= 3 && unicode.IsUpper(characters[0]) && unicode.IsLower(characters[1]) &&
		unicode.IsLower(characters[2])
}

// endsWord is whether the word before rest ends there: rest is empty or opens with anything but a small letter, so
// `IPad` ends in `IPadLayout` and does not in `IPadding`.
func endsWord(rest string) bool {
	for _, character := range rest {
		return !unicode.IsLower(character)
	}
	return true
}
