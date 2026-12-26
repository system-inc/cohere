cohere no longer hangs on a name that stands for itself (#6tjefdf). `@typescript-eslint/no-deprecated` followed an
exported name to what it stands for, and went round for ever where that led back to the name. It does so in a function
whose last brace isn't typed yet, with `export { Table }` below it, so a save in an editor could hang, and in two files
that each export a name from the other. The rule ends at the first name it has been at before.
