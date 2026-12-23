//go:build !windows

package platform

type Code = rune

func Get() Code { return 1 }
