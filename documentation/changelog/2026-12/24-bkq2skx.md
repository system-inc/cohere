`cohere:react` and the sets built on it leave out three rules that could report nothing there: `react-hooks/config`,
`react/forbid-elements` and `react/forbid-dom-props` (#bkq2skx). The last two still work with a list of yours. Remove a
`departures` entry for any of the three, or your settings won't load.
