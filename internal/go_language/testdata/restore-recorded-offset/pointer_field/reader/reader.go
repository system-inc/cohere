package reader

import (
	"sync/atomic"

	"example.com/recordedoffset/pointer_field/platform"
)

func Add(counters *platform.Counters) { atomic.AddInt64(&counters.Total, 1) }
