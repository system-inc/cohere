//go:build placedoracle

package main

import "example.com/tool/internal/thing"

// alphaURL is where the alpha oracle reads from, and its initialism is the planted finding.
var alphaURL = "alpha"

func init() {
	thing.Register(alphaURL)
}
