A server runtime's reach stops at a `'use client'` file it reaches only through route handlers, as Next compiles them
(#zbed9xx): in a Next project, a project with a `next.config` at the directory of its settings, an app route handler
(`route.ts` under `app` or `src/app`) is compiled in the server layer, where an import of a `'use client'` module is a
reference and its body never runs. A runtime rooted at route handlers does not report the type errors of such a file,
nor lint it, and nor the files only it reaches, whether by a run-time import or by `import type`: the project's own
program does, as for a file no runtime holds. A file a root that is no route handler reaches too stays the runtime's.
A runtime that runs Next's server renders every page of the app directory whether or not a root names it, so the
boundary holds only while the runtime roots every page, layout, template, loading, error, global-error, not-found,
global-not-found, forbidden, unauthorized and default file there (outside private folders, those opening with `_`),
and every file of the Pages Router, its API routes included, since those build outside the server layer and run a
client module's body; one such file it does not root, and nothing goes behind the boundary. Route handlers and pages are the files with one of the project's `pageExtensions`, read from the
`next.config` when it is an object literal, and Next's defaults when it names none. A `next.config` whose page
extensions can't be read, its object wrapped in a call, keeps everything with the runtime.
Metadata routes (`sitemap`, `icon`) are not read as route handlers.
