A go.mod made in a folder of a replaced module, above a package a project imports, is seen by the next run (#dkj0aby).
go takes the package for another module's from then on, and every later run still said the project was clean, since
nothing it had read had moved. The same held of a package below `testdata`. A plain file named `vendor` beside a go.mod
no longer has every run list the packages again.
