// Copyright 2013 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package intermediate_representation

// This file defines the AST test for the blank identifier.

import "go/ast"

// isBlankIdent returns true iff `expression` is an Ident with name "_", in parentheses or not: `for key, (_) = range m`
// is Go, and go/types records no type for the parentheses either.
// They have no associated types.Object, and thus no type.
func isBlankIdent(expression ast.Expr) bool {
	id, ok := ast.Unparen(expression).(*ast.Ident)
	return ok && id.Name == "_"
}
