package module_roots

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
	"github.com/system-inc/cohere/internal/text"
)

// packageScriptRunners are the programs a package.json script starts a file with, its first word that is no flag.
var packageScriptRunners = []string{"node", "tsx"}

// packageScriptPreloadFlags are node's flags whose value is a module it loads before the script's own, written as
// the next word or after `=`.
var packageScriptPreloadFlags = []string{"--import", "--require", "-r"}

// packageScriptValueFlags are node's other flags that take the next word as their value, so that word is never read
// as the file a script runs.
var packageScriptValueFlags = []string{
	"--conditions", "-C", "--env-file", "--env-file-if-exists", "--experimental-loader", "--loader", "--input-type",
	"--test-name-pattern", "--title", "--watch-path",
}

// packageScriptSeparators split a script into the commands a shell runs one after another.
var packageScriptSeparators = []string{"&&", "||", ";", "|", "&"}

// packageManifest is what PackageEntries reads of a package.json: the fields that name how its package is started.
type packageManifest struct {
	Bin     json.RawMessage   `json:"bin"`
	Main    string            `json:"main"`
	Exports json.RawMessage   `json:"exports"`
	Scripts map[string]string `json:"scripts"`
}

// PackageEntries are the files a package.json of the project names as how its package is started, each absolute and
// normalized: its `bin`, `main` and every path its `exports` names, a script's direct target (`node ./x.mts`, `tsx
// ./x.ts`), and a module a script preloads with node's `--import` or `--require`, on node's command line or in its
// `NODE_OPTIONS`. Like Next's route files, each is
// started with no importer, so its top level is its program's start.
//
// The package.json files read are the project root's and each one in a folder between a file of fileNames and the
// root, read through fileSystem, the program's own, so a run cache records each read and each looked for and absent.
// A package.json above the root names files as the repository vendoring the project starts them, which says nothing
// of the project from its own root, so it is never read. A path is read from its package.json's own folder. A path
// with a `*` pattern or a `file:` URL names no one file of the project, and is left, and so is a module a script
// preloads by a package's name.
func PackageEntries(fileSystem vfs.FS, projectRoot string, fileNames []string) []string {
	root := tspath.NormalizePath(projectRoot)
	directories := []string{root}
	seen := map[string]bool{root: true}
	for _, fileName := range fileNames {
		directory := tspath.GetDirectoryPath(tspath.NormalizePath(fileName))
		for strings.HasPrefix(directory, root+"/") && !seen[directory] {
			seen[directory] = true
			directories = append(directories, directory)
			directory = tspath.GetDirectoryPath(directory)
		}
	}
	var entries []string
	for _, directory := range directories {
		manifestPath, rooted := tspath.TryRootedFilePathFromAbsolute(tspath.CombinePaths(directory, "package.json"))
		if !rooted {
			continue
		}
		contents, read := fileSystem.ReadFile(manifestPath)
		if !read {
			continue
		}
		var manifest packageManifest
		if json.Unmarshal([]byte(contents), &manifest) != nil {
			continue
		}
		for _, named := range manifestEntries(manifest) {
			if entry, isFile := packageEntryPath(directory, named); isFile && !slices.Contains(entries, entry) {
				entries = append(entries, entry)
			}
		}
	}
	slices.Sort(entries)
	return entries
}

// manifestEntries are the paths one package.json names as its package's entries, as written.
func manifestEntries(manifest packageManifest) []string {
	named := jsonStrings(manifest.Bin)
	if manifest.Main != "" {
		named = append(named, manifest.Main)
	}
	named = append(named, jsonStrings(manifest.Exports)...)
	for _, name := range slices.Sorted(maps.Keys(manifest.Scripts)) {
		named = append(named, scriptEntries(manifest.Scripts[name])...)
	}
	return named
}

// jsonStrings are every string a field holds: the field itself, or each string at any depth of its object or array,
// as `bin` names one file or several by command and `exports` nests its paths under subpaths and conditions.
func jsonStrings(field json.RawMessage) []string {
	if len(field) == 0 {
		return nil
	}
	var text string
	if json.Unmarshal(field, &text) == nil {
		return []string{text}
	}
	var elements []json.RawMessage
	if json.Unmarshal(field, &elements) == nil {
		var found []string
		for _, element := range elements {
			found = append(found, jsonStrings(element)...)
		}
		return found
	}
	var members map[string]json.RawMessage
	if json.Unmarshal(field, &members) != nil {
		return nil
	}
	var found []string
	for _, key := range slices.Sorted(maps.Keys(members)) {
		found = append(found, jsonStrings(members[key])...)
	}
	return found
}

// scriptEntries are the files one script starts, whatever the script is named, `postinstall` as much as `start`: in
// each command, the modules a `NODE_OPTIONS=...` environment word preloads, and after the environment words and an
// `npx`, a runner of packageScriptRunners, the modules its preload flags name, and the first word after it that is no
// flag or a flag's value, the file it runs.
func scriptEntries(script string) []string {
	commands := []string{script}
	for _, separator := range packageScriptSeparators {
		var split []string
		for _, command := range commands {
			split = append(split, strings.Split(command, separator)...)
		}
		commands = split
	}
	var entries []string
	for _, command := range commands {
		words := shellWords(command)
		start := 0
		for start < len(words) && (words[start] == "npx" ||
			(strings.Contains(words[start], "=") && !strings.HasPrefix(words[start], "-"))) {
			if options, isNodeOptions := strings.CutPrefix(words[start], "NODE_OPTIONS="); isNodeOptions {
				entries = append(entries, runnerEntries(text.WhitespaceFields(options))...)
			}
			start++
		}
		if start == len(words) || !slices.Contains(packageScriptRunners, path.Base(words[start])) {
			continue
		}
		entries = append(entries, runnerEntries(words[start+1:])...)
	}
	return entries
}

// shellWords splits one command into its words as a shell does for these scripts: at whitespace outside quotes, with
// each quote dropped, so `NODE_OPTIONS='--import ./x.mts'` is one word whose value holds both of its own.
func shellWords(command string) []string {
	var words []string
	var word strings.Builder
	inWord := false
	var quote rune
	for _, character := range command {
		switch {
		case quote != 0 && character == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(character)
		case character == '\'' || character == '"':
			quote = character
			inWord = true
		case text.IsWhitespace(character):
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(character)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words
}

// runnerEntries are the files a runner's arguments name: each preload flag's value that is a path, and the first
// argument that is no flag, after which every word is the script's own. A preload's value is a module specifier, so
// one written as a package's name names a package and is left; a runner's script is a path however it is written.
func runnerEntries(arguments []string) []string {
	var entries []string
	preloaded := func(value string) {
		if strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../") || strings.HasPrefix(value, "/") {
			entries = append(entries, value)
		}
	}
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		flag, value, joined := strings.Cut(argument, "=")
		switch {
		case slices.Contains(packageScriptPreloadFlags, flag) && joined:
			preloaded(value)
		case slices.Contains(packageScriptPreloadFlags, argument) && index+1 < len(arguments):
			index++
			preloaded(arguments[index])
		case slices.Contains(packageScriptValueFlags, argument):
			// The next word is this flag's value, never the script.
			index++
		case strings.HasPrefix(argument, "-"):
			// A flag with no value of its own, `--test` or `--watch`, or one whose value follows `=`.
		default:
			return append(entries, argument)
		}
	}
	return entries
}

// packageEntryPath is a path a package.json in directory names, absolute and normalized, and whether it can name one
// file of the project: a `*` pattern names several, and a URL is no path.
func packageEntryPath(directory string, named string) (string, bool) {
	if named == "" || strings.Contains(named, "*") || strings.Contains(named, ":") {
		return "", false
	}
	return tspath.NormalizePath(tspath.CombinePaths(directory, named)), true
}
