// Package linked declares a function whose local name a //go:linkname in another of its files gives the linker, which
// matches it by its spelling, and one beside it that no directive names.
package linked

func clockSrc() int64

func clockBuf() int64 { return clockSrc() } // want `Identifier "clockBuf" abbreviates "Buf"\. Use "clockBuffer"\.`
