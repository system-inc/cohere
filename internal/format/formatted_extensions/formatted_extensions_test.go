package formatted_extensions

import "testing"

func TestAFileIsHeldByItsExtensionInAnyCase(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"README.md":           true,
		"settings.JSONC":      true,
		"source/Dog.a":        true,
		"source/Page.d.ts":    true,
		"source/main.go":      false,
		"source/Engine.swift": false,
		"Makefile":            false,
		"md":                  false,
	} {
		if Holds(name) != want {
			test.Errorf("cohere formats %s: %t, want %t", name, !want, want)
		}
	}
}
