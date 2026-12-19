package driver

import (
	"sync"
)

// plantedPanicBinary is this command built with the cohere_planted_panic tag, once for the package run, and removed
// by TestMain, as sharedBinary is. Two tests run it, this file's and TestOpenCrash, and each built its own (#e9fn8ey).
var plantedPanicBinary struct {
	once       sync.Once
	directory  string
	path       string
	output     []byte
	buildError error
}
