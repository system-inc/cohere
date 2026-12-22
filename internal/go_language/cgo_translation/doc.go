// Package cgo_translation gives the cgo tool's translation of a Go file the positions and the comments of the file its
// author wrote.
//
// A file that imports "C" is no Go the type checker reads, so go has the cgo tool write a translation of it into the
// build cache, under a name that is a hash, and the package is checked from that. The translation has the author's
// syntax tree with a few edits of the tool's in it, and other lines, columns and comments: the tool prints anew each
// call that hands C a pointer, on one line and without its comments.
//
// So the load reads both files and walks their trees side by side (Reposition), and has the translation take the shape
// of the file as written, node for node and place for place, before the type checker or any rule reads it. What reads
// the package then sees the author's file, its name, its lines and its comments, with whole types. The tool's edits are
// few and named:
//
//   - A name of C's, `C.abs`, is the Go name the tool gave it, `_Cfunc_abs`, inside parentheses, a dereference or a
//     call of the tool's.
//   - A call that hands C a pointer is a function literal of the tool's, called where it stands, which first keeps each
//     argument in a `_cgo0` of its own, and what an argument takes the address of or slices in a `_cgoBase0`, a
//     `_cgoIndex0` or a `_cgoSlice0`, then checks each pointer and calls C. The call is put back in the literal's
//     place, as the tool leaves one that hands C no pointer, so no rule judges the literal's variables, addresses and
//     closure as the author's.
//   - The import of "C" is an import of unsafe under a blank name, and a second import of unsafe, for the literals'
//     use, may follow the package clause. The second is dropped with them.
//
// Every other node must be the same in both trees, less what printing drops, which is put back: redundant parentheses
// and empty statements. A file where one is not is never placed by a guess: it keeps the translation's own shape and
// positions, and Translations says why. What is left of the tool's is its own name for each of C's, in
// parentheses that start and end where the author's does, so a finding that starts there is told from the author's
// (Edits.StartAt).
//
// The tool writes one more file for a package, the Go declarations of the C names its files use, which translates no
// file and is generated from top to bottom. Nothing here speaks of it.
package cgo_translation
