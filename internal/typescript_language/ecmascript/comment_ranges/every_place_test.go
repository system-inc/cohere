package comment_ranges

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// everyPlace is code with a space between each two tokens, a statement or so of each kind.
var everyPlace = []string{
	"import a , { b as c , type D } from 'e' with { type : 'json' } ;",
	"import * as a from 'b' ; import 'c' ; import d = require ( 'e' ) ;",
	"export { a as b } from 'c' ; export * as d from 'e' ; export default f ;",
	"@ a ( ) @ b export abstract class C < D extends E = F > extends G < D > implements H , I { }",
	"class A { static readonly b ? : c = 1 ; declare d ; #e = 2 ; static { f ( ) ; } [ g ] ! : h ; ; }",
	"class A { constructor ( private b : c , ... d : e [ ] ) { super ( ) ; } get f ( ) { return 1 ; } async * g ( ) { } }",
	"interface A < B > extends C { ( d : e ) : f ; new ( ) : g ; readonly [ h : string ] : i ; j ? ( ) : k }",
	"type A = { readonly [ B in C as D ] ? : E } ; type F = { - readonly [ G in H ] - ? : I } ;",
	"type A = B extends infer C extends D ? E [ 'f' ] : keyof G | ( typeof h ) & readonly i [ ] ;",
	"type A = [ b : c , d ? : e , ... f : g [ ] ] ; type H = ( i : j ) => asserts i is k ; type L = import ( 'm' ) . N < O > ;",
	"type A = abstract new ( ) => b ; type C = `d${ E }f` ; type G = unique symbol ; type H = - 1 ;",
	"enum A { B = 1 , 'c' , } const enum D { } declare module 'e' { } namespace F . G { } declare global { }",
	"function a ( this : b , { c : d = 1 , ... e } : f , [ , g ] = h ) : i { return ; }",
	"async function * a ( ) { yield ; yield * b ; await c ; for await ( const d of e ) { } }",
	"if ( a ) { } else if ( b ) c ( ) ; else { } while ( d ) { break ; } do { continue ; } while ( e ) ;",
	"for ( let a = 0 , b ; a < b ; a ++ ) ; for ( const c in d ) { } for ( ; ; ) { }",
	"a : for ( const b of c ) { continue a ; } switch ( d ) { case 1 : case 2 : { } default : e ( ) ; }",
	"try { a ( ) ; } catch { } finally { } try { } catch ( b ) { throw c ; } debugger ;",
	"const a = ( b , c ) => ( { d , 'e' : f , [ g ] : h , ... i , j ( ) { } , get k ( ) { return 1 ; } , } ) ;",
	"const a = async b => { } , c = async ( ) => { } , d = function e ( ) { } , f = class { } ;",
	"a ?. b ?. [ c ] ?. ( d ) ; new e ; new f . g < h > ( i , ) ; j `k${ l }m${ n }o` ; new . target ;",
	"a = b ?? c ; d ||= e ; f = ( g , h ) ; typeof i ; void 0 ; delete j . k ; - l ; ! m ; n -- ; ++ o ;",
	"const a = b as c satisfies d ; const e = f ! ; const g = [ , h , ... i , ] ; const j = /k/g , l = 1n ;",
	"let a ! : b ; using c = d ; import ( 'e' ) ; import . meta . f ; a ? b : c ; a in b ; a instanceof b ;",
}

// everyPlaceOfAPage is the tags and braces of an element, where a comment may stand between two tokens. Text is left
// out, since a comment there is text.
var everyPlaceOfAPage = []string{
	"const a = < b . c < d > e = 'f' g = { h } i-j { ... k } l : m = { < n / > } / > ;",
	"const a = < b >{ c }</ b > ; const d = < ></ > ; const e = < f >{ ... g }</ f > ;",
}

// A comment between any two tokens is found, wherever in a file they stand, and nothing else is.
func TestOfFindsACommentBetweenAnyTwoTokens(test *testing.T) {
	test.Parallel()
	check := func(fileName tspath.RootedFilePath, tokens []string, place int, comment string) {
		before := strings.Join(tokens[:place], " ") + " "
		source := before + comment + " " + strings.Join(tokens[place:], " ")
		sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: fileName,
			PathKey:  tspath.PathKey(fileName),
		}, source, core.EnsureScriptKindFromFileName(fileName))
		if len(sourceFile.Diagnostics()) != 0 {
			test.Errorf("%q doesn't parse: %s", source, sourceFile.Diagnostics()[0].String())
			return
		}
		want := []Range{{Start: len(before), End: len(before) + len(comment), IsBlock: true}}
		if got := Of(sourceFile); !slices.Equal(got, want) {
			test.Errorf("%q holds comments at %v, want %v", source, got, want)
		}
	}
	for _, code := range everyPlace {
		tokens := strings.Split(code, " ")
		for place := range len(tokens) + 1 {
			check("/repository/Code.ts", tokens, place, "/* it's */")
		}
	}
	for _, page := range everyPlaceOfAPage {
		tokens := strings.Split(page, " ")
		for place := range len(tokens) + 1 {
			check("/repository/View.tsx", tokens, place, "/* it's */")
		}
	}
}
