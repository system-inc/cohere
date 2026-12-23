//go:build !windows

package platform

type Width interface{ ~uint64 }

type Bits interface{ Width }
