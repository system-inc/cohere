//go:build go1.23

// A file tagged Go 1.23 in a module at Go 1.22, whose standard library is then the tag's.
package differences

import "time"

// Found by neither: the file's standard library is Go 1.23's.
func taggedNewer() {
	<-time.Tick(time.Second)
}
