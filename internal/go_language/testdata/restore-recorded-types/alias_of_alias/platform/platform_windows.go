package platform

type Inner = []uint32

type Word = Inner

type Reader interface{ Get() Word }

type Source struct{ Value int }

func (Source) Get() []uint32 { return nil }
