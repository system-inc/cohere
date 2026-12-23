//go:build !windows

package platform

import "reflect"

type H *reflect.SliceHeader

func Get() H { return nil }
