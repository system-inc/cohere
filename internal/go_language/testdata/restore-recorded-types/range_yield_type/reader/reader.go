package reader

import (
	"fmt"

	"example.com/recordedtypes/range_yield_type/platform"
)

func Print() {
	for item := range platform.Items() {
		fmt.Printf("%s\n", item)
	}
}
