A git worktree reads the `info/exclude` it shares with its main checkout, as git does, where it read none: a file
only that exclude lists is ignored, named by the file's path as `git check-ignore -v` names it.
