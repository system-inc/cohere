Formatting keeps a comment inside a JSX tag a comment (#rp7bh3g). A line comment in a closing tag, `</b // note`, or
after the dot of a dotted name was written after the tag's `>`, so the note became words on the page. A comment right
after an opening `<` was written against it, `</* note */ b>`, which opens a closing tag, and TypeScript could no longer
read the file. Prettier does both.

A file an earlier cohere formatted isn't put back. If your tags held such comments, look for a stray `//` in the page's
text.
