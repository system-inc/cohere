package reader

import (
	"fmt"

	"example.com/recordedtypes/defined_printf/platform"
)

func G() { fmt.Printf("%d\n", platform.Get()) }
