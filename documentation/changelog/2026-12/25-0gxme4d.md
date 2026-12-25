A disable comment is heard after a regular expression that holds a quote (#0gxme4d), as in
`if(isOpen) /'/.test(title); // cohere-disable-line no-var`. In a file without JSX, cohere took some regular expressions
for divisions and some divisions for regular expressions, so a quote near one could hide every disable comment from there
on: a finding somebody had silenced was reported, and `--fix` could rewrite the code. Such a finding goes away now, and a
comment no one could hear before is reported if it silences nothing.

The other way round, a disable written inside a regular expression or a string could be taken for a comment. What it
silenced is reported now.
