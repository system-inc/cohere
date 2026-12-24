A project whose settings name a rule cohere has retired still loads (#6j3ybeq). cohere refused the whole settings file,
as it does for a mistyped name, so an update that took a rule out stopped every check of a project that had named it. It
now loads without the rule, and each line that names one is an error, `settings/retired-rule`, which says why the rule
went. `cohere --fix` takes the line out, with its reason, its departure and any override that said nothing else. A rule
that goes by another name now is named with the new one and left for you to write. A name cohere never had is still
refused. This covers every TypeScript rule retired since 0.2.1000.
