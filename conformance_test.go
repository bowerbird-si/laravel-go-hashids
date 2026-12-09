package hashids

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The PHP fixtures come from the Rust port, which owns them (parity.toml, [fixtures] source).
// Each case runs PHP's steps against the Go package and compares every result. A step differs
// where differences.json says the Go port differs, and nowhere else; a failure names the case.

const fixturesDir = "testdata/conformance"

type fixtureCase struct {
	ID          string         `json:"id"`
	Ability     string         `json:"ability"`
	Description string         `json:"description"`
	Setup       map[string]any `json:"setup"`
	Steps       []fixtureStep  `json:"steps"`
}

type fixtureStep struct {
	Call   string          `json:"call"`
	Target json.RawMessage `json:"target"`
	Args   []any           `json:"args"`
	PHP    phpResult       `json:"php"`
	PHPAlt *phpResult      `json:"php_alt"`
}

type phpResult struct {
	OK     json.RawMessage `json:"ok"`
	Throws *struct {
		Class   string `json:"class"`
		Message string `json:"message"`
	} `json:"throws"`
}

// goOnlyCases are cases where Go differs from PHP as the Rust port doesn't, so differences.json
// doesn't list them. The README lists each under Differences from PHP.
var goOnlyCases = map[string]string{
	"alphabet-empty": "an empty alphabet selects DefaultAlphabet, because a zero Config is the default; PHP throws",
}

// coveredElsewhere are abilities whose fixture case is about PHP's own plumbing, so the unit
// test named here proves them instead.
var coveredElsewhere = map[string]string{
	"hashids.interface": "example_test.go: the four methods run",
}

// listedButCovered are abilities differences.json lists for the Go port although Go covers them.
// The entry describes the Rust port, which stops at uint64.
var listedButCovered = map[string]bool{
	"hashids.encode.big": true,
	"hashids.decode.big": true,
}

// pendingEntries are abilities that differ in Go but that differences.json doesn't list yet.
// The README lists each under Differences from PHP.
var pendingEntries = map[string]bool{
	"hashids.multi-byte-split": true,
	"hashids.max-hash-bytes":   true,
}

// trimCharacters are the characters PHP's decode() removes from both ends of a hash.
const trimCharacters = " \t\n\r\x00\x0b"

// Reasons a step can differ. Each is the ability differences.json documents it under.
const (
	reasonConfig     = "config"
	reasonTrim       = "hashids.decode.trim"
	reasonHexMarker  = "hashids.decode.hex.no-marker"
	reasonLineFeed   = "hashids.construct.salt.line-feed"
	reasonHashTooBig = "hashids.decode.hex.big-typeerror"
	reasonMaxBytes   = "hashids.max-hash-bytes"
)

type tally struct {
	cases, strict, lenient, partial int
}

func TestConformance(t *testing.T) {
	differences := goDifferences(t)
	tallies := make(map[string]*tally)
	for _, group := range []string{"construct", "encode", "decode", "hex", "helpers"} {
		for _, c := range loadGroup(t, group) {
			t.Run(group+"/"+c.ID, func(t *testing.T) {
				r := &run{t: t, c: c, differences: differences, codecs: map[string]*Codec{}, results: make([]any, len(c.Steps))}
				r.setup()
				for i := range c.Steps {
					out := r.step(i)
					r.results[i] = out.value
					switch out.kind {
					case equal:
						switch {
						case !out.uncompared:
							r.compared++
						case out.reason == "" || out.reason == c.Ability:
							t.Logf("step %d (%s) answers itself: nothing of Go was called", i, c.Steps[i].Call)
							r.uncompared++
						}
					case different:
						r.compared++
						if !r.allowed(out.reason) {
							t.Fatalf("%s/%s, step %d (%s): Go differs from PHP: %s", group, c.ID, i, c.Steps[i].Call, out.detail)
						}
						// A difference of another ability doesn't count against this one.
						if out.reason == c.Ability || out.reason == reasonConfig {
							r.lenient++
						}
					default:
						t.Logf("step %d (%s) is not compared: %s", i, c.Steps[i].Call, out.detail)
						r.unsupported++
					}
				}
				count := tallies[c.Ability]
				if count == nil {
					count = &tally{}
					tallies[c.Ability] = count
				}
				count.cases++
				switch {
				case r.lenient > 0:
					count.lenient++
				case r.uncompared > 0, r.compared == 0, r.unsupported > 0:
					// A case with a step Go wasn't called for isn't strict.
					count.partial++
				default:
					count.strict++
				}
			})
		}
	}

	// parity.toml agrees with what the fixtures show.
	statuses := parityStatuses(t)
	for ability, status := range statuses {
		if !strings.HasPrefix(ability, "hashids.") {
			continue // the bridge's abilities run in laravelhashids
		}
		count := tallies[ability]
		if status == "covered" && (count == nil || count.strict == 0) && coveredElsewhere[ability] == "" {
			t.Errorf("%s is covered in parity.toml, but no case compares it with PHP without a difference", ability)
		}
		if status == "diverged" && !differences[ability] && !pendingEntries[ability] {
			t.Errorf("%s is diverged in parity.toml, but differences.json doesn't list it for the Go port", ability)
		}
		if status != "planned" && count == nil {
			t.Errorf("%s is %s in parity.toml, but the library fixtures have no case for it", ability, status)
		}
	}
	for ability := range differences {
		if strings.HasPrefix(ability, "hashids.") && statuses[ability] == "covered" && !listedButCovered[ability] {
			t.Errorf("%s is covered in parity.toml, but differences.json lists it for the Go port", ability)
		}
	}
	for ability := range listedButCovered {
		if !differences[ability] {
			t.Errorf("%s: differences.json no longer lists the Go port; remove it from listedButCovered", ability)
		}
	}
	for ability := range pendingEntries {
		if differences[ability] {
			t.Errorf("%s: differences.json lists the Go port now; remove it from pendingEntries", ability)
		}
	}
	for _, ability := range slices.Sorted(maps.Keys(tallies)) {
		count := tallies[ability]
		t.Logf("%-58s %3d cases: %d equal, %d with a documented difference, %d partly without a Go call",
			ability, count.cases, count.strict, count.lenient, count.partial)
	}
}

// loadGroup reads the generated cases of one group, keeping every number exact.
func loadGroup(t *testing.T, group string) []fixtureCase {
	t.Helper()
	var fixture struct {
		Cases []fixtureCase `json:"cases"`
	}
	decodeJSON(t, readFile(t, filepath.Join(fixturesDir, "cases", group+".json")), &fixture)
	if len(fixture.Cases) == 0 {
		t.Fatalf("%s: the fixture group has no cases", group)
	}
	return fixture.Cases
}

// goDifferences reads the abilities differences.json lists for the Go port.
func goDifferences(t *testing.T) map[string]bool {
	t.Helper()
	var doc struct {
		Differences []struct {
			Ability string   `json:"ability"`
			Ports   []string `json:"ports"`
		} `json:"differences"`
	}
	if err := json.Unmarshal(readFile(t, filepath.Join(fixturesDir, "differences.json")), &doc); err != nil {
		t.Fatal(err)
	}
	abilities := make(map[string]bool)
	for _, d := range doc.Differences {
		for _, port := range d.Ports {
			if port == "go" {
				abilities[d.Ability] = true
			}
		}
	}
	if len(abilities) == 0 {
		t.Fatal("differences.json lists nothing for the Go port")
	}
	return abilities
}

// parityStatuses reads each ability's status from parity.toml.
func parityStatuses(t *testing.T) map[string]string {
	t.Helper()
	row := regexp.MustCompile(`(?s)\[\[ability\]\]\nid = "([^"]+)"\n.*?status = "([a-z]+)"`)
	statuses := make(map[string]string)
	for _, m := range row.FindAllStringSubmatch(string(readFile(t, "parity.toml")), -1) {
		statuses[m[1]] = m[2]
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
	equal       outcomeKind = iota // Go answered what PHP answered
	different                      // Go answered something else, for a documented reason
	unsupported                    // Go has no call to compare with
)

type outcome struct {
	kind       outcomeKind
	uncompared bool   // equal without a Go call: the step says nothing about parity
	reason     string // for different: the ability that documents the difference
	detail     string // for different and unsupported: what happened
	value      any    // a string, a []*big.Int or a handle name, for later steps to refer to
}

// run is one fixture case: PHP's steps against Go instances.
type run struct {
	t           *testing.T
	c           fixtureCase
	differences map[string]bool
	codecs      map[string]*Codec // by PHP's handle name
	results     []any
	compared    int
	uncompared  int
	lenient     int
	unsupported int
}

// allowed reports whether differences.json documents the reason Go differs in this case. A
// difference New makes is documented by its cause; any other needs the case listed in
// goOnlyCases.
func (r *run) allowed(reason string) bool {
	if reason == reasonConfig {
		return goOnlyCases[r.c.ID] != ""
	}
	return r.differences[reason] || pendingEntries[reason]
}

// configReason names the ability differences.json documents a rejected Config under.
func configReason(err error) string {
	for _, cause := range [][2]string{
		{"not valid UTF-8", "hashids.construct.alphabet-encoding"},
		{"whitespace or control character", "hashids.construct.alphabet.whitespace-control"},
		{"line feed", reasonLineFeed},
		{"MinLength", "hashids.construct.min-hash-length.limits"},
		{"more than", "hashids.construct.alphabet.max-length"},
	} {
		if strings.Contains(err.Error(), cause[0]) {
			return cause[1]
		}
	}
	return reasonConfig
}

// setup builds h1, the instance a case's steps work on unless they name another.
func (r *run) setup() {
	cfg := Config{Alphabet: DefaultAlphabet}
	for key, value := range r.c.Setup {
		var err error
		switch key {
		case "salt":
			cfg.Salt, err = text(value)
		case "min_hash_length":
			cfg.MinLength, err = whole(value)
		case "alphabet":
			cfg.Alphabet, err = text(value)
		}
		if err != nil {
			return // Go can't build the instance; its steps can't run.
		}
	}
	if c, err := New(cfg); err == nil {
		r.codecs["h1"] = c
	}
}

func (r *run) step(i int) outcome {
	s := r.c.Steps[i]
	switch s.Call {
	case "construct":
		return r.construct(s)
	case "inspect":
		return r.inspect(s)
	case "encode":
		return r.encode(s)
	case "decode":
		return r.decode(s)
	case "encode_hex":
		return r.encodeHex(s)
	case "decode_hex":
		return r.decodeHex(s)
	case "shuffle":
		return r.shuffleStep(s)
	case "hash":
		return r.hashStep(s)
	case "unhash":
		return r.unhashStep(s)
	case "same", "handle_class":
		return r.identity(s)
	}
	return unsupportedStep(s.Call)
}

func unsupportedStep(call string) outcome {
	return outcome{kind: unsupported, detail: "Go has no " + call + " call"}
}

// target is the instance a step works on: the named handle, the one a step returned, or h1.
func (r *run) target(s fixtureStep) *Codec {
	if len(s.Target) == 0 {
		return r.codecs["h1"]
	}
	var ref any
	decodeJSON(r.t, s.Target, &ref)
	value, ok := r.argument(ref)
	if !ok {
		return nil
	}
	name, ok := refName(value)
	if !ok {
		return nil
	}
	return r.codecs[name]
}

func (r *run) construct(s fixtureStep) outcome {
	var cfg Config
	if len(s.Args) > 0 {
		salt, err := text(s.Args[0])
		if err != nil {
			return unsupportedStep("construct")
		}
		cfg.Salt = salt
	}
	if len(s.Args) > 1 {
		n, err := whole(s.Args[1])
		if err != nil {
			return unsupportedStep("construct")
		}
		cfg.MinLength = n
	}
	if len(s.Args) > 2 {
		alphabet, err := text(s.Args[2])
		if err != nil {
			return unsupportedStep("construct")
		}
		cfg.Alphabet = alphabet
	}
	c, err := New(cfg)
	if s.PHP.Throws != nil {
		if err == nil {
			return outcome{kind: different, reason: reasonConfig, detail: "PHP throws " + s.PHP.Throws.Class + ", Go builds the Codec"}
		}
		return outcome{}
	}
	if err != nil {
		return outcome{kind: different, reason: configReason(err), detail: "PHP builds the instance, Go rejects it: " + err.Error()}
	}
	var result struct {
		Handle string `json:"handle"`
	}
	decodeJSON(r.t, s.PHP.OK, &result)
	r.codecs[result.Handle] = c
	return outcome{value: result.Handle}
}

func (r *run) inspect(s fixtureStep) outcome {
	c := r.target(s)
	if c == nil || s.PHP.Throws != nil {
		return unsupportedStep("inspect")
	}
	var want struct {
		Salt          string `json:"salt"`
		MinHashLength *int   `json:"min_hash_length"`
		Alphabet      string `json:"alphabet"`
		Seps          string `json:"seps"`
		Guards        string `json:"guards"`
		Interface     *bool  `json:"interface"`
		ShuffleCache  *int   `json:"shuffle_cache_size"`
	}
	decodeJSON(r.t, s.PHP.OK, &want)
	got := c.Config()
	field, php, ours := "", "", ""
	switch {
	case want.MinHashLength != nil && *want.MinHashLength != got.MinLength:
		field, php, ours = "min_hash_length", fmt.Sprint(*want.MinHashLength), fmt.Sprint(got.MinLength)
	case want.Alphabet != string(c.alphabet):
		field, php, ours = "alphabet", want.Alphabet, string(c.alphabet)
	case want.Seps != string(c.seps):
		field, php, ours = "seps", want.Seps, string(c.seps)
	case want.Guards != string(c.guards):
		field, php, ours = "guards", want.Guards, string(c.guards)
	case want.Salt != got.Salt:
		field, php, ours = "salt", want.Salt, got.Salt
	}
	if field == "" {
		switch {
		case want.ShuffleCache != nil:
			// The size of PHP's shuffle cache has no counterpart: Go keeps no cache. The other
			// fields were compared above, so only a case about the cache counts as not compared.
			return outcome{uncompared: true, reason: "hashids.shuffle.cache"}
		case want.Interface != nil:
			// Whether the instance implements HashidsInterface isn't compared: Go has no such
			// type, and example_test.go runs the four methods on a *Codec. The other fields
			// were compared above, so only a case about the interface counts as not compared.
			return outcome{uncompared: true, reason: "hashids.interface"}
		}
		return outcome{}
	}
	return outcome{kind: different, reason: reasonConfig, detail: fmt.Sprintf("%s is %q in Go, %q in PHP", field, ours, php)}
}
