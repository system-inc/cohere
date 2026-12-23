package recorded_reads

// answersAreHeld are the lines of the verdict that hold a build's answer to a lookup to the host's, found or not.
var answersAreHeld = []string{
	"\tcase hostFound != (answer != nil):\n",
	"\tcase !same(answer):\n",
	"\t\treturn answerHolds(name, lookup.Found, answer, func(answer types.Object) bool {\n",
}

// comparedPlacings are the lines the overlay adds to the verdict's own code so that what it compares can be followed
// (verdictReads). A function that writes a line marks it with what was read for it, a list that is whole says so by a
// mark of its own, a digest tells what it was made of, and where a verdict compares, it says which digest, once the
// comparison above it has held. So a line dropped on the way compares nothing, and neither does a digest no one asks
// of.
//
// A read a function makes itself, and not by calling another that writes, is marked whether or not the function writes
// what it read. So each names the text its own reads go into as what its mark stands on, and what is left to trust is
// that types.TypeString writes all it reads.
//
// A verdict's own build is the host's here, on both sides, so what it compares doesn't hang on how two builds differ.
var comparedPlacings = []placing{
	writes("check/build_reads_rendering.go", "func ownRendering(object types.Object) string {\n", "string",
		"ownRendering(object)", "\ttypes.LineRead(\"object\", object)\n",
		"\t\treturn kind + \" of \" + owner + \" \" + declared.Name() + \" \" + writtenType(declared.Type())\n",
		"\t\t\trenderedTypeParameters(declared.Signature().TypeParams()) + \" \" + writtenType(declared.Type())\n"),
	writes("check/cache_export_rendering.go", "func writtenType(written types.Type) string {\n", "string",
		"writtenType(written)", "",
		"\treturn types.TypeString(written, func(other *types.Package) string { return other.Path() }) +\n"),
	// It walks all of a type and writes the packages of a few names, so what it reads is no part of the line.
	{file: "check/cache_export_rendering.go", after: "func unexportedOrigins(walked types.Type) string {\n",
		added: "\tdefer types.EnterReads(\"asked\", nil)()\n"},
	writes("check/cache_export_rendering.go",
		"func renderedTypeName(object *types.TypeName, methodKept func(*types.Func) bool) []string {\n", "[]string",
		"renderedTypeName(object, methodKept)", "",
		"\t\treturn []string{\"alias \" + object.Name() + renderedTypeParameters(declared.TypeParams()) + \" = \" +\n"+
			"\t\t\twrittenType(declared.Rhs()) + \" is \" + writtenType(types.Unalias(declared))}\n",
		"\t\tlines := []string{\"type \" + object.Name() + renderedTypeParameters(declared.TypeParams()) + \" \" +\n"+
			"\t\t\twrittenType(declared.Underlying())}\n",
		"\t\t\tlines = append(lines, renderedMethod(object, method))\n"),
	writes("check/cache_export_rendering.go",
		"func renderedMethod(owner *types.TypeName, method *types.Func) string {\n",
		"string", "renderedMethod(owner, method)", "\ttypes.LineRead(\"methodline\", method)\n",
		"\treturn \"method \" + owner.Name() + \".\" + method.Name() + \" \" + receiver + \" \" + receiverType + "+
			"\" \" +\n\t\twrittenType(method.Type())\n"),
	writes("check/cache_export_rendering.go", "func renderedTypeParameters(parameters *types.TypeParamList) string {\n",
		"string", "renderedTypeParameters(parameters)", "",
		"\t\trendered = append(rendered, parameter.Obj().Name()+\" \"+writtenType(parameter.Constraint()))\n"),
	writes("check/reads_build.go", "func typeNameLine(typeName *types.TypeName) string {\n", "string",
		"typeNameLine(typeName)", "",
		"\t\tline += renderedTypeParameters(declared.TypeParams())\n",
		"\t\tline += renderedTypeParameters(declared.TypeParams()) + \" alias of \" + writtenType(declared.Rhs())\n",
		"\treturn line + \" kind \" + type_predicates.KindOf(types.Unalias(typeName.Type()).Underlying())\n"),
	// An unexported field's type is written by what every rule's walk of it finds, and by nothing else it reads.
	{file: "type_predicates/observe.go", after: "func Observe(fieldType types.Type, sizes types.Sizes) string {\n",
		added: "\tif types.Judging() {\n\t\tleave := types.EnterReads(\"asked\", nil)\n" +
			"\t\ttext := Observe(fieldType, sizes)\n\t\tleave()\n" +
			"\t\treturn text + types.Mark(\"properties\", nil, fieldType)\n\t}\n",
		stands: []string{"\t\trendered = append(rendered, observed.render(fieldType, sizes))\n",
			"sizes.Sizeof(fieldType), sizes.Alignof(fieldType)", "types.Comparable(fieldType)", "locks.Of(fieldType)",
			"verbs.MatchNested(accepted, fieldType)", "verbs.IsConvertibleToString(fieldType)",
			"return fmt.Sprintf(\"binary %t %t\", refused, encoded)\n", "MayHoldFloat(fieldType)",
			"OnlyBasicValues(fieldType)", "return \"kind \" + KindOf(fieldType.Underlying())\n"}},
	// Whether a method is written is asked of the package that declares it, and the answer alone decides the line.
	{file: "check/type_graph.go", after: ") importerSees(method *types.Func) bool {\n",
		added: "\tdefer types.EnterReads(\"asked\", nil)()\n"},
	// Lists, each of which says that it is all of them, so one with nothing to list is told from one not written.
	{file: "check/reads_build.go", after: "\t\tsets = append(sets, types.NewPointer(typeName.Type()))\n\t}\n" +
		"\tvar lines []string\n",
		added: "\tlines = append(lines, types.Mark(\"methodset\", typeName, nil))\n"},
	{file: "check/reads_build.go", after: "\tif !isNamed {\n\t\treturn nil\n\t}\n\tvar names []string\n",
		added: "\tnames = append(names, types.Mark(\"methodnames\", typeName, nil))\n"},
	{file: "check/reads_build.go", after: "\t\t\tnames = append(names, method.Name())\n",
		added: "\t\t\tnames[len(names)-1] += types.Mark(\"methodname\", method, nil)\n"},
	// The one function that makes a digest of what is written.
	{file: "cache/part_hash.go", after: "import (\n", added: "\t\"go/types\"\n"},
	{file: "cache/part_hash.go", after: "func DigestOf(parts ...[]byte) Key {\n",
		added: "\tif types.Entering() {\n\t\tdigest := DigestOf(parts...)\n\t\ttypes.Digested(digest, parts)\n" +
			"\t\treturn digest\n\t}\n",
		stands: []string{"\tfor _, part := range parts {\n\t\tdigest.bytes(part)\n\t}\n\treturn digest.sum()\n"}},
	// Where a verdict compares, each past the comparison it stands on.
	{file: "check/verdict.go", after: "\t\treturn false, \"object \" + objectName(use.Object) + \": \" + " +
		"useDiffers[use.Kind]\n\t}\n",
		added: "\ttypes.ComparedDigest(judged.build.useDigest(found, use.Kind))\n",
		stands: []string{"\tif judged.host.useDigest(use.Object, use.Kind) != " +
			"judged.build.useDigest(found, use.Kind) {\n"}},
	{file: "check/verdict.go", after: "\t\treturn false, \"object \" + objectName(hostObject) + " +
		"\" renders differently\"\n\t}\n",
		added:  "\ttypes.ComparedDigest(judged.build.closureDigest(found))\n",
		stands: []string{"\tif judged.host.closureDigest(hostObject) != judged.build.closureDigest(found) {\n"}},
	{file: "check/verdict.go", after: "\t\treturn false, name + \": the member it selects differs\"\n\t}\n",
		added: "\ttypes.ComparedDigest(judged.build.useDigest(declaredOrigin(selected), build_reads.UseMember))\n" +
			"\ttypes.ComparedRead(\"lookup\", found, selection.Name)\n",
		stands: []string{"\tcase selected == nil:\n\t\treturn false, name + \": the build finds no one member of the " +
			"name\"\n\tcase !slices.Equal(index, selection.Index):\n",
			"\tcase judged.host.useDigest(selection.Selected, build_reads.UseMember) !=\n" +
				"\t\tjudged.build.useDigest(declaredOrigin(selected), build_reads.UseMember):\n"}},
	// One object asked of itself is told alike with nothing written, where two builds' would be digested.
	{file: "check/verdict.go", after: ") sameObject(hostObject types.Object, buildObject types.Object) bool {\n",
		added: "\ttypes.ComparedDigest(judged.host.closureDigest(hostObject))\n",
		stands: []string{"\treturn judged.host.closureDigest(hostObject) == " +
			"judged.build.closureDigest(buildObject)\n"}},
	// What it asks both builds with nothing written: what a package's scope holds, and what the package is named.
	{file: "check/verdict.go", after: "\t\treturn nil, \"the build's \" + ownerPath + \" has no \" + string(path)\n" +
		"\t}\n",
		added:  "\ttypes.ComparedIn(\"scope\", owner, strings.SplitN(string(path), \".\", 2)[0])\n",
		stands: []string{"\tif findError != nil {\n"}},
	{file: "check/verdict.go", after: "\t\tdeclaring := judged.closure(path)\n\t\tif declaring == nil {\n" +
		"\t\t\treturn nil, \"the build has no package \" + path\n\t\t}\n",
		added:  "\t\ttypes.ComparedIn(\"scope\", declaring, name)\n",
		stands: answersAreHeld},
	{file: "check/verdict.go", after: "\t_, declared := build_reads.ClosureInterface(roots, path, name)\n",
		added:  "\tif declared != nil { types.ComparedIn(\"scope\", declared.Pkg(), name) }\n",
		stands: answersAreHeld},
	{file: "check/verdict.go", after: "\t\treturn nil, \"the build's \" + hostObject.Pkg().Path() + \" is named \" + " +
		"found.Pkg().Name() + \", not \" +\n\t\t\thostObject.Pkg().Name()\n\t}\n",
		added:  "\tif found != nil { types.ComparedIn(\"package\", found.Pkg(), \"\") }\n",
		stands: []string{"\tif found != nil && found.Pkg().Name() != hostObject.Pkg().Name() {\n"}},
	// A build measures an unexported field's type by its properties and enters none, so a verdict told no sizes would
	// compare more than one does.
	{file: "check/reads_build.go",
		after: "\treturn &ReadsBuild{graph: newTypeGraph(), methodIndex: map[string][]packageMethods{}}\n}\n",
		added: "\n// MeasureReadsBy is measureBy, for the tests that hear what a verdict compares.\n" +
			"func (build *ReadsBuild) MeasureReadsBy(sizes types.Sizes) { build.measureBy(sizes) }\n"},
}

// writes is the placing that has the function of file declared mark each line it returns, of the Go type returned, with
// what was read for it: called while a verdict runs, it calls itself, as called says, and inside is what it adds to
// that inner call. Written is the text its own reads go into.
func writes(file string, declared string, returned string, called string, inside string, written ...string) placing {
	return placing{file: file, after: declared, added: "\tif types.Entering() {\n\t\treturn types.Written(func() " +
		returned + " { return " + called + " })\n\t}\n" + inside, stands: written}
}
