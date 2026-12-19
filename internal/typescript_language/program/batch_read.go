package program

import (
	"sync"

	"github.com/zeebo/xxh3"
)

// batchRead is one file's text as the base read it, and the hash of that text for the parse cache, made on first use.
type batchRead struct {
	text string
	ok   bool

	hashOnce sync.Once
	hash     xxh3.Uint128
}

// textHash is the xxh3 of the text, the key the parse cache holds the text by.
func (read *batchRead) textHash() xxh3.Uint128 {
	read.hashOnce.Do(func() { read.hash = xxh3.HashString128(read.text) })
	return read.hash
}
