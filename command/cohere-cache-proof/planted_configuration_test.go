package main

import (
	"path"
	"strings"
	"testing"
)

// TestEveryPlantedConfigurationIsLaidFormatted: a tsconfig laid on one line is formatted by each run that writes, whose
// answers are then of options that are gone once the case is put back, so it would test no cache on those roads. One of
// several lines is taken as formatted, and the empty rule catches any other.
func TestEveryPlantedConfigurationIsLaidFormatted(test *testing.T) {
	test.Parallel()
	cases, readError := readPlantedCases()
	if readError != nil {
		test.Fatal(readError)
	}
	laid := map[string]string{"the default": plantedConfiguration}
	for _, planted := range cases {
		for _, file := range planted.files {
			if name := path.Base(file.Name); strings.HasPrefix(name, "tsconfig") {
				laid[planted.name+", "+file.Name] = string(file.Data)
			}
		}
	}
	if len(laid) < 2 {
		test.Fatal("no case lays a tsconfig, so this read none")
	}
	for name, text := range laid {
		if strings.Contains(text, "compilerOptions") && !strings.Contains(text, "\n    \"") {
			test.Errorf("%s: its tsconfig is laid on one line: lay it as cohere formats it", name)
		}
	}
}
