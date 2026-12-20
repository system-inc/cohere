#!/usr/bin/env bash
# Brings a cohere worktree's Go up to the house names main already holds, by running each codemod pass, in the
# order the passes landed, over the whole tree. Every pass is deterministic: it renames only through
# global_rename (a rename is accepted only if every identifier still resolves to the same object), reloads the tree, and
# fails unless it type-checks with every identifier matching. Running it on a tree that already has the names
# changes nothing. The last pass, octal_prefix, renames nothing: it writes each legacy octal literal, `0644`, as
# `0o644`, the literals cohere-go/consistency-require-octal-prefix flags, through the same proof, with every literal
# of a rewritten file holding the constant value it held before. `--only "$(naming_passes.sh --count)"` runs it alone.
#
# Usage, from the root of a cohere worktree:
#   tools/go_codemods/naming_passes.sh [--root <path>] [--only <n>] [--rename-library-exports <package,package>]
#                                    [--package <directory>]
#   tools/go_codemods/naming_passes.sh --count    prints how many passes there are, for a caller running them by --only
#
# With no --root the passes run over the cohere worktree itself. With --root they are built from the cohere worktree
# the script runs in and run over the Go workspace at that path, another repository with a go.work of its own: every
# nested repository it holds (a git submodule, such as a vendored cohere) is skipped by every pass, so no pass edits
# a file another repository owns, and git there says which files the passes changed. --only runs the nth pass alone,
# counting from 1, and wraps what it changed, so a caller can commit each pass apart. The global word_names pass
# renames the exports of library packages only where the packages are named: cohere's own two by default over
# cohere, none over another repository unless --rename-library-exports names them, since an importable package's
# consumers outside the workspace cannot be renamed with it. --package confines every pass to one package, the Go files
# directly in that directory relative to the root: every other Go file is a skipped path, so a rename whose uses reach
# another package is refused whole, never made in part, and the change lands as that package's alone.
#
# Each pass is built from tools/go_codemods in the tree it runs over, so the version of a pass that runs is the one
# that tree holds: a pass is landed exactly when its source is on main, and no list of approved builds is needed.
# It is bash, written for bash 3.2 and up, so it runs on a Mac's own bash and on a box with no zsh.
# It writes files in place and commits nothing. The tree must type-check before it starts (a pass refuses to rename
# over package errors), so run it before a merge, not in the middle of one.
#
# A branch brings main in like this, so it never meets old and new names mixed in one function:
#   1. commit your work
#   2. run this script, then `go run ./command/steward test <your packages>`, then commit the renames
#   3. git merge main
#      Both sides now spell the renamed names the same way. Sort each conflicting hunk by what each side changed
#      since the merge base: keep the side with the substance, and let step 4 re-derive the names and the wrap on
#      it. A side that changed only by these passes or the wrap holds no substance. Where both sides hold
#      substance, resolve it by hand.
#   4. run this script again (it must print "zero package errors" and "0 mismatches" for every pass), then test,
#      then commit the merge.

# The passes, in landing order. A pass is its command's folder under tools/go_codemods/command, or that and its
# flags separated by spaces and quoted as one word, so a flag's value may hold a comma.
passes=(test_names error_names context_names receiver_names word_names loop_names 'initialisms -tag-encoded-fields'
	'word_names -global -tag-encoded-fields -rename-owned-spellings' octal_prefix)

if [[ ! -f go.work || ! -d tools/go_codemods/command ]]; then
	echo "naming_passes: run this from the root of a cohere worktree (no go.work or tools/go_codemods here)" >&2
	exit 2
fi
root=$(pwd -P)
only=0
libraryExports=modules/static_single_assignment,modules/mutation_aliasing
libraryExportsGiven=0
usage="usage: naming_passes.sh [--root <path>] [--only <n>] [--rename-library-exports <package,package>]"
usage+=" [--package <directory>] | --count"
package=
while (( $# > 0 )); do
	case $1 in
		--root)
			# The path as an absolute one with its links resolved, so it compares with the cohere worktree's own.
			root=$(cd "$2" 2>/dev/null && pwd -P) || { echo "naming_passes: no directory at $2" >&2; exit 2; }
			shift 2
			;;
		--only) only=$2; shift 2 ;;
		--package) package=$2; shift 2 ;;
		--count) echo "${#passes[@]}"; exit 0 ;;
		--rename-library-exports) libraryExports=$2; libraryExportsGiven=1; shift 2 ;;
		*) echo "naming_passes: unknown argument $1; $usage" >&2; exit 2 ;;
	esac
done
cohere=$(pwd -P)
if [[ ! -f $root/go.work ]]; then
	echo "naming_passes: $root holds no go.work, which every pass reads its packages from" >&2
	exit 2
fi
if [[ ! $only =~ ^[0-9]+$ ]] || (( only > ${#passes[@]} )); then
	echo "naming_passes: --only takes a pass number from 1 to ${#passes[@]}, not $only" >&2
	exit 2
fi
# cohere's own library list names nothing in another repository, so over one only a list given for it applies.
if [[ $root != "$cohere" && $libraryExportsGiven == 0 ]]; then
	libraryExports=
fi
if [[ -n $libraryExports ]]; then
	for index in "${!passes[@]}"; do
		if [[ ${passes[index]} == 'word_names -global '* ]]; then
			passes[index]="${passes[index]} -rename-library-exports $libraryExports"
		fi
	done
fi
# A nested repository's files are another repository's: every pass skips each submodule of the root, by its path.
skips=()
if [[ -f $root/.gitmodules ]]; then
	while read -r nested; do
		[[ -n $nested ]] && skips+=(-skip "$nested")
	done < <(git -C "$root" config --file .gitmodules --get-regexp '\.path$' | awk '{print $2}')
fi
# --package skips every Go file outside the package's own directory: a directory off the package's path by its first
# component off it, which also covers the package's subdirectories, since each is a package of its own, and a file in a
# directory above the package by its own name, since skipping that directory would skip the package with it.
if [[ -n $package ]]; then
	package=${package%/}
	package=${package#./}
	if ! git -C "$root" ls-files -- "$package/*.go" | grep -q -v "^$package/.*/"; then
		echo "naming_passes: --package $package names no directory of tracked Go files under $root" >&2
		exit 2
	fi
	while read -r skip; do
		[[ -n $skip ]] && skips+=(-skip "$skip")
	done < <(git -C "$root" ls-files -- '*.go' | awk -v package="$package" '
		{
			fileCount = split($0, file, "/")
			directoryCount = fileCount - 1
			packageCount = split(package, packagePath, "/")
			common = 0
			while (common < directoryCount && common < packageCount && file[common + 1] == packagePath[common + 1]) {
				common++
			}
			if (common == directoryCount && directoryCount == packageCount) {
				next
			}
			if (directoryCount > common) {
				skip = file[1]
				for (component = 2; component <= common + 1; component++) {
					skip = skip "/" file[component]
				}
				print skip
			} else {
				print $0
			}
		}
	' | sort -u)
fi
selected=("${passes[@]}")
if (( only > 0 )); then
	selected=("${passes[only - 1]}")
fi

# The builds live in a directory of their own, named so loadRunning can know a pass by its executable's path.
binaries=$(mktemp -d)/go_codemods_bin
mkdir -p "$binaries"
trap 'rm -f "$binaries"/*; rmdir "$binaries" "$(dirname "$binaries")" 2>/dev/null' EXIT
# A pass needs no version stamp, and stamping fails in a worktree whose TypeScript is a link or in a cohere checked out
# as another repository's submodule, so the builds leave it out.
# Each command once, as several passes share one.
commands=" "
for specification in "${passes[@]}" line_wrap; do
	command=${specification%% *}
	[[ $commands == *" $command "* ]] && continue
	commands+="$command "
	if ! go run ./command/steward build -buildvcs=false -o "$binaries/$command" "./tools/go_codemods/command/$command"
	then
		echo "naming_passes: building $command failed; stopping" >&2
		exit 3
	fi
done

# loadRunning reports whether a whole-workspace load is running: a pass, or a cohere binary running its go-language
# child. It matches by the executable a process runs (ps's comm), then for cohere by its first argument, never by
# text anywhere on a command line, since a session's prompt can carry these words and would hold every run waiting.
loadRunning() {
	ps -axo comm=,args= | awk '
		$1 ~ /\/go_codemods_bin\// { found = 1 }
		$1 ~ /(^|\/)cohere$/ && $3 == "go-language" { found = 1 }
		END { exit found ? 0 : 1 }
	'
}

for specification in "${selected[@]}"; do
	pass=${specification%% *}
	flags=()
	read -r -a flags <<< "${specification#"$pass"}"
	# One whole-workspace load at a time on this machine: the loads are several gigabytes each.
	while loadRunning; do
		echo "naming_passes: waiting for another load to finish before $pass" >&2
		sleep 30
	done
	echo "naming_passes: $pass ${flags[*]}"
	go run ./command/steward exec -- "$binaries/$pass" -root "$root" "${flags[@]}" "${skips[@]}" 2>&1 \
		| grep -E '^(proposals|candidates|accepted|rejected|wrote|reloaded|re-verification)|package errors|mismatch'
	exitCode=${PIPESTATUS[0]}
	if (( exitCode != 0 )); then
		echo "naming_passes: $pass exited $exitCode; stopping. Read its output by running it alone:" >&2
		echo "  go run ./command/steward exec -- <a build of tools/go_codemods/command/$pass> -root $root" \
			"${flags[*]} ${skips[*]}" >&2
		exit "$exitCode"
	fi
done

# A renamed name is often longer, so the files the passes changed are rewrapped to 120 columns: each file is proven
# before it is written (the same syntax tree, the same comment words). The tree held only committed work when this
# started, so what git calls changed is what the passes wrote.
changed=0
while read -r file; do
	[[ -z $file ]] && continue
	"$binaries/line_wrap" -w "$root/$file" || { echo "naming_passes: line_wrap refused $file; stopping" >&2; exit 4; }
	changed=$(( changed + 1 ))
done < <(git -C "$root" diff --name-only -- '*.go')
echo "naming_passes: wrapped $changed changed files"
joined=$(printf '%s, ' "${selected[@]}")
echo "naming_passes: done (${joined%, })"
