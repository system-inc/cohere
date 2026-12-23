//go:build !windows

package platform

type Word = uint64

type Reader interface{ Get() Word }

type Source struct{ Value int }

func (Source) Get() uint32 { return 0 }
