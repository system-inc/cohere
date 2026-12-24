A file that doesn't parse no longer turns off the type check with no word (#gxf5j6t). TypeScript stops at a syntax error
anywhere in the program and checks no types. Where the file was one cohere says nothing of, because your settings ignore
it, an installed package holds it, or you named other paths, the run dropped that error and read every type error of the
project as none, and exited 0. It now checks the rest, and names each such file once: on the footer, under `--verbose`,
and as `unparsed` in `--json`, since what it exports may read as `any`, or as missing in a file that imports it. The run
doesn't fail for that file alone. A file that doesn't parse and that the run does report on still stops the check there,
as in `tsc`.
