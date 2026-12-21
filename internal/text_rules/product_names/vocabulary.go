package product_names

import (
	"bytes"
	"iter"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
)

// Vocabulary is the file's products in its order, and each word's product.
type Vocabulary struct {
	Products      []*Product
	productOfWord map[string]*Product
}

// Find is the first word of a name that names a product, the name cut into words as file_name_words.WordsOf cuts it.
func (vocabulary *Vocabulary) Find(name string) (Finding, bool) {
	return vocabulary.FindInWords(file_name_words.WordsOf(name))
}

// FindInWords is Find for a name already cut into words, as a file's name is (file_name_words.Words).
func (vocabulary *Vocabulary) FindInWords(words []string) (Finding, bool) {
	for _, word := range words {
		if product := vocabulary.productOfWord[word]; product != nil {
			return Finding{Product: product, Word: word}, true
		}
	}
	return Finding{}, false
}

// FindInText is each product a comment's or a string's text names, in the text's order: each domain standing with no
// letter or digit on either side, and each token (proseTokens) outside a domain holding a product's word, read as a
// name is, so `ahra.ai` is one finding, the domain, and never a second for its `ahra`.
func (vocabulary *Vocabulary) FindInText(text string) []TextFinding {
	var findings []TextFinding
	for _, product := range vocabulary.Products {
		for _, domain := range product.Domains {
			for offset := range domainOffsets(text, domain) {
				findings = append(findings, TextFinding{
					Finding: Finding{Product: product, Word: domain},
					Text:    domain,
					Offset:  offset,
				})
			}
		}
	}
	domains := len(findings)
	for offset, token := range proseTokens(text) {
		insideDomain := slices.ContainsFunc(findings[:domains], func(domain TextFinding) bool {
			return domain.Offset <= offset && offset < domain.Offset+len(domain.Text)
		})
		// A word is whole only where no letter touches it, a letter outside ASCII included, so Vietnamese `Phiên` is
		// one word and never `Phi`. The token holds every ASCII letter beside it, so only a wider letter is asked.
		if touchesLetter(text, offset, offset+len(token)) {
			continue
		}
		if finding, found := vocabulary.Find(token); found && !insideDomain {
			findings = append(findings, TextFinding{Finding: finding, Text: token, Offset: offset})
		}
	}
	slices.SortStableFunc(findings, func(left TextFinding, right TextFinding) int {
		return left.Offset - right.Offset
	})
	return findings
}

// proseTokens is each token of a comment's or a string's text, and where it starts: a run of ASCII letters, digits and
// underscores, the shape a name takes in a sentence, so `ahra-signal` is two tokens and `Phi's` reads as `Phi`. Each
// token is then cut into words as file_name_words.WordsOf cuts a name.
func proseTokens(text string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		start := -1
		for index := 0; index <= len(text); index++ {
			if index < len(text) && isProseTokenCharacter(text[index]) {
				if start < 0 {
					start = index
				}
				continue
			}
			if start < 0 {
				continue
			}
			if !yield(start, text[start:index]) {
				return
			}
			start = -1
		}
	}
}

// isProseTokenCharacter reports whether a character continues a prose token: an ASCII letter, a digit or an underscore.
func isProseTokenCharacter(character byte) bool {
	return ('a' <= character && character <= 'z') || ('A' <= character && character <= 'Z') ||
		('0' <= character && character <= '9') || character == '_'
}

// touchesLetter reports whether a letter of any script stands right before start or right at end in text.
func touchesLetter(text string, start int, end int) bool {
	if start > 0 {
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsLetter(before) {
			return true
		}
	}
	if end < len(text) {
		after, _ := utf8.DecodeRuneInString(text[end:])
		if unicode.IsLetter(after) {
			return true
		}
	}
	return false
}

// domainOffsets is each offset in text where domain stands with no ASCII letter or digit right before or after it,
// matched with ASCII letters in either case, since a domain is one in any case. Only ASCII capitals are lowered, so
// every byte keeps its offset.
func domainOffsets(text string, domain string) iter.Seq[int] {
	return func(yield func(int) bool) {
		lowered := []byte(text)
		for index, character := range lowered {
			if 'A' <= character && character <= 'Z' {
				lowered[index] = character + 'a' - 'A'
			}
		}
		for start := 0; start <= len(lowered)-len(domain); {
			found := bytes.Index(lowered[start:], []byte(domain))
			if found < 0 {
				return
			}
			offset := start + found
			end := offset + len(domain)
			if (offset == 0 || !isLetterOrDigit(lowered[offset-1])) && (end == len(lowered) ||
				!isLetterOrDigit(lowered[end])) {
				if !yield(offset) {
					return
				}
			}
			start = offset + 1
		}
	}
}

// isLetterOrDigit reports whether a lowercased character is an ASCII letter or a digit.
func isLetterOrDigit(character byte) bool {
	return ('a' <= character && character <= 'z') || ('0' <= character && character <= '9')
}
