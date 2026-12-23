package reader

import (
	"testing"

	"example.com/recordedtypes/pointer_methods/platform"
)

func TestOpen(t *testing.T) { platform.Open("a") }
