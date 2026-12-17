package policy

import (
	"bytes"
	_ "embed"
)

// ReplacedWords.json is the words the house has replaced, each with the message its finding carries, read by
// nexus/consistency-no-replaced-word through internal/text_rules/replaced_words, which checks the file and panics at
// init on one it refuses (#rdj544w). TypeScript alone reads it, so cohere-swift compiles in no copy.
//
//go:embed ReplacedWords.json
var replacedWordsFile []byte

// ReplacedWordsFile is ReplacedWords.json exactly as embedded. A copy, so a caller that writes into it cannot change
// what the next caller reads.
func ReplacedWordsFile() []byte {
	return bytes.Clone(replacedWordsFile)
}
