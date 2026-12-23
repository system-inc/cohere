//go:build !windows

package platform

type Offset = int32

type File struct{ X int }

func (*File) Seek(offset Offset, whence int) (int64, error) { return 0, nil }
