//go:build !windows

package platform

type Inner = []uint64

type Word = Inner

type Reader interface{ Get() Word }

type Source struct{ Value int }

func (Source) Get() []uint32 { return nil }
