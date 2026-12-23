package reader

import (
	"io"

	"example.com/recordedtypes/alias_parameter/platform"
)

func G(file *platform.File) error {
	_, seekError := file.Seek(io.SeekStart, 0)
	return seekError
}
