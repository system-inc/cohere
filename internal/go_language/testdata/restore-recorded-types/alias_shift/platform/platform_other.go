//go:build !windows

package platform

type Word = uint64

func Get() Word { return 1 }
