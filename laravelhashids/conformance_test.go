package laravelhashids_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-hashids"
	"github.com/bowerbird-si/laravel-go-hashids/laravelhashids"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
)

// The bridge fixtures (config, factory, manager, provider, facade) come from the Rust port,
// which owns them. Each case starts an application with the package installed and runs PHP's
// steps against it. A step differs where differences.json says the Go port differs, and nowhere
// else; a failure names the case.

const fixturesDir = "../testdata/conformance"

// coveredElsewhere are abilities whose fixture case is about PHP's own plumbing, so the unit
// test named here proves them instead.
var coveredElsewhere = map[string]string{
	"laravel-hashids.manager.construct": "manager_test.go: NewManager builds the connections",
	"laravel-hashids.provider.register": "laravelhashids_test.go: Register installs the manager",
	// The one case is about the factory object, which Go doesn't have; the factory.make cases
	// and New's own tests run hashids.New, which is what getClient() does.
	"laravel-hashids.factory.get-client": "config_test.go: New builds the codec from the config",
}

// listedButCovered are abilities differences.json lists for the Go port although Go covers them.
// None today: the entry that described the Rust port's config section belongs to a divergence
// here now.
var listedButCovered = map[string]bool{}

// pendingEntries are abilities that differ in Go but that differences.json doesn't list for the
// Go port. That file belongs to the fixtures' owner and describes the Rust port; it names Go for
// the differences the two ports share and not for these, which are Go's alone or worded for Rust.
// Each has its reason in parity.toml and its line in the README's Differences from PHP. Remove
// an ability here once the owner lists it.
var pendingEntries = map[string]bool{
	"hashids.max-hash-bytes":                         true,
	"laravel-hashids.config.connection.driver":       true,
	"laravel-hashids.config.connections.alternative": true,
	"laravel-hashids.config.merge":                   true,
	"laravel-hashids.config.publish":                 true,
	"laravel-hashids.facade.alias":                   true,
	"laravel-hashids.facade.manager-methods":         true,
	"laravel-hashids.manager.config-name":            true,
	"laravel-hashids.manager.connection-config":      true,
	"laravel-hashids.manager.connection.falsy-name":  true,
	"laravel-hashids.manager.connections":            true,
	"laravel-hashids.manager.default-set":            true,
	"laravel-hashids.manager.disconnect":             true,
	"laravel-hashids.manager.extend":                 true,
	"laravel-hashids.manager.factory":                true,
	"laravel-hashids.manager.named-config":           true,
	"laravel-hashids.manager.reconnect":              true,
	"laravel-hashids.provider.connection":            true,
	"laravel-hashids.provider.discovery":             true,
	"laravel-hashids.provider.factory":               true,
	"laravel-hashids.provider.manager":               true,
	"laravel-hashids.provider.provides":              true,
}

type fixtureCase struct {
	ID          string        `json:"id"`
	Ability     string        `json:"ability"`
	Description string        `json:"description"`
	Config      any           `json:"app_config"`
	Steps       []fixtureStep `json:"steps"`
}

type fixtureStep struct {
	Call   string          `json:"call"`
	Target json.RawMessage `json:"target"`
	Args   []any           `json:"args"`
	PHP    phpResult       `json:"php"`
}

type phpResult struct {
	OK     json.RawMessage `json:"ok"`
	Throws *struct {
		Class   string `json:"class"`
		Message string `json:"message"`
	} `json:"throws"`
}

type tally struct {
	cases, strict, lenient, partial int
}

func TestBridgeConformance(t *testing.T) {
	differences := goDifferences(t)
	tallies := make(map[string]*tally)
	for _, group := range []string{"config", "factory", "manager", "provider", "facade"} {
		for _, c := range loadGroup(t, group) {
			t.Run(group+"/"+c.ID, func(t *testing.T) {
				b := newBridge(t, c, differences)
				for i := range c.Steps {
					out := b.step(i)
					b.afterStep(c.Steps[i], out)
					b.results[i] = out.value
					switch out.kind {
					case equal:
						// A step Go wasn't called for makes its case partial. Unless the step belongs
						// to another ability, such as the factory a case about making a connection
						// resolves first: that ability's own cases say how it differs.
						switch {
						case !out.uncompared:
							b.compared++
						case out.reason == "" || out.reason == c.Ability:
							t.Logf("step %d (%s) answers itself: nothing of Go was called", i, c.Steps[i].Call)
							b.uncompared++
						}
					case different:
						b.compared++
						if !b.allowed(out.reason) {
							t.Fatalf("%s/%s, step %d (%s): Go differs from PHP: %s", group, c.ID, i, c.Steps[i].Call, out.detail)
						}
						// A difference of another ability doesn't count against this one.
						if out.reason == c.Ability || out.reason == reasonEmptyAlphabet {
							b.lenient++
						}
					default:
						t.Logf("step %d (%s) is not compared: %s", i, c.Steps[i].Call, out.detail)
						b.unsupported++
					}
				}
				count := tallies[c.Ability]
				if count == nil {
					count = &tally{}
					tallies[c.Ability] = count
				}
				count.cases++
				switch {
				case b.lenient > 0:
					count.lenient++
				case b.uncompared > 0, b.compared == 0, b.unsupported > 0:
					// A case with a step Go wasn't called for isn't strict.
					count.partial++
				default:
					count.strict++
				}
			})
		}
	}

	statuses := parityStatuses(t)
	for ability, status := range statuses {
		if !strings.HasPrefix(ability, "laravel-hashids.") {
			continue // the library's abilities run in the hashids package
		}
		count := tallies[ability]
		if status == "covered" && (count == nil || count.strict == 0) && coveredElsewhere[ability] == "" {
			t.Errorf("%s is covered in parity.toml, but no case compares it with PHP without a difference", ability)
		}
		if status == "diverged" && !differences[ability] && !pendingEntries[ability] {
			t.Errorf("%s is diverged in parity.toml, but differences.json doesn't list it for the Go port", ability)
		}
		if status != "planned" && count == nil {
			t.Errorf("%s is %s in parity.toml, but the bridge fixtures have no case for it", ability, status)
		}
	}
	for ability := range differences {
		if strings.HasPrefix(ability, "laravel-hashids.") && statuses[ability] == "covered" && !listedButCovered[ability] {
			t.Errorf("%s is covered in parity.toml, but differences.json lists it for the Go port", ability)
		}
	}
	for ability := range listedButCovered {
		if !differences[ability] {
			t.Errorf("%s: differences.json no longer lists the Go port; remove it from listedButCovered", ability)
		}
	}
	for _, ability := range slices.Sorted(maps.Keys(tallies)) {
		count := tallies[ability]
		t.Logf("%-52s %3d cases: %d equal, %d with a documented difference, %d partly without a Go call",
			ability, count.cases, count.strict, count.lenient, count.partial)
	}
}

func TestBridgeCompareMaxBytesBoundary(t *testing.T) {
	b := &bridge{t: t, differences: goDifferences(t)}
	if !b.allowed(reasonMaxBytes) {
		t.Fatalf("bridge.allowed(%q) = false, want true", reasonMaxBytes)
	}

	const limit = 8
	atLimit := strings.Repeat("a", limit)
	overLimit := strings.Repeat("a", limit+1)

	// At or below maxBytes: normal matches succeed on all three comparators.
	strStepAt := fixtureStep{PHP: phpResult{OK: json.RawMessage(`"` + atLimit + `"`)}}
	if out := b.compareString(strStepAt, limit, func() (string, error) { return atLimit, nil }); out.kind != equal {
		t.Fatalf("compareString at limit = %+v, want equal", out)
	}
	numStep := fixtureStep{PHP: phpResult{OK: json.RawMessage(`[1]`)}}
	if out := b.compareNumbers(numStep, atLimit, limit, func() ([]*big.Int, error) { return []*big.Int{big.NewInt(1)}, nil }); out.kind != equal {
		t.Fatalf("compareNumbers at limit = %+v, want equal", out)
	}
	hexStep := fixtureStep{PHP: phpResult{OK: json.RawMessage(`"deadbeef"`)}}
	if out := b.compareHex(hexStep, atLimit, limit, func() (string, error) { return "deadbeef", nil }, func(string) (string, error) { return atLimit, nil }); out.kind != equal {
		t.Fatalf("compareHex at limit = %+v, want equal", out)
	}

	// Strictly above maxBytes: ErrTooLong is classified as allowed reasonMaxBytes.
	strStepOver := fixtureStep{PHP: phpResult{OK: json.RawMessage(`"` + overLimit + `"`)}}
	if out := b.compareString(strStepOver, limit, func() (string, error) { return "", hashids.ErrTooLong }); out.kind != different || out.reason != reasonMaxBytes || !b.allowed(out.reason) {
		t.Fatalf("compareString over limit = %+v, want allowed %q", out, reasonMaxBytes)
	}
	if out := b.compareNumbers(numStep, overLimit, limit, func() ([]*big.Int, error) { return nil, hashids.ErrTooLong }); out.kind != different || out.reason != reasonMaxBytes || !b.allowed(out.reason) {
		t.Fatalf("compareNumbers over limit = %+v, want allowed %q", out, reasonMaxBytes)
	}
	if out := b.compareHex(hexStep, overLimit, limit, func() (string, error) { return "", hashids.ErrTooLong }, func(string) (string, error) { return overLimit, nil }); out.kind != different || out.reason != reasonMaxBytes || !b.allowed(out.reason) {
		t.Fatalf("compareHex over limit = %+v, want allowed %q", out, reasonMaxBytes)
	}
}

func loadGroup(t *testing.T, group string) []fixtureCase {
	t.Helper()
	var fixture struct {
		Cases []fixtureCase `json:"cases"`
	}
	decodeJSON(t, readFile(t, fixturesDir+"/cases/"+group+".json"), &fixture)
	if len(fixture.Cases) == 0 {
		t.Fatalf("%s: the fixture group has no cases", group)
	}
	return fixture.Cases
}

func goDifferences(t *testing.T) map[string]bool {
	t.Helper()
	var doc struct {
		Differences []struct {
			Ability string   `json:"ability"`
			Ports   []string `json:"ports"`
		} `json:"differences"`
	}
	if err := json.Unmarshal(readFile(t, fixturesDir+"/differences.json"), &doc); err != nil {
		t.Fatal(err)
	}
	abilities := make(map[string]bool)
	for _, d := range doc.Differences {
		if slices.Contains(d.Ports, "go") {
			abilities[d.Ability] = true
		}
	}
	if len(abilities) == 0 {
		t.Fatal("differences.json lists nothing for the Go port")
	}
	return abilities
}

func parityStatuses(t *testing.T) map[string]string {
	t.Helper()
	statuses := make(map[string]string)
	id := ""
	for _, line := range strings.Split(string(readFile(t, "../parity.toml")), "\n") {
		switch {
		case strings.HasPrefix(line, "id = "):
			id = strings.Trim(strings.TrimPrefix(line, "id = "), `"`)
		case strings.HasPrefix(line, "status = "):
			statuses[id] = strings.Trim(strings.TrimPrefix(line, "status = "), `"`)
		}
	}
	if len(statuses) == 0 {
		t.Fatal("parity.toml has no ability rows")
	}
	return statuses
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decodeJSON(t *testing.T, data []byte, into any) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		t.Fatalf("%s: %v", data[:min(len(data), 80)], err)
	}
}

type outcomeKind int

const (
	equal     outcomeKind = iota // Go answered what PHP answered
	different                    // Go answered something else, for a documented reason
	unmatched                    // Go has no call to compare with
)

type outcome struct {
	kind       outcomeKind
	uncompared bool // equal without a Go call: the step says nothing about parity
	reason     string
	detail     string
	value      any // a handle name or a string, for later steps to refer to
}

// appSettings is a case's app_config as the Go package takes it.
type appSettings struct {
	defaultName   string
	hasDefault    bool
	connections   map[string]hashids.Config
	hasConnection bool
	// invalid holds the connections PHP can't use either: a null or integer salt, a null or
	// string length, a null alphabet. Go's typed Config can't hold those, so the runner keeps a
	// placeholder and refuses the connection when a step asks for it.
	invalid map[string]bool
	// emptyAlphabet holds the connections configured with an empty alphabet, which Go reads as
	// the default one while PHP throws.
	emptyAlphabet map[string]bool
}

// parseAppConfig reads app_config: keys nested under `hashids`, or written with dots.
func parseAppConfig(t *testing.T, value any) appSettings {
	t.Helper()
	s := appSettings{connections: map[string]hashids.Config{}, invalid: map[string]bool{}, emptyAlphabet: map[string]bool{}}
	if value == nil {
		return s
	}
	var walk func(path []string, node any)
	walk = func(path []string, node any) {
		switch v := node.(type) {
		case map[string]any:
			for _, key := range slices.Sorted(maps.Keys(v)) {
				walk(slices.Concat(path, strings.Split(key, ".")), v[key])
			}
		default:
			s.set(t, path, v)
		}
	}
	walk(nil, value)
	return s
}

// set applies one setting, written as a path below `hashids`.
func (s *appSettings) set(t *testing.T, path []string, value any) {
	t.Helper()
	if len(path) < 2 || path[0] != "hashids" {
		return
	}
	switch {
	case slices.Equal(path, []string{"hashids", "default"}):
		if name, ok := value.(string); ok {
			s.defaultName, s.hasDefault = name, true
		}
	case len(path) == 4 && path[1] == "connections":
		name, field := path[2], path[3]
		connection := s.connections[name]
		switch field {
		case "salt":
			if salt, ok := value.(string); ok {
				connection.Salt = salt
			} else {
				s.invalid[name] = true
			}
		case "length":
			if n, ok := value.(json.Number); ok && !strings.ContainsAny(n.String(), ".eE") {
				if length, err := whole(n); err == nil {
					connection.MinLength = length
				} else {
					s.invalid[name] = true
				}
			} else {
				s.invalid[name] = true
			}
		case "alphabet":
			if alphabet, ok := value.(string); ok {
				connection.Alphabet = alphabet
				s.emptyAlphabet[name] = alphabet == ""
			} else {
				s.invalid[name] = true
			}
		default:
			// `driver` and any other key: Go builds the connection from its other settings.
		}
		s.connections[name] = connection
		s.hasConnection = true
	}
}

func whole(n json.Number) (int, error) {
	var i int
	_, err := fmt.Sscan(n.String(), &i)
	return i, err
}

// bridge is one fixture case: an application with the package installed, and PHP's steps.
type bridge struct {
	t             *testing.T
	c             fixtureCase
	differences   map[string]bool
	app           *laravel.App
	ctx           context.Context
	startErr      error
	manager       *hashids.Manager
	invalid       map[string]bool // connections PHP can't use either; the runner refuses them
	handles       map[string]any  // by PHP's handle name: a *hashids.Manager or a *hashids.Codec
	results       []any
	compared      int
	uncompared    int
	lenient       int
	unsupported   int
	broken        string          // a call without a Go equivalent that later steps build on
	emptyAlphabet map[string]bool // connections configured with an empty alphabet
}

// newBridge starts the application the case's app_config describes. PHP builds a connection
// when it's first used; Go builds every connection at startup, so a connection Go rejects fails
// the application here.
func newBridge(t *testing.T, c fixtureCase, differences map[string]bool) *bridge {
	t.Helper()
	b := &bridge{t: t, c: c, differences: differences, handles: map[string]any{}, results: make([]any, len(c.Steps))}
	settings := parseAppConfig(t, c.Config)
	cfg := hashids.DefaultManagerConfig()
	if settings.hasConnection {
		cfg.Connections = settings.connections
	}
	if settings.hasDefault {
		cfg.Default = settings.defaultName
	}
	b.invalid = settings.invalid
	b.emptyAlphabet = settings.emptyAlphabet
	if _, ok := cfg.Connections[cfg.Default]; !ok {
		// PHP names any connection as the default and fails only when it's used. Go refuses to
		// start without it, so the runner keeps a placeholder and refuses it when a step asks.
		cfg.Connections[cfg.Default] = hashids.Config{}
		b.invalid[cfg.Default] = true
	}
	pkg := laravelhashids.New(func(m *hashids.ManagerConfig, _ *config.Env) { *m = cfg })
	app, err := laravel.New(laravel.Options{Config: laraveltest.Config(), Env: config.NewEnv(nil), Packages: []laravel.Package{pkg}})
	if err != nil {
		b.startErr = err
		return b
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	b.app, b.ctx = app, app.Context(context.Background())
	b.manager = laravelhashids.From(b.ctx)
	// The application's manager is handle h1.
	b.handles["h1"] = b.manager
	return b
}
