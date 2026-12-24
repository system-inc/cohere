A Go run now ends when a dependency declares a generic type that holds an ever larger instance of itself, such as
`type Ref[Element any] *Ref[[]Element]` (#2xn3qbq). `go vet` refuses that as an instantiation cycle, and a run went on
expanding it and never finished. It now prints the same error.
