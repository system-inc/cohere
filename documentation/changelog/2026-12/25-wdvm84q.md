A suggestion of `@typescript-eslint/prefer-enum-initializers` no longer breaks an enum with a quoted name (#wdvm84q).
For `enum Size { 'extra-large' }` it offered `'extra-large' = ''extra-large''`, which isn't valid code, as the original
rule does. It now offers `'extra-large' = 'extra-large'`, with the quotes the name has.
