`cohere --fix` no longer deletes a comment when it takes off a needless `Boolean()` (#x2yeabj). `if(Boolean(/* why */ a))`
became `if(a)`, and so did one with the comment behind the `a` or before the parenthesis. `no-extra-boolean-cast` still
reports these, and leaves the fix to you, as ESLint does. A comment inside the argument, as in
`Boolean(a /* why */ && b)`, was never lost, and that one is still fixed.
