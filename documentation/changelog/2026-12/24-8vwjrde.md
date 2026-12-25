The rule that keeps a project's theme names out of Structure reads the lists Structure keeps them in now
(#8vwjrde). `structure/boundary-no-project-theme-value` learned the allowed names from interfaces such as
`ButtonVariantsInterface`. Structure writes them as `export const ButtonVariants = ['Ghost', 'Outline'] as const`, so
the rule found no names, judged nothing, and looked clean. It reads both, since an older Structure still has the
interfaces.

It also says when it can't judge. If Structure's theme files give no names it can read, the run's last line counts it
among the rules that skipped every file, and `--verbose` says why. `--verbose` alone says that a single list can't be
read whole, such as one with a spread, and `--coverage` names the list. `--verbose` also says when Structure has no
theme file. A project without Structure hears nothing.

Two changes only take findings away. Where two theme files, or a list and an interface, hold the same set, a name in
either is allowed; the last file read used to win. And a set that can't be read whole is no longer judged by the part
that can, an interface that extends another among them.

A tag is judged for the component it leads to, and no longer for how it's spelled. A `<Button>` that is the file's own,
a package's, handed in as a property or `Day as Button` was reported for a value that was right; it's left alone now.
And `Button as BaseButton` and `<Buttons.Button>` are held to Button's names. A component is a theme's when it has the
theme's name and its file imports the theme. If no component does, the run says so on every file, and `--coverage` names
a theme whose names no component takes.

A value written in braces is judged too: a string, a template with no hole, both arms of a condition and both sides of
`||` and `??`, through parentheses, `as` and `satisfies`. The finding is at the string that's wrong. An empty text on
the left of `||` never gets through, so it's left alone.

A value the library writes in the component's own property is let through: `Pulse` of
`variant?: 'Pulse' | ButtonVariant`, written there or in an alias the library declares, in a file that isn't a theme
file. It was reported before. In a theme file the list decides, so a name that left the list and stayed in a type
there is reported. So is a name the property only gets from an interface's keys, since a project can add one.

A theme may be a `.tsx` file, and its names may be exported in a clause, `export type { ButtonVariantsInterface }`. An
interface with no keys beside a list that reads is the project's to fill, so the list is judged. Alone it leaves its set
unjudged, and the run says so.
