//go:build !windows

package platform

type Fd = int

func Get() Fd { return 1 }
