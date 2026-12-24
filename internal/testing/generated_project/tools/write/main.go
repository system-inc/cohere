// Command write writes a generated project (internal/testing/generated_project) for a measurement or a cache's proof to
// run cohere over.
//
//	write --folder <new folder> --size <files> --seed <number> [--recursive] [--walked] [--patterns]
//	write --folder <new folder> --size <files> --seed <number> --commits <number>
//
// With --commits the folder is a git repository instead, holding the project with files whose fixes wait and that many
// commits after it (generated_project.Series), for cohere-cache-proof to walk. Without it:
//
// It writes the project below `project`, each edit's files alone below `edits/<name>`, so an edit is made by copying
// them over the project, and edits.txt: a line for each edit, its name, how many findings of
// generated_project.FindingsRule the project holds after it, and each path it changes.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/testing/generated_project"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command, given its arguments and streams, and returns its exit code.
func run(arguments []string, output io.Writer, errorOutput io.Writer) int {
	flags := flag.NewFlagSet("write", flag.ContinueOnError)
	flags.SetOutput(errorOutput)
	folder := flags.String("folder", "", "a new folder for the project and its edits")
	size := flags.Int("size", 2000, "how many TypeScript files the project has")
	seed := flags.Uint64("seed", 1, "what the project is made from")
	recursive := flags.Bool("recursive", false, "add literals of types that hold themselves, handed to wider ones")
	walked := flags.Bool("walked", false, "have every file hold what makes the rules' flow walk go far")
	patterns := flags.Bool("patterns", false, "have every file declare a component that takes values apart by patterns")
	commits := flags.Int("commits", 0, "make a git repository, with this many commits after the project's own")
	if parseError := flags.Parse(arguments); parseError != nil {
		return 2
	}
	extras := generated_project.Extras{Recursive: *recursive, Walked: *walked, Patterns: *patterns}
	write := func() error { return writeProject(*folder, *size, *seed, extras) }
	if *commits > 0 {
		write = func() error { return writeSeries(*folder, *size, *seed, extras, *commits) }
	}
	if writeError := write(); writeError != nil {
		// Ignored: the exit code says the same, and a stderr that can't be written has nowhere else to go.
		_, _ = fmt.Fprintf(errorOutput, "write: %v\n", writeError)
		return 1
	}
	// Ignored: the project is written, and the line only says where.
	_, _ = fmt.Fprintf(output, "%d files from seed %d in %s\n", *size, *seed, *folder)
	return 0
}

// refuseInUse refuses a folder that isn't named or already holds something.
func refuseInUse(folder string) error {
	if folder == "" {
		return fmt.Errorf("--folder is needed")
	}
	if entries, readError := os.ReadDir(folder); readError == nil && len(entries) != 0 {
		return fmt.Errorf("%s already holds files", folder)
	}
	return nil
}

// writeSeries makes folder, which holds nothing yet, a repository of the project and commits after it. A series adds
// files of its own and takes no extras, so any is refused rather than left out unsaid.
func writeSeries(folder string, size int, seed uint64, extras generated_project.Extras, commits int) error {
	if extras != (generated_project.Extras{}) {
		return fmt.Errorf("--commits makes a project without --recursive, --walked or --patterns")
	}
	if useError := refuseInUse(folder); useError != nil {
		return useError
	}
	made, seriesError := generated_project.Series(size, seed, commits)
	if seriesError != nil {
		return seriesError
	}
	return generated_project.WriteRepository(folder, made)
}

// writeProject writes the project and its edits below folder, which holds nothing yet.
func writeProject(folder string, size int, seed uint64, extras generated_project.Extras) error {
	if useError := refuseInUse(folder); useError != nil {
		return useError
	}
	project, generateError := generated_project.Generate(size, seed, extras)
	if generateError != nil {
		return generateError
	}
	if projectError := generated_project.Write(filepath.Join(folder, "project"), project.Files); projectError != nil {
		return projectError
	}
	var listed strings.Builder
	for _, edit := range project.Edits {
		editError := generated_project.Write(filepath.Join(folder, "edits", edit.Name), edit.Files)
		if editError != nil {
			return editError
		}
		fmt.Fprintf(&listed, "%s %d", edit.Name, len(project.Finds)+len(edit.Finds)-len(edit.Clears))
		for _, file := range edit.Files {
			fmt.Fprintf(&listed, " %s", file.Path)
		}
		listed.WriteString("\n")
	}
	return os.WriteFile(filepath.Join(folder, "edits.txt"), []byte(listed.String()), 0o644)
}
