package policy

import (
	"bytes"
	_ "embed"
)

// ReplacedWords.json is the words we have replaced, each with the message its finding carries and the languages that
// read it, read by nexus/consistency-no-replaced-word and cohere-go/consistency-no-replaced-word through
// internal/text_rules/replaced_words, which checks the file and panics at init on one it refuses (#rdj544w, #qxtp574).
// cohere-swift compiles it in as PolicyReplacedWords (swift.go) for cohere-swift/consistency-no-replaced-word.
//
//go:embed ReplacedWords.json
var replacedWordsFile []byte

// ReplacedWordsFile is ReplacedWords.json exactly as embedded. A copy, so a caller that writes into it cannot change
// what the next caller reads.
func ReplacedWordsFile() []byte {
	return bytes.Clone(replacedWordsFile)
}
