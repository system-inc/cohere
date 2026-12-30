`adamic/no-ambient-declarations` no longer reads the whole program again for each file that exports a `declare`. It
reads it once for each type checker and shares the answer, so a project with many such files is checked much faster. Its
findings are what they were (#dcfk08h).
