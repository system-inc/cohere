package load_testing

import "maps"

// WrapperFiles are a cgo package that wraps its C names in `_C_` functions, as the standard library's net and
// os/user do: the cgo file defines the wrappers, and the plain file calls one and converts what it returns, which,
// with package "C" faked, is of an invalid type, so the type checker reports the conversion in the plain file.
func WrapperFiles(packageName string) map[string]string {
	return map[string]string{
		packageName + "_cgo.go": "package " + packageName + "\n\n// struct thing { unsigned int count; };\n" +
			"import \"C\"\n\ntype _C_struct_thing = C.struct_thing\n\ntype _C_uint = C.uint\n\n" +
			"func _C_count(thing *_C_struct_thing) _C_uint { return thing.count }\n",
		packageName + ".go": "package " + packageName + "\n\n// Count is how many things there are.\n" +
			"func Count() uint64 {\n\tvar thing _C_struct_thing\n\treturn uint64(_C_count(&thing))\n}\n",
	}
}

// otherFiles are a second package of the dependency with a cgo file, whose plain file reaches nothing of it: one
// function, and a type error of its own; and a third, cgofree, with no cgo file, whose function's type error leaves
// an expression without a type. It is a package of its own because the type checker stays silent on an
// invalid type once a package has reported any error, which would hide the dependency's `_C_` call.
var otherFiles = map[string]string{
	"dependency/other/other_cgo.go": "package other\n\n// static int one(void) { return 1; }\nimport \"C\"\n\n" +
		"func _C_one() int { return int(C.one()) }\n",
	"dependency/other/other.go": "package other\n\n// Plain is one.\nfunc Plain() int { return 1 }\n\n" +
		"// Broken is of the wrong type.\nvar Broken int = \"text\"\n",
	"dependency/cgofree/cgofree.go": "package cgofree\n\n// Broken adds one to what is not declared.\n" +
		"func Broken() int { return missing + 1 }\n",
}

// CgoFixtureFiles are the cgo fixtures' modules, by their paths below the root they are written under. project is a
// module whose own package own wraps C names, and whose package user imports dependency, a module beside it, outside
// the workspace, that wraps them the same way, and its packages other and cgofree. linux is a package importing net
// and os/user, which the probe that settled the boundary loaded for linux with cgo on.
func CgoFixtureFiles() map[string]string {
	files := map[string]string{
		"project/go.mod": "module example.com/project\n\ngo 1.21\n\nrequire example.com/dependency v0.0.0\n\n" +
			"replace example.com/dependency => ../dependency\n",
		"project/user/user.go": "package user\n\nimport (\n\t\"example.com/dependency\"\n" +
			"\t\"example.com/dependency/cgofree\"\n\t\"example.com/dependency/other\"\n)\n\n" +
			"// Total is the dependency's count.\n" +
			"func Total() uint64 { return dependency.Count() + uint64(other.Plain()+cgofree.Broken()) }\n",
		"dependency/go.mod": "module example.com/dependency\n\ngo 1.21\n",
		"linux/go.mod":      "module example.com/linux\n\ngo 1.21\n",
		"linux/linux.go":    "package linux\n\nimport (\n\t_ \"net\"\n\t_ \"os/user\"\n)\n",
	}
	for name, contents := range WrapperFiles("own") {
		files["project/own/"+name] = contents
	}
	for name, contents := range WrapperFiles("dependency") {
		files["dependency/"+name] = contents
	}
	maps.Copy(files, otherFiles)
	return files
}

// CgoEnvironment is what the cgo fixtures load under: linux/amd64 with cgo on, which go list reads without a C
// compiler, so the fixtures load the same on every host.
var CgoEnvironment = []string{"GOWORK=off", "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1"}
