//go:build !windows

package platform

import "bytes"

type Holder struct{ *bytes.Buffer }

func (*Holder) String() string { return "" }
