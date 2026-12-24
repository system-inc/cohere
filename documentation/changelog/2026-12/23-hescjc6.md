A large run no longer slows to a crawl when memory is short (#hescjc6). cohere leaves Go's collector off up to half of
the memory available as it starts, which is fastest while a run stays well under that. A run that kept more than half of
that ceiling collected over and over and freed almost nothing. It is now handed to Go's own collector as soon as a
collection finds it there, with a ceiling of four fifths of what was available, and `--verbose` says so on its memory
line. It asks again what is available each time it collects, so two large runs side by side are not both promised the
same memory. A run that never gets there is as it was, and so is one that keeps more than four fifths, which has no room
for either. Two costs come with it. A run very near its memory limit may need a little more than before. And on a
machine with room for barely two large runs, one started seconds after the other can still take the two past its memory:
on 4 GiB they held 110 to 117% of it, where they held 88 to 92% before.
