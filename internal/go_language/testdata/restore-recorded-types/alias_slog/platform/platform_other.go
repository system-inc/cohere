//go:build !windows

package platform

type Key = string

func Get() Key { return "k" }
