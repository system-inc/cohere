package main

import (
	"path/filepath"
	"strings"
)

// wholeTreeGoOutsideTemplate is the go a reader's -race run finds first on its `PATH` when that run reads apart from
// the tree (whole_tree_readers.Reader.RaceTree, #8036dsv): a witness, run on every call, of the one claim its key takes
// on no log, that its go child reads nothing of the tree. It refuses, exit 97, a go started with its working directory
// in the tree, an argument that names a path in the tree, whole or after its `=` (`-C=...`, `-modfile=...`), as written
// or joined to the working directory and resolved through every link of the part that exists, or a `GOWORK`, `GOFLAGS`,
// `GOMODCACHE`, `GOPATH`, `GOENV` or `GOCACHE` naming the tree; and otherwise runs the real go. A refusal fails the go
// command, and so the test, so the run is never kept. It uses only the shell's own words, since its `PATH` holds no
// other tool. `@TREE@` stands for the copied tree's root by its real path, and `@GO@` for the real go's path, each
// quoted for the shell.
const wholeTreeGoOutsideTemplate = `#!/bin/sh
tree=@TREE@
real=@GO@
here=$(pwd -P)
inside() {
  case "$1" in "$tree"|"$tree"/*) return 0 ;; esac
  return 1
}
refuse() {
  echo "steward: this reader's -race run holds go out of the tree, and $1" >&2
  exit 97
}
resolved() {
  case "$1" in /*) candidate="$1" ;; *) candidate="$here/$1" ;; esac
  if [ -d "$candidate" ]; then
    (cd "$candidate" 2>/dev/null && pwd -P) && return
  fi
  parent="${candidate%/*}"
  if [ -n "$parent" ] && [ -d "$parent" ]; then
    printf '%s/%s\n' "$(cd "$parent" 2>/dev/null && pwd -P)" "${candidate##*/}"
    return
  fi
  printf '%s\n' "$candidate"
}
inside "$here" && refuse "it ran in $here"
for argument in "$@"; do
  for each in "$argument" "${argument#*=}"; do
    [ -n "$each" ] && inside "$(resolved "$each")" && refuse "its argument $argument names the tree"
  done
done
for variable in GOWORK GOFLAGS GOMODCACHE GOPATH GOENV GOCACHE; do
  eval "value=\${$variable-}"
  case "$value" in *"$tree"*) refuse "its $variable names the tree" ;; esac
done
exec "$real" "$@"
`

// wholeTreeGoOutside is the witness script for the copied tree at tree and the go whose root is root, the template with
// the tree's real path and the real go's path in place.
func wholeTreeGoOutside(tree string, root string) string {
	return strings.NewReplacer("@TREE@", shellQuoted(resolvedPath(tree)), "@GO@",
		shellQuoted(filepath.Join(root, "bin", "go"))).Replace(wholeTreeGoOutsideTemplate)
}
