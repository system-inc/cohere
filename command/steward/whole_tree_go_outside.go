package main

import (
	"path/filepath"
	"strings"
)

// wholeTreeGoOutsideTemplate is the go a reader's -race run finds first on its `PATH` when that run reads apart from
// the tree (whole_tree_readers.Reader.RaceTree, #8036dsv): a witness, run on every call, of the one claim its key
// takes on no log, that its go child reads nothing of the tree. It refuses, exit 97, a go started with its working
// directory in the tree, any `-C`, since go then reads every relative path from another folder, and an argument, or a
// `GOWORK`, `GOFLAGS`, `GOMODCACHE`, `GOPATH`, `GOENV` or `GOCACHE`, that holds the tree's path anywhere or a path
// that leads into the tree; and otherwise runs the real go. A refusal fails the go command, and so the test, so the
// run is never kept.
//
// A path is read whole, after a first `=`, as each word between spaces, colons, commas, quotes and `=`, and from a
// word's first slash, as `-I/a/b` holds one. go joins a relative path to its working directory as `PWD` spells it and
// tidies it as text, where a file it opens is found by the kernel, so each is read from both spellings, through every
// link of the part that exists, and one that goes up by `..` after naming a folder, which the two read apart, is
// refused. A folder is the tree when the disk says so (`-ef`), since a Mac's reads names in any case. A pattern is
// read from the folder go would walk, which is refused when it holds the tree. So is a link to a file, since the shell
// can't say where it leads, and a `GOFLAGS` holding a quote, whose words the shell would split where go doesn't.
//
// It can't see what a file go is handed names, an `-overlay`'s or a go.mod's `replace`, nor a relative path run into a
// flag's letters, `-I../tree`, nor the tree's path in another case in the middle of a word. It uses only the shell's
// own words, since its `PATH` holds no other tool. `@TREE@` stands for the copied tree's root by its real path, and
// `@GO@` for the real go's path, each quoted for the shell.
const wholeTreeGoOutsideTemplate = `#!/bin/sh
tree=@TREE@
real=@GO@
here=$(pwd -P)
spelled=$(pwd -L)
separators="$IFS"
words=" :=,'\"$separators"
inside() {
  below="$1"
  while :; do
    [ "$below" -ef "$2" ] && return 0
    [ "$below" = / ] && return 1
    below="${below%/*}"
    [ -n "$below" ] || below=/
  done
}
refuse() {
  echo "steward: this reader's -race run holds go out of the tree, and $1" >&2
  exit 97
}
resolved() {
  candidate="$1"
  missing=""
  while [ ! -d "$candidate" ]; do
    missing="/${candidate##*/}$missing"
    candidate="${candidate%/*}"
    [ -n "$candidate" ] || candidate=/
  done
  printf '%s%s\n' "$(cd "$candidate" 2>/dev/null && pwd -P)" "$missing"
}
leads() {
  named="$1"
  case "$named" in
    ..|*/*) ;;
    # A name with no slash is a path only where the working directory holds it.
    *) [ -n "$named" ] && { [ -h "$here/$named" ] || [ -e "$here/$named" ]; } || return 1 ;;
  esac
  rest="$named"
  while :; do
    case "$rest" in ../*) rest="${rest#../}" ;; ./*) rest="${rest#./}" ;; /*) rest="${rest#/}" ;; *) break ;; esac
  done
  case "$rest" in ..) ;; *) case "/$rest/" in */../*) return 0 ;; esac ;; esac
  for from in "$here" "$spelled"; do
    case "$named" in /*) path="$named" ;; *) path="$from/$named" ;; esac
    if [ -h "$path" ] && [ ! -d "$path" ]; then return 0; fi
    inside "$(resolved "$path")" "$tree" && return 0
    # go walks a pattern from the folder before its first three dots, which may hold the tree.
    case "$path" in *...*) path="${path%%...*}"; inside "$tree" "$(resolved "${path%/*}/")" && return 0 ;; esac
  done
  return 1
}
holds() {
  case "$1" in *"$tree"*) return 0 ;; esac
  leads "$1" && return 0
  leads "${1#*=}" && return 0
  set -f
  IFS="$words"
  for word in $1; do
    IFS="$separators"
    leads "$word" && return 0
    case "$word" in -*/*) leads "/${word#*/}" && return 0 ;; *...*) ;; ?*/*) leads "/${word#*/}" && return 0 ;; esac
  done
  IFS="$separators"
  set +f
  return 1
}
inside "$here" "$tree" && refuse "it ran in $here"
for argument in "$@"; do
  case "$argument" in -C|--C|-C=*|--C=*) refuse "its argument $argument moves it to another folder" ;; esac
  holds "$argument" && refuse "its argument $argument may lead into the tree"
done
for variable in GOWORK GOFLAGS GOMODCACHE GOPATH GOENV GOCACHE; do
  eval "value=\${$variable-}"
  case "$variable $value" in GOFLAGS*[\'\"]*) refuse "its GOFLAGS holds a quote" ;; esac
  holds "$value" && refuse "its $variable, $value, may lead into the tree"
done
exec "$real" "$@"
`

// wholeTreeGoOutside is the witness script for the copied tree at tree and the go whose root is root, the template with
// the tree's real path and the real go's path in place.
func wholeTreeGoOutside(tree string, root string) string {
	return strings.NewReplacer("@TREE@", shellQuoted(resolvedPath(tree)), "@GO@",
		shellQuoted(filepath.Join(root, "bin", "go"))).Replace(wholeTreeGoOutsideTemplate)
}
