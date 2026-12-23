package go_language

import (
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"honnef.co/go/tools/analysis/facts/deprecated"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/fact_reach"
)

// declarationStarts are the offsets each of a package's top-level declarations starts at, in order, by the name of its
// file as parsed: a function at its `func`, any other at its first name (build_reads.Declaration.Offset).
type declarationStarts map[string][]int

// unnamedObject is the key of the declaration at place that no identity names, by its place, which no key an identity
// makes can equal (factReachObject).
func unnamedObject(place fact_reach.Place) fact_reach.Object {
	return fact_reach.Object(strings.Join([]string{"Unnamed", place.File, strconv.Itoa(place.Offset)},
		factReachSeparator))
}

// deprecationsByPlace are the deprecations facts, a run's of own by object, hold of own's declarations, each by the
// place of the declaration (#wzrvyyh). It is how the deprecation of one no identity names is found: an init function,
// or a function or a variable named `_`, whose object nothing looks up. An object's name follows the start of its own
// declaration with no other between them, so the declaration is the last to start at or before the name.
func deprecationsByPlace(
	own *types.Package,
	fileSet *token.FileSet,
	facts map[types.Object]string,
	starts declarationStarts,
) map[fact_reach.Place]string {
	deprecations := map[fact_reach.Place]string{}
	for object, words := range facts {
		tokenFile := fileSet.File(object.Pos())
		if object.Pkg() != own || tokenFile == nil {
			continue
		}
		offsets := starts[tokenFile.Name()]
		index, isStart := slices.BinarySearch(offsets, tokenFile.Offset(object.Pos()))
		if !isStart {
			index--
		}
		if index >= 0 {
			deprecations[placeAt(tokenFile, offsets[index])] = words
		}
	}
	return deprecations
}

// placeAt is the place of the declaration that starts at offset in tokenFile: the file a reader sees, past any //line
// directive, at the offset in the file as parsed, stage 1's rule (build_dependence's newUnit).
func placeAt(tokenFile *token.File, offset int) fact_reach.Place {
	return fact_reach.Place{File: tokenFile.Position(tokenFile.Pos(offset)).Filename, Offset: offset}
}

// startOf keeps where declared starts, which every declaration of the record has, whatever it declares.
func (builder *factReachBuilder) startOf(declared build_reads.DeclarationUses) {
	if tokenFile := builder.inputs.fileSet.File(declared.Declaration.File); tokenFile != nil {
		builder.hosted.starts[tokenFile.Name()] = append(builder.hosted.starts[tokenFile.Name()],
			declared.Declaration.Offset)
	}
}

// meetUnnamed adds the declaration at place, one that declares no object, to those whose own deprecation is compared by
// place (fact_reach.Host.Unnamed), and is its key, which its caller makes it the one user of.
func (builder *factReachBuilder) meetUnnamed(place fact_reach.Place) fact_reach.Object {
	key := unnamedObject(place)
	builder.hosted.unnamed = append(builder.hosted.unnamed, fact_reach.UnnamedDeclaration{Object: key, Place: place})
	return key
}

// readUnnamed gives each unnamed declaration the host's deprecation of it, once every declaration's start is kept.
func (builder *factReachBuilder) readUnnamed() {
	for _, offsets := range builder.hosted.starts {
		slices.Sort(offsets)
	}
	if len(builder.hosted.unnamed) == 0 {
		return
	}
	deprecations := deprecationsByPlace(builder.inputs.own, builder.inputs.fileSet,
		builder.inputs.pushed[deprecated.Analyzer.Name], builder.hosted.starts)
	for index, unnamed := range builder.hosted.unnamed {
		builder.hosted.unnamed[index].Deprecation = deprecations[unnamed.Place]
	}
}
