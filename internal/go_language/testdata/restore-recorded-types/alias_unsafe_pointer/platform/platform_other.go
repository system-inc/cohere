//go:build !windows

package platform

import "unsafe"

type Addr = unsafe.Pointer

func Get() Addr { return nil }
