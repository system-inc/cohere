A Go file's generated marker is read from what an editor saves, not from the file still on disk (#vam74sb). Deleting a
`// Code generated ... DO NOT EDIT.` line and saving through `cohere --fix --stdin-filepath` left later runs saying the
file was clean, and adding one left them naming findings the file no longer had, until the file changed again. A wrong
answer kept by an earlier release is never read by this one.
