package reader

import (
	"example.com/recordedtypes/pointer_field_tags/platform"
)

type Order struct {
	Item *platform.Item `xml:"item"`
}
