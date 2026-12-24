A project with fixes nobody has applied is quicker to check again (#ska25tj). To say whether `--fix` would make each,
cohere type-checks your whole project with the fixes in, and it did so on every run, `--no-fix` included, for as long as
one finding with a fix was left. A run that writes nothing now remembers that the fixes left no type error, and checks
them again only once you edit something they touch. On an app of 5,800 files with three such fixes, a run after one edit
does two fifths of the work it did. A project that already has type errors checks them every time, and so does a run
that writes, as before.
