A Go run checks every platform the project's files name, and takes the machine's own findings for a package wherever
nothing it reads differs there. Some of what a package reads went unseen, so a finding or a compile error only another
platform has could be lost, and the run passed (#ecravkb, #bsr23vm). It now sees what a type alias stands for, the type
of a result nobody uses, the types a pointer leads to, where a value or a `nil` goes, what a `range` hands its
variables, a generic alias's constraint, what an embedded type promotes, and every name a dot import brings in. And a
package that names itself differently on one platform, as `package desktop` in `platform_windows.go` beside `package
platform`, now gets that platform checked, where its file was listed as not built. A project may see findings and type
errors for another platform that it never saw before. A cold run of cohere's own repository takes about 1.6% longer.
