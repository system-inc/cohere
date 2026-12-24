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
