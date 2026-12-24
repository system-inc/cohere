`cohere --fix` with a cache no longer writes a fix that breaks a file outside your project (#zw3dzzs). Before writing,
cohere type-checks your project with the fixes in, and with a cache it asked only some of the files your tsconfig
doesn't name. It left out an installed package that ships its TypeScript source and imports your project by a path
alias, or uses a global you declare, and a file that adds to one of your modules with `declare module`. A fix that broke
one was written, and no later run said so, since cohere reports nothing in files outside your project. Such a fix is
held now, with the reason beside its finding, as `--no-cache` always did.
