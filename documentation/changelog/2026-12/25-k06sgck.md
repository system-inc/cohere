`react/jsx-curly-brace-presence` keeps the braces around a string or a template that would read as a comment without
them, such as `{'// words'}` (#k06sgck). Its fix took them off, and `react/jsx-no-comment-textnodes` then reported the
words it left. A web address loses its braces as before.
