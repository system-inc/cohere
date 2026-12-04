//go:build placedoracle

package main

import "example.com/tool/internal/thing"

//cohere:ignore cohere-go/consistency-no-uppercase-initialism the beta oracle's name is upstream's spelling
var betaID = "beta"

func init() {
	thing.Register(betaID)
}
