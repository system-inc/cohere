package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationServer is a library that lets a project add to its request, by its own module and by a global
// namespace, as Fastify and Express do.
const callerDataMutationServer = `declare namespace Served { interface Request {} }
declare module 'server' {
    export interface SessionData { id: string }
    export interface Request extends Served.Request { url: string; session: SessionData }
}
`

const callerDataMutationServerImports = `import type { Request } from 'server';
interface UserType { name: string; roles: string[] }
declare module 'server' {
    interface Request { user?: UserType }
    interface SessionData { cart: string[] }
}
declare global { namespace Served { interface Request { startedAt: number } } }
interface OwnRequest extends Request { owner: UserType }
interface TwiceType { user?: UserType }
interface TwiceType { other?: UserType }
`

// TestAMemberAddedToALibrarysObject: a property that the project adds to a library's interface is a slot on the
// library's object, there to pass something along in, and writing it changes nothing of a caller's (#90sahcq). What's
// put there from elsewhere is still its owner's, and so is an object whose type is the project's own.
func TestAMemberAddedToALibrarysObject(test *testing.T) {
	test.Parallel()
	const head = "export function serve(request: Request, user: UserType): number { "
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"in the library's module":    {head + "request.user = user; return 1; }", nil},
		"in a global namespace":      {head + "request.startedAt = 1; return 1; }", nil},
		"in brackets":                {head + "request['user'] = user; return 1; }", nil},
		"taken away again":           {head + "delete request.user; return 1; }", nil},
		"by Object.assign":           {head + "Object.assign(request, { user }); return 1; }", nil},
		"what the slot holds":        {head + "request.session.cart.push(user.name); return 1; }", nil},
		"what the slot holds, taken": {head + "const { cart } = request.session; cart.push(user.name); return 1; }", nil},
		"what is put there, changed as well": {
			head + "request.user = user; user.roles.push('admin'); return 1; }", []string{"user.roles.push"},
		},
		"on a type of the project's that extends the library's": {
			"export function serve(request: OwnRequest, user: UserType): number { request.owner = user; return 1; }",
			[]string{"request.owner"},
		},
		"on a type that the project itself writes twice": {
			"export function serve(request: TwiceType, user: UserType): number { request.user = user; return 1; }",
			[]string{"request.user"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := contractMarkerProgram(map[string]string{
				correctnessNoCallerDataMutationFile:     callerDataMutationServerImports + row.source + "\n",
				correctnessNoCallerDataMutationHostFile: correctnessNoCallerDataMutationHost,
				"/repository/source/Server.d.ts":        callerDataMutationServer,
			})
			result := rule_testing.RunTypedFiles(test, CorrectnessNoCallerDataMutation, files,
				correctnessNoCallerDataMutationFile)
			correctnessNoCallerDataMutationExpect(test, result, row.want...)
			if len(row.want) == 0 {
				rule_testing.ExpectClean(test, result)
			}
		})
	}
}
