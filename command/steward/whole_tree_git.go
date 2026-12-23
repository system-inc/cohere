package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A whole tree reader that starts git (#tbhxvrw): project.ReadWorkspace at a go.work root lists the worktree's
// submodules with `git ls-files --stage -z` (project.GitlinksOf), so a test that reads a workspace starts git. Its key
// and its proof take in that one child the way they take in go (whole_tree_go.go): the build of the readers says the
// git its `PATH` finds (boxWholeTreeGitMarker), and the wrapper's `PATH` names a directory of the job's own holding one
// script, git, that runs that git with its system and user configuration sealed, trusting the readers' tree alone
// (wholeTreeGitTrusting), and only as the reader allows (wholeTreeGit.script). git's own
// directory never goes on a `PATH`: on a Mac it is the Command Line Tools' bin, cc, clang and python3 beside it. On a
// Mac the git a `PATH` finds is usually /usr/bin/git, xcrun's stand-in, which picks a real git by `DEVELOPER_DIR` or
// xcode-select, so there the key holds the real git xcrun names and the script runs it with that `DEVELOPER_DIR`.

// boxWholeTreeGitMarker opens each line a build of the whole tree readers says of the git its `PATH` finds: `path`
// followed by where `command -v git` found it, `version` by what that git's `--version` answers, `system` by `go env
// GOHOSTOS`, and on darwin `developer` by `xcode-select -p`, `xcrun` by `xcrun --find git`, the real git behind
// macOS's stand-in, and `xcrun-version` by that git's `--version` (wholeTreeGitBlock). A build whose `PATH` holds no
// git says no path.
const boxWholeTreeGitMarker = "steward-gate: whole tree git "

// wholeTreeGit is the git a reader's test starts, as the build of the readers found it: path, the real file its
// `PATH` names, or on darwin the one xcrun names when that is xcrun's stand-in; version, its `git --version`; digest,
// the sha256 of that file's bytes, so a git replaced in place under the same version moves the key; run, the line
// that runs that path sealed and trusting the readers' tree (wholeTreeGitTrusting), which every reader's script ends
// in (script); and keyedRun, that line with git's path, the developer directory and the tree written as keyedGitTool,
// keyedDeveloperDirectory and keyedTreeRole, which is what a key holds of it (keyedScript), since its version and
// digest say what git is wherever it lies, and the tree is the one the key reads wherever it lies (#zbaxvhs).
type wholeTreeGit struct {
	path     string
	version  string
	digest   string
	run      string
	keyedRun string
}

// keyedGitTool, keyedCcTool and keyedDeveloperDirectory are what a tool script's key holds in place of the tool's
// real path and the developer directory it runs in, each of which its digest, or its linker's, says by what it is.
const (
	keyedGitTool            = "<git>"
	keyedCcTool             = "<cc>"
	keyedDeveloperDirectory = "<the developer directory>"
)

// script is the one file of the directory the wrapper's `PATH` adds for a reader whose test may start git as
// invocations allow, each the exact arguments after git (whole_tree_readers.Reader.GitArguments): it refuses every
// other invocation, saying its arguments and exiting 97, so a git use the key doesn't stand on fails loudly rather than
// answering from objects and refs no part of the key holds, and runs git for the ones allowed. Its bytes carry the
// allowlist, so the key holds it with the script (wholeTreeKey).
func (git *wholeTreeGit) script(invocations [][]string) string {
	return gitScriptRunning(git.run, invocations)
}

// keyedScript is script as a key holds it, ending in keyedRun.
func (git *wholeTreeGit) keyedScript(invocations [][]string) string {
	return gitScriptRunning(git.keyedRun, invocations)
}

// gitScriptRunning is the git script for invocations (wholeTreeGit.script), ending in run.
func gitScriptRunning(run string, invocations [][]string) string {
	allowed := []string{}
	for _, arguments := range invocations {
		// Each argument by position and their count, so no argument split or joined another way passes.
		condition := fmt.Sprintf(`[ "$#" -eq %d ]`, len(arguments))
		for index, argument := range arguments {
			condition += fmt.Sprintf(` && [ "${%d}" = %s ]`, index+1, shellQuoted(argument))
		}
		allowed = append(allowed, "{ "+condition+"; }")
	}
	if len(allowed) == 0 {
		allowed = []string{"false"}
	}
	return "#!/bin/sh\nif ! { " + strings.Join(allowed, " || ") + "; }; then\n" +
		"  echo \"steward: this reader's key allows no git $*\" >&2\n  exit 97\nfi\n" + run
}

// gitHeldOutOfTree is script, a git script (wholeTreeGit.script), refusing first, exit 97, a git started in the tree
// whose real path is tree, or handed a `GIT_DIR`, `GIT_WORK_TREE` or `GIT_INDEX_FILE` that lies in it, for a reader
// raced apart from the tree (whole_tree_readers.Reader.RacedApart, #5ym5e6a): git lists the index's every name and no
// test log shows that it did, and such a reader's key holds none of them. Each variable is resolved from where git
// starts, so a relative path or one through a link is read as where it leads, and a link to a file is refused, since
// the shell can't say where it leads. It uses only the shell's own words, as
// its `PATH` may hold no other tool, and its bytes carry the rule, so the key holds it with the script.
func gitHeldOutOfTree(script string, tree string) string {
	return strings.Replace(script, "#!/bin/sh\n", "#!/bin/sh\ntree="+shellQuoted(tree)+`
refuseInside() {
  case "$1" in "$tree"|"$tree"/*)
    echo "steward: this reader's -race run holds git out of the tree, and $2" >&2
    exit 97 ;;
  esac
}
refuseInside "$(pwd -P)" "it ran in $(pwd -P)"
for named in "${GIT_DIR-}" "${GIT_WORK_TREE-}" "${GIT_INDEX_FILE-}"; do
  [ -n "$named" ] || continue
  if [ -h "$named" ] && [ ! -d "$named" ]; then
    echo "steward: this reader's -race run holds git out of the tree, and its environment names $named, a link" >&2
    exit 97
  fi
  directory="$named"
  if [ ! -d "$directory" ]; then
    case "$named" in */*) directory="${named%/*}" ;; *) directory=. ;; esac
  fi
  refuseInside "$(cd "${directory:-/}" 2>/dev/null && pwd -P)" "its environment names $named"
done
`, 1)
}

// wholeTreeGitSealed is what the git script sets before it runs git: no system configuration and no user one, so the
// child reads the repository's own `.git` alone, which a copied tree that is its `HEAD` alone holds as the key names.
var wholeTreeGitSealed = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}

// wholeTreeGitTrusting is what the git script sets beside wholeTreeGitSealed for the readers' tree at tree, the top of
// the repository their git reads (#stewverb). steward whole-tree --through-runner runs a reader's binary as another
// account while the job account owns the checkout, and git refuses another owner's repository as dubious unless
// safe.directory names it, which sealed, nothing else does. These are Loom's terms for that run, agreed on #stewverb:
// safe.directory names the command's own tree by its exact path, never `*` nor a prefix pattern, through git's
// environment configuration, which git reads as the command line's and honours for safe.directory, as it never does
// the repository's own; and core.fsmonitor and core.hooksPath are set to nothing the same way, since either set in
// the repository's config, which the job account writes, would have the other account's git start a program. git
// reads each after the repository's config, so each is the value git uses. Where one account runs the readers and
// owns the tree, as in the integrate job, git never consults safe.directory, and `ls-files --stage -z` starts no hook
// and lists the same index with no monitor, so the readers' answers are the same.
func wholeTreeGitTrusting(tree string) []string {
	return []string{"GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=safe.directory", "GIT_CONFIG_VALUE_0=" + tree,
		"GIT_CONFIG_KEY_1=core.fsmonitor", "GIT_CONFIG_VALUE_1=false",
		"GIT_CONFIG_KEY_2=core.hooksPath", "GIT_CONFIG_VALUE_2=/dev/null"}
}

// readWholeTreeGit is the git the build of the readers said (boxWholeTreeGitMarker), its path resolved through every
// link, for readers run in tree, or why output says none: a build that says no path, no version or no system names no
// git a key could hold, and neither does a darwin build that says no developer directory. On darwin a git that
// resolves into standIns, the directory of macOS's xcrun stand-ins, is read as the real git xcrun named, and one that
// still resolves there is refused, since the git it runs is chosen past what the key holds. Its run line trusts tree
// by its real path, symlinks resolved as git resolves the path it checks, and its keyed line names it keyedTreeRole,
// as the rest of a key does (wholeTreeGitTrusting); a tree with no whole path, or whose last segment is `*`, which git
// reads as a prefix pattern, is refused.
func readWholeTreeGit(output []byte, standIns string, tree string) (*wholeTreeGit, error) {
	said, sayError := wholeTreeSaid(output, boxWholeTreeGitMarker)
	if sayError != nil {
		return nil, sayError
	}
	trusted := resolvedPath(tree)
	if !filepath.IsAbs(trusted) || filepath.Base(trusted) == "*" {
		return nil, fmt.Errorf("the tree %q is no whole path that git's safe.directory names exactly", tree)
	}
	found, version := said["path"], said["version"]
	variables := slices.Concat(wholeTreeGitSealed, wholeTreeGitTrusting(trusted))
	keyedVariables := slices.Concat(wholeTreeGitSealed, wholeTreeGitTrusting(keyedTreeRole))
	switch system := strings.TrimSpace(said["system"]); system {
	case "":
		return nil, fmt.Errorf("the build said no system of its git %s", found)
	case "darwin":
		developer := strings.TrimSpace(said["developer"])
		if developer == "" {
			return nil, fmt.Errorf("the build said no developer directory for its git %s", found)
		}
		if resolved, resolveError := filepath.EvalSymlinks(found); resolveError == nil &&
			filepath.Dir(resolved) == standIns {
			found, version = said["xcrun"], said["xcrun-version"]
		}
		// The stand-in's own choice, and that of any tool the real git runs, follows `DEVELOPER_DIR`, held at the
		// developer directory the build saw.
		variables = append(variables, "DEVELOPER_DIR="+developer)
		keyedVariables = append(keyedVariables, "DEVELOPER_DIR="+keyedDeveloperDirectory)
	}
	resolved, resolveError := wholeTreeRealTool(found, standIns, said["system"])
	if resolveError != nil {
		return nil, fmt.Errorf("its git: %w", resolveError)
	}
	if strings.TrimSpace(version) == "" {
		return nil, fmt.Errorf("the build said no version of the git at %s", resolved)
	}
	run, runError := wholeTreeToolRun(resolved, variables)
	if runError != nil {
		return nil, runError
	}
	keyedRun, keyedError := wholeTreeToolRun(keyedGitTool, keyedVariables)
	if keyedError != nil {
		return nil, keyedError
	}
	digest, digestError := wholeTreeToolDigest(resolved)
	if digestError != nil {
		return nil, digestError
	}
	return &wholeTreeGit{path: resolved, version: strings.TrimSpace(version), digest: digest, run: run,
		keyedRun: keyedRun}, nil
}

// wholeTreeToolDigest is the sha256 of the bytes of the tool at path, in hex.
func wholeTreeToolDigest(path string) (string, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return "", fmt.Errorf("the tool at %s doesn't read: %w", path, readError)
	}
	digest := sha256.Sum256(contents)
	return hex.EncodeToString(digest[:]), nil
}

// wholeTreeRealTool is found, a tool's path the build said, resolved through every link, or why it names no tool a key
// could hold: a path that isn't whole or doesn't resolve, or on system darwin one that resolves into standIns, the
// directory of macOS's xcrun stand-ins, which choose the real tool past what a key holds.
func wholeTreeRealTool(found string, standIns string, system string) (string, error) {
	if !filepath.IsAbs(found) {
		return "", fmt.Errorf("the build said no whole path, only %q", found)
	}
	resolved, resolveError := filepath.EvalSymlinks(found)
	if resolveError != nil {
		return "", fmt.Errorf("%s doesn't resolve: %w", found, resolveError)
	}
	if strings.TrimSpace(system) == "darwin" && filepath.Dir(resolved) == standIns {
		return "", fmt.Errorf("%s is xcrun's stand-in, not the tool it runs", resolved)
	}
	return resolved, nil
}

// wholeTreeToolRun is the line that ends the one file a directory of the job's own holds for a tool a reader's test or
// its go child starts, a script, never a link, since a link would read wherever it points: it sets each of variables,
// a `NAME=value`, and runs the tool's real path with every argument it was handed. A path or a value holding a single
// quote is refused rather than quoted, so the script's bytes are the path's and the values'.
func wholeTreeToolRun(path string, variables []string) (string, error) {
	set := ""
	for _, variable := range variables {
		name, value, _ := strings.Cut(variable, "=")
		if strings.ContainsRune(value, '\'') {
			return "", fmt.Errorf("%s=%s holds a single quote, which its script won't quote", name, value)
		}
		set += name + "='" + value + "' "
	}
	if strings.ContainsRune(path, '\'') {
		return "", fmt.Errorf("the tool at %s holds a single quote, which its script won't quote", path)
	}
	return set + "exec '" + path + "' \"$@\"\n", nil
}

// wholeTreeSaid is each kind a build of the whole tree readers said on a line opened by marker, by kind, the rest of
// the line its value; a kind said twice keeps the last.
func wholeTreeSaid(output []byte, marker string) (map[string]string, error) {
	said := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<24)
	for scanner.Scan() {
		line, isSaid := strings.CutPrefix(scanner.Text(), marker)
		if !isSaid {
			continue
		}
		kind, rest, _ := strings.Cut(line, " ")
		said[kind] = rest
	}
	return said, scanner.Err()
}
