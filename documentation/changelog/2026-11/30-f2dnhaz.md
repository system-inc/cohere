A run keeps every project's cache in one folder, its root's `.cache/cohere`: the root's own there, and each
project below it under `projects/<its path>`, cohere-swift's build scratch included, so no project of a mixed
repository writes a `.cache` of its own. A run started inside a project is that project's root and keeps its own.
A project's old `.cache` folder is left as it was and can be deleted (#f2dnhaz).
