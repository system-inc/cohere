An editor's save of a Go file does what `cohere --fix` does in two places it didn't (#xx48xca). Where cohere asks `go list`
for the packages, as it does when your `go` is another release than the one it was built with, a save that added an
import left long lines unwrapped at every save after it, saying "the load found type errors", until some Go file's
imports changed. Now the next save wraps them. And a file only another platform builds, such as `name_windows.go`, is
formatted, where a save left it as typed.
