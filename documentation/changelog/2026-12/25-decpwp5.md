Formatting never writes two `//` comments as one (#decpwp5). Where two would end the same line, `const a // one` over
`= b; // two`, the second went behind the first, as Prettier writes it, and was no comment of its own any more: a
`cohere-disable-line` there silenced nothing. Each keeps a line of its own now, in every kind of code, and one that
leads code no longer goes ahead of the one written before it on the same line. A file whose
comments an earlier version joined stays as it is.
