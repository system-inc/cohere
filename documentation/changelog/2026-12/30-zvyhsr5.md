A worktree made with a clone of its main checkout's `.cache` goes on sharing the file contents kept there (#zvyhsr5).
Its first run used to write them all again, tens of megabytes for every worktree of a large project. It now finds each
file by its path from the project's root, compares the bytes, and writes only what differs. A project that was moved or
renamed is served from its cache at once.

The first run of this version can't read the contents an older one kept. It says so once and writes them anew.
