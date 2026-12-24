`cohere --fix`, alone or with `--types`, now reads the findings your other runs saved (#edj1s2m). It used to ask every
rule about every file, even right after a plain `cohere` that had just answered all of it, so it cost far more than the
run that does more. It now asks only about the files that changed and those the change can reach, and `--verbose` says
how many files it replayed. It saves no findings of its own, so a file it fixes is judged again by your next run.
