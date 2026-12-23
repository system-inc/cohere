package reader

import (
	"fmt"

	"example.com/recordedtypes/alias_printf/platform"
)

func G() { fmt.Printf("%d\n", platform.Get()) }
