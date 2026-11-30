// Command generate_theme captures the theme Tailwind itself resolved for a corpus of
// stylesheets, so that the Go port in internal/lint/rules/tailwind/collapse/theme.go is tested against measurements
// rather than against a reading of the TypeScript source.
//
// Usage:
//
//	go run ./internal/lint/rules/tailwind/tools/generate_theme \
//	    -package-root <tailwindcss package> [-stylesheets <corpus.json>] [-output <directory>] [-check]
//
// The fixture is kept as plain parts under 50 KB, as every recorded file is (#7nf1r8v): the document
// the Node side prints is cut by recorded.Split into part_<n>.json files in the -output directory,
// collapse/testdata/theme_fixtures by default, which the tests read back through recorded.Join.
//
// The distinction this tool enforces is the one generate_data_type and generate_css_parser
// enforce, and for this component it lands on the ignored-key map. Reading the source suggests
// `--font` names every key starting `--font-`; asking Tailwind says `--font-weight-*` and
// `--font-size-*` are excluded, so a repository's `--color` namespace holds 567 keys while
// `keysInNamespaces(['--color'])` returns 558. A port that missed the map returns nine extra keys
// under a namespace, which is plausible on inspection and wrong on every lookup that walks them.
//
// `-stylesheets` names a JSON array of `{name, path}` so the corpus carries whole design systems'
// themes and their `@import` graphs, which is what the exit criterion asks for: the argument for this
// port is that two repositories on the same Tailwind resolve different themes, and that is only
// checkable against two of them. Without it only the synthetic branch-coverage cases are captured, and
// the fixture holds no repository case to compare. stylesheets.json beside this file names the two
// themes written in cohere, the public theme and the planted repository's (#pg78xtp), by paths relative
// to the repository root, which is where the tool runs from; a path inside this repository is recorded
// relative to its root, so the fixture reads the same on every machine (#sycrdr6). The public theme's
// copy, collapse/testdata/theme_fixtures_public, is the same run with stylesheets_public.json, which names
// the public theme alone (#f598zk0). Regenerate both from the repository root with:
//
//	go run ./internal/lint/rules/tailwind/tools/generate_theme -package-root <tailwindcss package> \
//	    -stylesheets internal/lint/rules/tailwind/tools/generate_theme/stylesheets.json
//	go run ./internal/lint/rules/tailwind/tools/generate_theme -package-root <tailwindcss package> \
//	    -stylesheets internal/lint/rules/tailwind/tools/generate_theme/stylesheets_public.json \
//	    -output internal/lint/rules/tailwind/collapse/testdata/theme_fixtures_public
//
// `-check` regenerates and fails when any committed part differs from what the document splits into
// now, or a part is left past them, which is what makes a
// Tailwind upgrade that changes theme resolution show up as a failing gate instead of a silent
// behavior change. Like the other internal/lint/rules/tailwind/tools/generate_* tools, nothing invokes it
// automatically; it is a manual gate.
//
// Node is required to run it and never to use the result.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/system-inc/cohere/internal/testing/recorded"
)

func main() {
	packageRoot := flag.String(
		"package-root",
		"",
		"path to the tailwindcss package root (the directory holding package.json)",
	)
	stylesheets := flag.String(
		"stylesheets",
		"",
		"path to a JSON array of {name, path} naming real repository stylesheets to include",
	)
	output := flag.String(
		"output",
		filepath.Join("internal", "lint", "rules", "tailwind", "collapse", "testdata", "theme_fixtures"),
		"the directory to write the fixture's parts into",
	)
	check := flag.Bool("check", false, "regenerate and fail if the committed parts disagree")
	flag.Parse()

	if *packageRoot == "" {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintln(os.Stderr, "-package-root is required")
		os.Exit(2)
	}

	generated, enumerateError := enumerate(*packageRoot, *stylesheets)
	if enumerateError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "enumerate: %v\n", enumerateError)
		os.Exit(1)
	}

	parts, splitError := recorded.Split(generated, recorded.PartLimit)
	if splitError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "split: %v\n", splitError)
		os.Exit(1)
	}

	if *check {
		if checkError := recorded.CheckParts(*output, parts); checkError != nil {
			// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
			fmt.Fprintf(os.Stderr, "%v; rerun without -check and read the diff\n", checkError)
			os.Exit(1)
		}
		// Ignored: the check has passed, and the exit code says so whether or not this lands.
		fmt.Fprintf(os.Stderr, "%s matches Tailwind, %d parts\n", *output, len(parts))
		return
	}

	if writeError := recorded.WriteParts(*output, parts); writeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *output, writeError)
		os.Exit(1)
	}

	var summary struct {
		TailwindVersion     string `json:"tailwindVersion"`
		SyntheticCaseCount  int    `json:"syntheticCaseCount"`
		RepositoryCaseCount int    `json:"repositoryCaseCount"`
		Cases               []struct {
			Name   string `json:"name"`
			Source string `json:"source"`
			Theme  struct {
				Size             int `json:"size"`
				NamespaceResults []struct {
					Namespace string `json:"namespace"`
				} `json:"namespaceResults"`
				Resolutions        []json.RawMessage `json:"resolutions"`
				ResolveWithResults []json.RawMessage `json:"resolveWithResults"`
			} `json:"theme"`
		} `json:"cases"`
	}
	if decodeError := json.Unmarshal(generated, &summary); decodeError != nil {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		fmt.Fprintf(os.Stderr, "summarize: %v\n", decodeError)
		os.Exit(1)
	}

	// The per-repository line is the measurement the whole port argues from, so it is printed
	// rather than folded into a total: two numbers that differ say more than one number that does
	// not.
	// Ignored: what it reports is already written, and a summary that cannot reach the terminal changes none of it.
	fmt.Fprintf(
		os.Stderr,
		"wrote %s in %d parts: tailwind %s, %d synthetic and %d repository cases\n",
		*output, len(parts), summary.TailwindVersion, summary.SyntheticCaseCount, summary.RepositoryCaseCount,
	)
	for _, aCase := range summary.Cases {
		if aCase.Source != "repository" {
			continue
		}
		// Ignored: the rest of the same summary, which changes nothing already written.
		fmt.Fprintf(
			os.Stderr,
			"  %s: %d theme entries, %d namespaces, %d resolutions, %d resolveWith answers\n",
			aCase.Name,
			aCase.Theme.Size,
			len(aCase.Theme.NamespaceResults),
			len(aCase.Theme.Resolutions),
			len(aCase.Theme.ResolveWithResults),
		)
	}
}

// enumerate runs the Node side and returns its JSON.
//
// Tailwind is JavaScript and there is no faithful way to ask it these questions from Go. The
// boundary is here, at generation time, and never at lint time: the committed fixture is what the
// test reads.
func enumerate(packageRoot, stylesheets string) ([]byte, error) {
	directory, toolDirectoryError := toolDirectory()
	if toolDirectoryError != nil {
		return nil, toolDirectoryError
	}
	script := filepath.Join(directory, "enumerate.mjs")

	arguments := []string{script, packageRoot}
	if stylesheets != "" {
		arguments = append(arguments, stylesheets)
	}

	command := exec.Command("node", arguments...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	if runError := command.Run(); runError != nil {
		return nil, fmt.Errorf("node %s: %w\n%s", script, runError, stderr.String())
	}
	return stdout.Bytes(), nil
}
