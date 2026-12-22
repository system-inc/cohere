package load

import (
	"crypto/sha256"
	"maps"
	"os"
	"slices"
	"testing"
)

// listingNameJudgement is how listingKey holds a variable: by go env's answer (answered), as the process gives it
// (given), or both, each of which the test proves by changing that alone, or left out, with why nothing go list prints
// of a kept listing's fields (listedFields) moves with it.
type listingNameJudgement struct {
	answered bool
	given    bool
	leftOut  string
}

// listingFlagsLeftOut is why no cgo flag, nor a pattern allowing or refusing one, moves a listing.
const listingFlagsLeftOut = "only a cgo build reads it (cmd/go/internal/work/exec.go:2878, " +
	"cmd/go/internal/work/security.go), and the fields a kept listing asks hold no flag"

// listingKeyNames judge every variable `go help environment` documents (goHelpEnvironment), and beside them the paths
// go reads that it documents nowhere. A reason cites go1.27.4's source under `$GOROOT/src`.
var listingKeyNames = map[string]listingNameJudgement{
	"AR":                    {leftOut: "only the gccgo toolchain runs it (cmd/go/internal/work/gccgo.go:55)"},
	"CC":                    {answered: true},
	"CGO_CFLAGS":            {leftOut: listingFlagsLeftOut},
	"CGO_CFLAGS_ALLOW":      {leftOut: listingFlagsLeftOut},
	"CGO_CFLAGS_DISALLOW":   {leftOut: listingFlagsLeftOut},
	"CGO_CPPFLAGS":          {leftOut: listingFlagsLeftOut},
	"CGO_CPPFLAGS_ALLOW":    {leftOut: listingFlagsLeftOut},
	"CGO_CPPFLAGS_DISALLOW": {leftOut: listingFlagsLeftOut},
	"CGO_CXXFLAGS":          {leftOut: listingFlagsLeftOut},
	"CGO_CXXFLAGS_ALLOW":    {leftOut: listingFlagsLeftOut},
	"CGO_CXXFLAGS_DISALLOW": {leftOut: listingFlagsLeftOut},
	"CGO_ENABLED":           {answered: true},
	"CGO_FFLAGS":            {leftOut: listingFlagsLeftOut},
	"CGO_FFLAGS_ALLOW":      {leftOut: listingFlagsLeftOut},
	"CGO_FFLAGS_DISALLOW":   {leftOut: listingFlagsLeftOut},
	"CGO_LDFLAGS":           {leftOut: listingFlagsLeftOut},
	"CGO_LDFLAGS_ALLOW":     {leftOut: listingFlagsLeftOut},
	"CGO_LDFLAGS_DISALLOW":  {leftOut: listingFlagsLeftOut},
	"CXX":                   {answered: true},
	"FC":                    {answered: true},
	"GCCGO": {leftOut: "only the gccgo toolchain runs it (cmd/go/internal/work/gccgo.go:34), which -compiler, in the " +
		"key's flags, chooses"},
	"GCCGOTOOLDIR": {leftOut: "only a go built by gccgo reads it (go/build/gccgo.go:13, under the gccgo build tag)"},
	"GIT_ALLOW_PROTOCOL": {leftOut: "only a module fetch through git reads it (cmd/go/internal/vcs/vcs.go:100), and " +
		"a version's files are the same however fetched"},
	"GO111MODULE": {answered: true},
	"GO386":       {answered: true, given: true},
	"GOAMD64":     {answered: true, given: true},
	"GOARCH":      {answered: true, given: true},
	"GOARM":       {answered: true, given: true},
	"GOARM64":     {answered: true, given: true},
	"GOAUTH": {leftOut: "only a module fetch reads it (cmd/go/internal/auth/auth.go:35), and a version's files are " +
		"the same however fetched"},
	"GOBIN": {leftOut: "it places what go installs (cmd/go/internal/load/pkg.go:1881), and a listing keeps no target"},
	"GOCACHE": {leftOut: "it places what go built and its index of the files it read " +
		"(cmd/go/internal/cache/default.go:90), whose answer is the files' own"},
	"GOCACHEPROG": {leftOut: "it stands in for the build cache (cmd/go/internal/cache/default.go:57), whose answer " +
		"is the files' own"},
	"GOCOVERDIR": {leftOut: "only a built program and the test it runs read it (cmd/go/internal/test/test.go:1626)"},
	"GODEBUG":    {answered: true},
	"GOENV": {leftOut: "go env answers what the file sets (cmd/go/internal/cfg/cfg.go:437), asked fresh each run and " +
		"in the key by name; what go reads from the process alone it never reads there " +
		"(listingProcessVariables)"},
	"GOEXE":        {leftOut: "go derives it from `GOOS` (cmd/go/internal/envcmd/env.go:90), in the key"},
	"GOEXPERIMENT": {answered: true},
	"GOFIPS140":    {answered: true},
	"GOFLAGS":      {answered: true},
	"GOGCCFLAGS":   {leftOut: "go prints it and reads it nowhere (cmd/go/internal/envcmd/env.go:273)"},
	"GOHOSTARCH": {leftOut: "go prints the toolchain's own and reads the variable nowhere " +
		"(cmd/go/internal/envcmd/env.go:101)"},
	"GOHOSTOS": {leftOut: "go prints the toolchain's own and reads the variable nowhere " +
		"(cmd/go/internal/envcmd/env.go:102)"},
	"GOINSECURE": {answered: true},
	"GOMIPS":     {given: true},
	"GOMIPS64":   {given: true},
	"GOMOD":      {answered: true},
	"GOMODCACHE": {answered: true},
	"GONOPROXY":  {answered: true},
	"GONOSUMDB":  {answered: true},
	"GOOS":       {answered: true, given: true},
	"GOPATH":     {answered: true},
	"GOPPC64":    {given: true},
	"GOPRIVATE":  {answered: true},
	"GOPROXY":    {answered: true},
	"GORISCV64":  {given: true},
	"GOROOT":     {answered: true},
	"GOSUMDB":    {answered: true},
	"GOTELEMETRY": {leftOut: "go prints its telemetry's mode (cmd/go/internal/envcmd/env.go:120), which no listing " +
		"holds"},
	"GOTELEMETRYDIR": {leftOut: "go prints its telemetry's place (cmd/go/internal/envcmd/env.go:121), which no " +
		"listing holds"},
	"GOTMPDIR": {leftOut: "only a builder makes a directory there (cmd/go/internal/work/action.go:298), and go list " +
		"makes none but for -export, -compiled or a stale field (cmd/go/internal/list/list.go:723), which no " +
		"kept listing asks"},
	"GOTOOLCHAIN": {answered: true},
	"GOTOOLDIR":   {leftOut: "go derives it from `GOROOT` (cmd/go/internal/envcmd/env.go:124), in the key"},
	"GOVCS":       {answered: true},
	"GOVERSION":   {answered: true},
	"GOWASM":      {given: true},
	"GOWORK":      {answered: true},
	"GO_EXTLINK_ENABLED": {leftOut: "only a link reads it (cmd/go/internal/work/exec.go:1618); the imports go list " +
		"adds for an external link never do (cmd/go/internal/load/pkg.go:2722)"},
	"HOME": {leftOut: "it places the go env file, the module cache and `GOPATH`, each of which go env answers fresh " +
		"each run"},
	"PATH": {leftOut: "it moves cgo's default (cmd/go/internal/cfg/cfg.go:174) and the toolchain `GOTOOLCHAIN` " +
		"finds, which go env answers as `CGO_ENABLED`, `GOROOT` and `GOVERSION`"},
	"PKG_CONFIG": {leftOut: "only a cgo build of a package with pkg-config lines runs it " +
		"(cmd/go/internal/work/exec.go:1700)"},
	"XDG_CONFIG_HOME": {leftOut: "it places the go env file alone (os/file.go:582), and go env answers what the file " +
		"sets, asked fresh each run"},
}

// listingKeyInputs are a load's GoEnvironment with a value for each variable go env answers, and nothing of any
// variable the process gives but a home.
func listingKeyInputs() *GoEnvironment {
	answer := map[string]string{}
	for _, name := range goEnvironmentNames {
		answer[name] = "answer of " + name
	}
	return &GoEnvironment{workspace: "/workspace", fullEnvironment: []string{"HOME=/home/someone"}, answer: answer,
		reported: reportedEnvironment{goFlags: []string{"-p=4", "-pgo=off"}}}
}

// Every variable go documents is judged for the kept listing's key, in it or left out with a reason, so a release's new
// variable turns this red until someone decides it. go env's answer of each and the process's own value of it are
// changed one at a time: each moves the key exactly when the judgement says it is held so, and neither moves it for one
// left out, so the table can never claim what the key does not do.
func TestEveryGoVariableIsJudgedForTheKeptListingsKey(test *testing.T) {
	test.Parallel()
	help, readError := os.ReadFile(goHelpEnvironment)
	if readError != nil {
		test.Fatal(readError)
	}
	documented := documentedGoVariables(string(help))
	if len(documented) == 0 {
		test.Fatal("the fixture names no variable, so nothing is judged")
	}
	for _, name := range documented {
		if _, judged := listingKeyNames[name]; !judged {
			test.Errorf("go help environment documents %s, which listingKeyNames judges neither in the kept listing's "+
				"key nor left out of it", name)
		}
	}
	keyOf := func(goEnvironment *GoEnvironment) [sha256.Size]byte {
		return listingKey(goEnvironment, []string{"./..."})
	}
	before := keyOf(listingKeyInputs())
	for _, name := range slices.Sorted(maps.Keys(listingKeyNames)) {
		judgement := listingKeyNames[name]
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if (judgement.answered || judgement.given) == (judgement.leftOut != "") {
				test.Fatalf("%s is judged in the key by go env's answer %t and as given %t, with the reason %q, "+
					"want it in the key or left out", name, judgement.answered, judgement.given, judgement.leftOut)
			}
			answered := listingKeyInputs()
			// The key holds `GOFLAGS` as the whole flags go runs with, so that is what changes it.
			if name == "GOFLAGS" {
				answered.reported.goFlags = append(answered.reported.goFlags, "-tags=cohere_changed")
			} else {
				answered.answer[name] = "cohere_changed"
			}
			if moved := keyOf(answered) != before; moved != judgement.answered {
				test.Errorf("the key moved with go env's answer of %s changed: %t, want %t", name, moved,
					judgement.answered)
			}
			given := listingKeyInputs()
			given.fullEnvironment = append(given.fullEnvironment, name+"=cohere_changed")
			if moved := keyOf(given) != before; moved != judgement.given {
				test.Errorf("the key moved with %s as the process gives it changed: %t, want %t", name, moved,
					judgement.given)
			}
		})
	}
}
