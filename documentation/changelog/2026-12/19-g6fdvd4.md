`cohere --fix [--format] --stdin-files` answers many editor saves in one process. Standard input is a header, `CHSTDIN` and
a version byte, then records of the working directory, the path and the text of one `--stdin-filepath` save, each field
a length of 8 bytes, big endian, and its bytes, and standard output is the same header and one answer per record, in
order: a status that is the exit the save would have given, the path, the text it would have printed and what it would
have said on stderr. Each record is judged by the project its directory is in, exactly as a process started there for
that one save would judge it, and a record that fails, or panics on its own goroutine, is answered failed while the
rest go on; a panic on a goroutine the compiler starts ends the process with exit 2. A length over
1 GiB, a header that is not this protocol's or a stream that ends inside a record ends the batch with exit 2 after the
records before it are answered. `--jobs N` is how many records run at once, 4 or one per core if fewer unless given, and
each builds its graph with one checker while several run. The records share one read of the disk and one parse of each
project file, taken as unchanged for the batch, so a generator formatting the 27 schema files of a large project takes
13 CPU seconds in place of 54 and about 2.6 s of wall in place of 4.3, in one process in place of 27 that fight for the
cores. A batch's collector is on, at 200%, under the ceiling every run has (#g6fdvd4).
