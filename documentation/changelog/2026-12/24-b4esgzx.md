A Go run no longer waits for your go cache program to start before it can read go's settings (#b4esgzx). If
`GOCACHEPROG` names a program, cohere used to start it once for each build it checks. With one that takes 0.4 s to
start, a run with nothing changed over 6,808 Go files took 1.66 s on a Mac, and now takes 0.81 s, as it does with no
program. go still builds C code through your program. One set with `go env -w` is still started, since go reads its
settings file there.
