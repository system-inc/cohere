A Go run with nothing changed is faster (#q6fbag4): 1.11 s where it took 1.29 s over cohere's own Go on a Mac, and
0.54 s where it took 0.60 s over adamic. cohere keeps the list of packages from one run to the next, and checks that
nothing it was read from has moved. It now makes that check while it works out which files and builds to judge, when
most cores had nothing to do. The first run in a new checkout takes as long as before.
