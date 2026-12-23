package platform

type Word = uint32

type Reader interface{ Get() Word }

type Source struct{ Value int }

func (Source) Get() uint32 { return 0 }
