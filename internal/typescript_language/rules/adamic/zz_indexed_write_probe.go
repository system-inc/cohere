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
	probe.close(now)
	if outcome != "walk" {
		probeLine("ZZS %d %d %s %s %s", elapsed.Microseconds(), probe.pairs, outcome, reason, probe.where)
		return
	}
	probeLine("ZZS %d %d %s %s %s | %s => %s", elapsed.Microseconds(), probe.pairs, outcome, reason,
		probe.where, probeText(probe.ruleContext.TypeChecker, site.Source),
		probeText(probe.ruleContext.TypeChecker, site.Target))
}
