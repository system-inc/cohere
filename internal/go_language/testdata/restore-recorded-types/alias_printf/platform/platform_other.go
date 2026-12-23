//go:build !windows

package platform

type Handle = int

func Get() Handle { return 0 }
