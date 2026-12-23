package replace

import "golang.org/x/sys/unix"

// swap exchanges the files two paths name, in one step: each name holds what the other did, and neither is ever absent.
func swap(one string, other string) error {
	return unix.RenamexNp(one, other, unix.RENAME_SWAP)
}
