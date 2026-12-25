On a JSX page, cohere no longer takes words between tags for a disable comment, and no longer misses a real one in
braces beside them (#h5qyyrg). A page that shows `/* eslint-disable no-var */` as text had the rule silenced below it,
or had the words taken off the page by `--fix`. And a real `{/* cohere-disable-line no-var */}` did nothing when a
closing tag such as `</p>`, an apostrophe or a web address stood before it on its line, or a lone backtick anywhere
above it. Such a comment works now, and one that silences nothing is reported, as it is everywhere else.
