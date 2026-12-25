The typescript set says why `no-loop-func` is off in words that are true (#gabgagv). It said that block scoping,
`no-var` and `prefer-const` leave no gap. They do leave one: a `let` declared before a loop, changed in it and read by a
timer or a function kept for later, which sees the last value every time. The rule stays off, since most of the code it
reports is right.
