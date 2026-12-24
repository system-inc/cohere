`--directory` naming a directory that holds more than one language's project, a `tsconfig.json` beside a `go.work`
as Adamic's root holds them, checks each project there, as a run standing in that directory does, and reports them
as one. It used to read the directory as TypeScript's alone and check nothing else, without saying so, and refused
a Go switch as having no Go project.
