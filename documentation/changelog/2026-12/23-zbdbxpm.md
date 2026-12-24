When cohere can't read something in a Swift project, it now says which and why, in six places where it had gone on as if
there were nothing there (#zbdbxpm). The one that could hide an error: a C or Objective-C file's error went missing, and
the run came out clean, when the record of the last check was damaged and an edit elsewhere left that file alone. The
file is now checked again. `--unused` reported an import or a declaration as unused when the only file that uses it, or
its record in the index, couldn't be read. A folder that can't be listed is named as not checked, and an Xcode project
with one among its sources is refused. And a file that can't be read back after its fixes is named, and not judged by
its old text. Five more places where a damaged file, or a tool's answer that lacks a part, would have passed without a
word are closed too. None of those is known to have happened.
