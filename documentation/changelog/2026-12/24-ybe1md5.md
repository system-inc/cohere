A Go file saved while cohere is listing a module's packages is checked as it stands by the next run (#ybe1md5). The list
was kept as if it had seen the save, so every later run missed an added file, or failed on an import it said wasn't
there, until some other file's imports or name changed. What a list depends on is now read before it's made and again
after, and the list is kept only where the two agree, so a `git stash` put back later leaves no wrong list either. A
package list kept by an earlier release is made again once.
