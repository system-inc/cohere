package project

import "io/fs"

// ownedHere reports whether information, a file already at the overlay copy's name, may be used as it stands. On
// Windows a file's access is in its access control list, which its mode doesn't show, so none is: the copy is written
// afresh each run, at the same name, which keeps every key that reads `GOFLAGS` still (#rtdekb1).
func ownedHere(fs.FileInfo) bool {
	return false
}
