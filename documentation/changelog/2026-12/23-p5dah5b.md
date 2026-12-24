A `next.config` that is a function is read for `reactCompiler` (#p5dah5b). It was undecided, so in such a project
`structure/react-component-no-compiler-bailout` and `structure/react-hook-no-redundant-memoization` judged nothing,
and the project looked clean. They report there now, and `react-hooks/exhaustive-deps` and
`react/jsx-no-constructed-context-values` stay quiet where the compiler already keeps the value. A function is read
when its one `return` is its last statement, and so is a call to one. Any other stays undecided, with the reason
and the line in `--verbose`.
