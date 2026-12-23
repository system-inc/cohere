//go:build !windows

package platform

type Small interface{ ~int8 }
