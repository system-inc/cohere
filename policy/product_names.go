package policy

import (
	"bytes"
	_ "embed"
)

// ProductNames.json is the products whose projects run our shared libraries and the spellings of each product's name,
// read by nexus/boundary-no-product-name through internal/text_rules/product_names, which checks the file and panics at
// init on one it refuses (#4de1x11).
//
//go:embed ProductNames.json
var productNamesFile []byte

// ProductNamesFile is ProductNames.json exactly as embedded. A copy, so a caller that writes into it cannot change what
// the next caller reads.
func ProductNamesFile() []byte {
	return bytes.Clone(productNamesFile)
}
