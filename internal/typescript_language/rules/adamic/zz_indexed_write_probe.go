package adamic

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// Scratch probe for #r6vr7em, never merged: one ZZS line per site and one ZZP line per slow pair, to stderr.

var probeLock sync.Mutex

func probeLine(format string, arguments ...any) {
	probeLock.Lock()
	defer probeLock.Unlock()
	fmt.Fprintf(os.Stderr, format+"\n", arguments...)
}

func probeText(typeChecker *checker.Checker, subject *checker.Type) string {
	if subject == nil {
		return "nil"
	}
	text := strings.Join(strings.Fields(type_checking.StableTypeText(typeChecker, subject)), " ")
	if len(text) > 110 {
		text = text[:110] + "..."
	}
	return text
}

func probeName(node *ast.Node) string {
	if name := node.Name(); name != nil && name.Kind == ast.KindIdentifier {
		return name.Text()
	}
	return "anonymous"
}

// probeScopeReason names the innermost ancestor that puts a site in a type parameter's scope, in
// outOfTypeParameterScope's order, or "out" when none does.
func probeScopeReason(typeChecker *checker.Checker, site *ast.Node) string {
	for current := site.Parent; current != nil; current = current.Parent {
		if ast.IsClassLike(current) {
			if len(current.TypeParameters()) != 0 {
				return "class-generic:" + probeName(current)
			}
			return "class-this:" + probeName(current)
		}
		if current.Kind == ast.KindInterfaceDeclaration {
			return "interface:" + probeName(current)
		}
		if current.Kind == ast.KindTypeAliasDeclaration && len(current.TypeParameters()) != 0 {
			return "alias"
		}
		if !ast.IsFunctionLike(current) {
			continue
		}
		if len(current.TypeParameters()) != 0 {
			return "function-syntactic"
		}
		signature := typeChecker.GetSignatureFromDeclaration(current)
		if signature == nil {
			return "function-nil-signature"
		}
		if len(signature.TypeParameters()) != 0 {
			return "function-contextual"
		}
	}
	return "out"
}

type indexedWriteProbe struct {
	ruleContext rule.Context
	where       string
	pairs       int
	last        time.Time
	lastPair    flow.Pair
	hasLast     bool
	overhead    time.Duration
	listen      *listenProbe
}

func newIndexedWriteProbe(ruleContext rule.Context, site flow.Site) *indexedWriteProbe {
	line := scanner.GetECMALineOfPosition(ruleContext.SourceFile, site.Node.Pos()) + 1
	return &indexedWriteProbe{
		ruleContext: ruleContext,
		where:       fmt.Sprintf("%s:%d", ruleContext.SourceFile.FileName().AsString(), line),
	}
}

// pair charges the time since the last judged pair to that pair, the walker's expansion of it.
func (probe *indexedWriteProbe) pair(pair flow.Pair) {
	probe.close(time.Now())
	probe.pairs++
	probe.last, probe.lastPair, probe.hasLast = time.Now(), pair, true
}

func (probe *indexedWriteProbe) close(now time.Time) {
	if !probe.hasLast {
		return
	}
	elapsed := now.Sub(probe.last)
	if elapsed >= 2*time.Millisecond {
		defer func() { probe.overhead += time.Since(now) }()
		probeLine("ZZP %d %d %s %s => %s", elapsed.Microseconds(), len(probe.lastPair.Path), probe.where,
			probeText(probe.ruleContext.TypeChecker, probe.lastPair.Source),
			probeText(probe.ruleContext.TypeChecker, probe.lastPair.Target))
	}
	probe.hasLast = false
}

func (probe *indexedWriteProbe) site(started time.Time, outcome string, reason string, site flow.Site) {
	now := time.Now()
	elapsed := now.Sub(started) - probe.overhead
	probe.listen.visit += elapsed
	switch outcome {
	case "early":
		probe.listen.early++
	case "skip":
		probe.listen.skipped++
	default:
		probe.listen.walked++
	}
}

// listenProbe times each listener call of one file: the whole call, and the part spent visiting its sites, so the
// rest is the walker finding them. ZZL us visit-us calls-before kind scope where.
type listenProbe struct {
	ruleContext rule.Context
	visit       time.Duration
	calls       int
	early       int
	skipped     int
	walked      int
}

func (listen *listenProbe) wrap(listeners rule.Listeners) rule.Listeners {
	for kind, listener := range listeners {
		listeners[kind] = func(node *ast.Node) {
			listen.visit = 0
			listen.early, listen.skipped, listen.walked = 0, 0, 0
			started := time.Now()
			listener(node)
			elapsed := time.Since(started)
			scope := "in"
			if listenOutOfScope(listen.ruleContext.TypeChecker, node) {
				scope = "out"
			}
			line := scanner.GetECMALineOfPosition(listen.ruleContext.SourceFile, node.Pos()) + 1
			probeLine("ZZL %d %d %d %s %s %d %d %d %s:%d", elapsed.Nanoseconds(), listen.visit.Nanoseconds(), listen.calls,
				kind.String(), scope, listen.early, listen.skipped, listen.walked,
				listen.ruleContext.SourceFile.FileName().AsString(), line)
			listen.calls++
		}
	}
	return listeners
}

// listenOutOfScope is outOfTypeParameterScope counting the listened node itself.
func listenOutOfScope(typeChecker *checker.Checker, node *ast.Node) bool {
	for current := node; current != nil; current = current.Parent {
		if ast.IsClassLike(current) || current.Kind == ast.KindInterfaceDeclaration {
			return false
		}
		if current.Kind == ast.KindTypeAliasDeclaration && len(current.TypeParameters()) != 0 {
			return false
		}
		if !ast.IsFunctionLike(current) {
			continue
		}
		if len(current.TypeParameters()) != 0 {
			return false
		}
		if signature := typeChecker.GetSignatureFromDeclaration(current); signature == nil ||
			len(signature.TypeParameters()) != 0 {
			return false
		}
	}
	return true
}
