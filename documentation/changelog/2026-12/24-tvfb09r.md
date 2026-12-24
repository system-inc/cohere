A finding on a disable comment that names a rule cohere doesn't have now says what to do about it (#tvfb09r): correct
the name, or take it out, and the whole comment with it if it names nothing else, since a disable comment with no name
in it silences every rule.

The rule `nexus/boundary-no-product-name` is gone (#tvfb09r). cohere holds what's wrong everywhere, and which names a
company keeps out of its own libraries is that company's to decide. If your `Cohere.ts` names the rule, each
line that does is an error, `settings/retired-rule`, and `cohere --fix` takes it out. A disable comment that names it
is reported until you remove it.
