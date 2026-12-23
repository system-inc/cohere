package platform

import "encoding/xml"

type Item struct {
	XMLName xml.Name `xml:"thing"`
}
