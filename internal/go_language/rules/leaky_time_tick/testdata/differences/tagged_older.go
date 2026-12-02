//go:build go1.21

// A file tagged Go 1.21 in a module at Go 1.22, whose standard library is then the module's, the oldest that builds it.
package differences

import "time"

// Found by both: the file's standard library is Go 1.22's.
func taggedOlder() {
	<-time.Tick(time.Second)
}
