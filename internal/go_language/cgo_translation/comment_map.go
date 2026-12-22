package cgo_translation

import (
	"go/ast"
	"go/token"
	"reflect"
)

// NewCommentMap is ast.NewCommentMap of file and its comments, for file as its author wrote it. A comment there goes to
// the node that ends on its line, or to the node after it, and the name inside what the tool made of a name of C's
// (IsNameOfC) ends past the author's, often on the line below, where it would take a comment that belongs to the next
// statement. So in a translation the comments are mapped over a copy of the tree that holds nothing inside such a name,
// and each is given back to the node its copy was made of. go/ast has no way to pass over a node.
func NewCommentMap(fileSet *token.FileSet, file *ast.File) ast.CommentMap {
	if !IsTranslation(file) {
		return ast.NewCommentMap(fileSet, file, file.Comments)
	}
	originals := map[ast.Node]ast.Node{}
	copied, isFile := copyOf(reflect.ValueOf(file), originals).Interface().(*ast.File)
	if !isFile {
		// Invariant: copyOf gives a value of the type it was handed, but for a name of C's, which a file is not.
		panic("cgo_translation: the copy of a file is no file")
	}
	mapped := ast.CommentMap{}
	for node, groups := range ast.NewCommentMap(fileSet, copied, file.Comments) {
		mapped[originals[node]] = append(mapped[originals[node]], groups...)
	}
	return mapped
}

// resolvedFields are the fields of a node the parser's own resolution of names fills, which no walk of the tree visits.
var resolvedFields = map[string]bool{"Obj": true, "Scope": true, "Unresolved": true, "Imports": true}

// copyOf is a copy of value, a node, a list of them or a field of one, with every node below it copied and named in
// originals, and what the tool made of a name of C's as one node with nothing inside it. Comments are shared, and what
// the parser resolved a name to, which leads back up the tree, is left out.
//
// Mutates: originals it gains each copy, by the node it was made of
func copyOf(value reflect.Value, originals map[ast.Node]ast.Node) reflect.Value {
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		copied := reflect.New(value.Type()).Elem()
		copied.Set(copyOf(value.Elem(), originals))
		return copied
	case reflect.Slice:
		if value.IsNil() {
			return value
		}
		copied := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for index := range value.Len() {
			copied.Index(index).Set(copyOf(value.Index(index), originals))
		}
		return copied
	case reflect.Pointer:
		node, isNode := value.Interface().(ast.Node)
		if value.IsNil() || !isNode || value.Type() == commentGroupType {
			return value
		}
		if IsNameOfC(node) {
			whole := &ast.BadExpr{From: node.Pos(), To: node.End()}
			originals[whole] = node
			return reflect.ValueOf(whole)
		}
		copied := reflect.New(value.Type().Elem())
		for index := range value.Elem().NumField() {
			if field := value.Type().Elem().Field(index); !resolvedFields[field.Name] {
				copied.Elem().Field(index).Set(copyOf(value.Elem().Field(index), originals))
			}
		}
		if copiedNode, isBoth := copied.Interface().(ast.Node); isBoth {
			originals[copiedNode] = node
		}
		return copied
	default:
		return value
	}
}
