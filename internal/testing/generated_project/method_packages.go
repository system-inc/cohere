package generated_project

import (
	"fmt"
	"strings"
)

// usedWorkersPath is the project's file that imports a class of each of the packages methodPackageFiles makes.
const usedWorkersPath = "source/packages/UsedWorkers.ts"

/*
 * methodPackageFiles is methodPackages installed packages with count classes among them, in declaration files of
 * classesInFile each that the package's index exports whole. The program imports one class of each package by a file of
 * its own, so it loads every declaration and names few of them, as a real one does.
 */
func methodPackageFiles(count int) []File {
	indexes := make([]strings.Builder, methodPackages)
	var files []File
	for first := 0; first < count; first += classesInFile {
		number := first / classesInFile
		var written strings.Builder
		for class := first; class < min(first+classesInFile, count); class++ {
			written.WriteString(methodClass(class).text())
		}
		name := fmt.Sprintf("workers-%03d", number)
		files = append(files, File{
			Path: "node_modules/" + methodPackageName(number%methodPackages) + "/" + name + ".d.ts",
			Text: written.String(),
		})
		indexes[number%methodPackages].WriteString("export * from './" + name + "';\n")
	}
	var used strings.Builder
	var named []string
	for number := range methodPackages {
		if indexes[number].Len() == 0 {
			continue
		}
		class := methodClass(number * classesInFile)
		used.WriteString("import type { " + class.name() + " } from '" + class.packageName() + "';\n")
		named = append(named, class.name())
		folder := "node_modules/" + methodPackageName(number) + "/"
		files = append(files,
			File{Path: folder + "index.d.ts", Text: indexes[number].String()},
			File{Path: folder + "package.json", Text: `{ "name": "` + methodPackageName(number) +
				`", "version": "1.0.0", "types": "index.d.ts" }` + "\n"})
	}
	used.WriteString("\nexport type UsedWorkersType =\n    | " + strings.Join(named, "\n    | ") + ";\n")
	return append(files, File{Path: usedWorkersPath, Text: used.String()})
}
