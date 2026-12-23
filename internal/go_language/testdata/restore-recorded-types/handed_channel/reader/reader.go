package reader

import (
	"encoding/binary"
	"io"

	"example.com/recordedtypes/handed_channel/platform"
)

func Send(writer io.Writer) error {
	return binary.Write(writer, binary.LittleEndian, platform.Values())
}
