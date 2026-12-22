// Package cgo_translation reads the cgo tool's translation of a Go file as the file its author wrote.
//
// A file that imports "C" is no Go the type checker reads, so go has the cgo tool write a translation of it into the
// build cache, under a name that is a hash, and the package is checked from that. The translation is the file's own
// text in order, with the tool's edits in it: a header and a `//line` directive above it, each `C.name` as the Go name
// the tool gave it, and a call that hands C a pointer inside a function literal of the tool's. The directive, and a
// `/*line :line:column*/` comment before each piece the tool moved, say where the text was written.
//
// So a rule reads the translation, whose types are whole, and what it finds is placed back in the file as written
// (Placing), but never what it finds in the tool's own text, which is nobody's to change. A rule that judges a file as
// text, its lines or its name, reads the file as written instead (FilesAsWritten, WrittenName), since the tool's edits
// lengthen lines and its header adds some.
//
// The tool writes one more file for a package, the Go declarations of the C names its files use, which translates no
// file and is generated from top to bottom. Nothing here speaks of it.
package cgo_translation
