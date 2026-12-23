package platform

import "example.com/recordedtypes/alias_in_another_package/word"

type Reader interface{ Get() word.Word }

type Source struct{ Value int }

func (Source) Get() uint32 { return 0 }
