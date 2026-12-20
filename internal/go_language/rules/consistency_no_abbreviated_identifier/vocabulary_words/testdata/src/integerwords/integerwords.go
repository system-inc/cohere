// Package integerwords declares `int` and its plural `ints` as a prefix, a suffix, a segment closed by a digit and a
// whole name, beside the platform's spellings: the builtin types int8 through uint64, strconv's ParseInt, FormatInt,
// Atoi and Itoa and math.MaxInt called or read, math/rand's Source.Int63 implemented, math/big's Int embedded, and names
// of ours that quote a platform's whole name. It declares words that hold the same letters too.
package integerwords

import (
	"math"
	"math/big"
	"math/rand"
	"strconv"
)

func toInt(text string) int { // want `Identifier "toInt" should not end with "Int"\. Use "Integer" for an integer, or a name saying it means an interrupt\.`
	value, parseError := strconv.Atoi(text)
	if parseError != nil {
		return 0
	}
	return value
}

func describe(text string) string {
	maxInt := math.MaxInt // want `Identifier "maxInt" should not end with "Int"\. Use "Integer" for an integer, or a name saying it means an interrupt\.`
	wide, parseError := strconv.ParseInt(text, 10, 64)
	if parseError != nil || wide > int64(maxInt) {
		return strconv.Itoa(maxInt)
	}
	return strconv.FormatInt(wide, 16)
}

// counter is a math/rand Source, so its Int63 is the interface's name and judged where math/rand declares it.
type counter struct {
	next int64
}

func (source *counter) Int63() int64 {
	source.next++
	return source.next
}

func (source *counter) Seed(seed int64) {
	source.next = seed
}

func (source *counter) readInt32() int32 { // want `Identifier "readInt32" abbreviates "Int"\. Use "Integer" for an integer, or a name saying it means an interrupt\.`
	return int32(source.Int63())
}

var _ rand.Source = (*counter)(nil)

// bytesToBigInt and toInt32 quote a platform's whole name, JavaScript's BigInt and ECMAScript's ToInt32, which an
// interpreter written in Go names as it implements them.
func bytesToBigInt(bytes []byte) *big.Int {
	return new(big.Int).SetBytes(bytes)
}

func toInt32(value float64) int32 {
	return int32(int64(value))
}

// amount embeds math/big's Int, a field named for the platform's type.
type amount struct {
	big.Int
}

type table struct {
	intValue     int   // want `Identifier "int" should not be abbreviated\. Use "Integer" for an integer, or a name saying it means an interrupt\.`
	ints         []int // want `Identifier "ints" should not be abbreviated\. Use "Integers" for integers, or a name saying it means interrupts\.`
	small        int8
	unsigned     uint64
	int64Count   int64
	integer      int
	interval     float64
	internal     bool
	isInterface  bool
	intent       string
	hint         string
	printedLines int
	endpoint     string
}
