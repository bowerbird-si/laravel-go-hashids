package laravelhashids_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-hashids"
	"github.com/bowerbird-si/laravel-go-hashids/laravelhashids"
)

type jsonNumber = json.Number

// Reasons a step can differ. Each is an ability differences.json documents, except the last,
// which is a difference of the Go port alone that the README lists.
const (
	reasonAlternative   = "laravel-hashids.config.connections.alternative"
	reasonConnections   = "laravel-hashids.manager.connections"
	reasonFalsyName     = "laravel-hashids.manager.connection.falsy-name"
	reasonNamedConfig   = "laravel-hashids.manager.named-config"
	reasonDefaultSet    = "laravel-hashids.manager.default-set"
	reasonLengthLimits  = "hashids.construct.min-hash-length.limits"
	reasonLineFeed      = "hashids.construct.salt.line-feed"
	reasonWhitespace    = "hashids.construct.alphabet.whitespace-control"
	reasonAlphabetSize  = "hashids.construct.alphabet.max-length"
	reasonMaxBytes      = "hashids.max-hash-bytes"
	reasonTrim          = "hashids.decode.trim"
	reasonHexMarker     = "hashids.decode.hex.no-marker"
	reasonEmptyAlphabet = "go:empty-alphabet"
	reasonManager       = "laravel-hashids.provider.manager"
	reasonConnection    = "laravel-hashids.provider.connection"
	reasonRegister      = "laravel-hashids.provider.register"
	reasonNone          = ""
)

// trimCharacters are the characters PHP's decode() removes from both ends of a hash.
const trimCharacters = " \t\n\r\x00\x0b"

// theFactory stands for HashidsFactory in PHP's container: hashids.New in Go.
type theFactory struct{}

// errInvalid marks a connection whose config PHP can't use either, because of a value's type.
var errInvalid = errors.New("a null salt or a string length, which Go's Config can't hold")

// simulatedConfig are abilities whose fixture cases arrive as Go code configuration. PHP merges
// its config files at boot; the runner can only load the same settings as code, so a config_get
// in those cases compares the runner's own translation.
var simulatedConfig = map[string]bool{
	"laravel-hashids.config.merge":  true,
	"laravel-hashids.provider.boot": true,
}

func unsupported(call string) outcome {
	return outcome{kind: unmatched, detail: "Go has no " + call + " call"}
}

func (b *bridge) difference(reason, detail string) outcome {
	return outcome{kind: different, reason: reason, detail: detail}
}

// allowed reports whether a step's difference is documented: by differences.json, or, for a
// difference the fixtures' owner doesn't list for Go, by pendingEntries with its reason in
// parity.toml.
func (b *bridge) allowed(reason string) bool {
	if reason == reasonNone {
		return false
	}
	return reason == reasonEmptyAlphabet || b.differences[reason] || pendingEntries[reason]
}

// startCause names the ability that documents a connection Go refuses to build.
func startCause(err error) string {
	for _, cause := range [][2]string{
		{"MinLength", reasonLengthLimits},
		{"line feed", reasonLineFeed},
		{"whitespace or control character", reasonWhitespace},
		{"more than", reasonAlphabetSize},
	} {
		if strings.Contains(err.Error(), cause[0]) {
			return cause[1]
		}
	}
	return reasonNone
}

func (b *bridge) step(i int) outcome {
	s := b.c.Steps[i]
	if b.startErr != nil {
		// Go builds every connection at startup; PHP fails when the connection is first used.
		if s.PHP.Throws != nil {
			return outcome{}
		}
		return b.difference(startCause(b.startErr), "the application doesn't start: "+b.startErr.Error())
	}
	if b.broken != "" {
		return outcome{kind: unmatched, detail: "after " + b.broken + ", which has no Go call"}
	}
	switch s.Call {
	case "config_get":
		if simulatedConfig[b.c.Ability] || b.invalid[b.manager.DefaultName()] {
			// PHP merges its config from files at boot; the runner loaded the case's config as Go
			// code configuration, or started the application with a placeholder for a default Go
			// refuses. The two arrays hold the runner's own translation, so nothing is compared.
			return outcome{uncompared: true}
		}
		return b.configGet(s)
	case "manager_default_get":
		var want string
		decodeJSON(b.t, s.PHP.OK, &want)
		if want != b.manager.DefaultName() {
			return b.difference(reasonNone, fmt.Sprintf("the default is %q in Go, %q in PHP", b.manager.DefaultName(), want))
		}
		if b.invalid[want] {
			return outcome{uncompared: true} // a placeholder Go would not have started with
		}
		return outcome{}
	case "manager_default_set":
		return b.managerDefaultSet(s)
	case "manager_connection", "manager_connection_config":
		return b.managerConnection(s)
	case "manager_connections":
		return b.managerConnections(s)
	case "manager_call", "facade_call":
		return b.call(s)
	case "provider_resolve":
		return b.providerResolve(s)
	case "factory_make":
		return b.factoryMake(s)
	case "encode":
		return b.encode(s)
	case "decode":
		return b.decode(s)
	case "inspect":
		return b.inspect(s)
	case "same", "handle_class":
		return b.identity(s)
	}
	return unsupported(s.Call)
}

// afterStep remembers a step without a Go equivalent that the steps after it build on.
func (b *bridge) afterStep(s fixtureStep, out outcome) {
	if out.kind != unmatched {
		return
	}
	switch s.Call {
	case "manager_extend", "manager_new", "manager_reconnect", "manager_disconnect",
		"manager_make_connection", "manager_create_connection", "manager_call", "facade_call", "alias_call":
		b.broken = s.Call
	}
}

// connection answers a connection as the package does.
func (b *bridge) connection(name string) (*hashids.Codec, error) {
	if name == "" {
		name = b.manager.DefaultName()
	}
	if b.invalid[name] {
		return nil, errInvalid
	}
	return b.manager.Connection(name)
}

// refused compares a call Go refused.
func (b *bridge) refused(s fixtureStep, err error) outcome {
	if s.PHP.Throws != nil {
		return outcome{uncompared: errors.Is(err, errInvalid)} // both refuse; a value Go's Config can't hold calls nothing
	}
	return b.difference(reasonNone, "PHP answers, Go refuses: "+err.Error())
}

// connectionRefused is refused for a named connection: three reasons are documented.
func (b *bridge) connectionRefused(s fixtureStep, name string, err error) outcome {
	if s.PHP.Throws != nil {
		if errors.Is(err, errInvalid) {
			return outcome{uncompared: true}
		}
		if !errors.Is(err, hashids.ErrUnknownConnection) {
			return b.difference(reasonNone, "PHP throws InvalidArgumentException; Go refuses with "+err.Error())
		}
		return outcome{}
	}
	switch {
	case !errors.Is(err, errInvalid) && name == "alternative":
		return b.difference(reasonAlternative, "PHP ships the `alternative` connection; Go doesn't")
	case !errors.Is(err, errInvalid) && name == "0":
		return b.difference(reasonFalsyName, `PHP reads "0" as the default connection; Go has no connection "0"`)
	case errors.Is(err, hashids.ErrUnknownConnection) && strings.Contains(name, "."):
		return b.difference(reasonNamedConfig, "PHP reads a name with a dot as a path into nested config")
	}
	return b.refused(s, err)
}

// handleResult registers what a step returned under PHP's handle name.
func (b *bridge) handleResult(s fixtureStep, value any, err error) outcome {
	if err != nil {
		return b.refused(s, err)
	}
	return outcome{value: b.register(s, value)}
}

// register stores an instance under the handle name PHP's result gives it.
func (b *bridge) register(s fixtureStep, value any) string {
	var result struct {
		Handle string `json:"handle"`
	}
	decodeJSON(b.t, s.PHP.OK, &result)
	b.handles[result.Handle] = value
	return result.Handle
}

func (b *bridge) managerConnection(s fixtureStep) outcome {
	name := ""
	if len(s.Args) > 0 && s.Args[0] != nil {
		name = s.Args[0].(string)
	}
	c, err := b.connection(name)
	if s.Call == "manager_connection" {
		if err != nil {
			return b.connectionRefused(s, name, err)
		}
		if s.PHP.Throws != nil {
			configured := name
			if configured == "" {
				configured = b.manager.DefaultName()
			}
			if b.emptyAlphabet[configured] {
				return b.difference(reasonEmptyAlphabet, "PHP throws for an empty alphabet; Go selects DefaultAlphabet")
			}
			return b.difference(reasonNone, "PHP throws, Go has the connection")
		}
		if name == "0" {
			// PHP reads "0" as the default connection; Go has a connection of that name.
			b.register(s, c)
			return b.difference(reasonFalsyName, `PHP answers the default connection for "0"; Go the connection named "0"`)
		}
		return b.handleResult(s, c, nil)
	}
	// getConnectionConfig($name): the connection's config array, with its name added.
	if err != nil {
		return b.connectionRefused(s, name, err)
	}
	var want map[string]any
	decodeJSON(b.t, s.PHP.OK, &want)
	if want["name"] != name && !(name == "" && want["name"] == b.manager.DefaultName()) {
		return b.difference(reasonNone, fmt.Sprintf("PHP names the connection %v", want["name"]))
	}
	delete(want, "name")
	return b.compareConfig(c, want)
}

// compareConfig compares a connection's settings with PHP's config array. PHP's array holds what
// the application wrote; the keys it lacks take the defaults.
func (b *bridge) compareConfig(c *hashids.Codec, want map[string]any) outcome {
	if len(want) == 0 {
		return outcome{uncompared: true} // nothing to compare
	}
	got := c.Config()
	for _, key := range []string{"salt", "length", "alphabet"} {
		value, present := want[key]
		if !present {
			continue
		}
		var mine any
		switch key {
		case "salt":
			mine = got.Salt
		case "length":
			number, ok := value.(jsonNumber)
			if !ok {
				return outcome{kind: unmatched, detail: "a length Go's Config can't hold"}
			}
			n, err := whole(number)
			if err != nil {
				return outcome{kind: unmatched, detail: "a length Go's Config can't hold"}
			}
			mine, value = got.MinLength, n
		case "alphabet":
			alphabet, ok := value.(string)
			if !ok {
				return outcome{kind: unmatched, detail: "an alphabet Go's Config can't hold"}
			}
			mine, value = uniqueRunes(got.Alphabet), uniqueRunes(alphabet)
		}
		if value != mine {
			return b.difference(reasonNone, fmt.Sprintf("%s is %v in Go, %v in PHP", key, mine, value))
		}
	}
	return outcome{}
}

// uniqueRunes drops a repeated character after its first use, as PHP does.
func uniqueRunes(s string) string {
	seen := map[rune]bool{}
	var b strings.Builder
	for _, r := range s {
		if !seen[r] {
			seen[r] = true
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (b *bridge) managerConnections(s fixtureStep) outcome {
	var want []string
	decodeJSON(b.t, s.PHP.OK, &want)
	got := b.manager.Names()
	if !slices.Equal(slices.Sorted(slices.Values(want)), got) {
		// PHP lists the connections built so far; Go builds every connection at startup.
		return b.difference(reasonConnections, fmt.Sprintf("Go lists %v, PHP %v", got, want))
	}
	return outcome{}
}

// setDefaultConnection($name) writes the config; Go returns another manager.
func (b *bridge) managerDefaultSet(s fixtureStep) outcome {
	name := s.Args[0].(string)
	other, err := b.manager.WithDefault(name)
	if err != nil {
		// PHP writes any name; the error comes when the connection is used.
		return b.difference(reasonDefaultSet, "Go refuses a default connection that isn't configured: "+err.Error())
	}
	b.manager = other
	b.handles["h1"] = other
	// The steps after this one use the other manager, as PHP's use the changed one.
	return b.difference(reasonDefaultSet, "PHP changes the manager's default in place; WithDefault returns another manager")
}

func (b *bridge) configGet(s fixtureStep) outcome {
	key := ""
	if len(s.Args) > 0 && s.Args[0] != nil {
		key = s.Args[0].(string)
	}
	if s.PHP.Throws != nil {
		return b.refused(s, errInvalid)
	}
	var want any
	decodeJSON(b.t, s.PHP.OK, &want)
	if key == "" || key == "hashids" || key == "hashids.connections" {
		connections, ok := want.(map[string]any)
		if key != "hashids.connections" {
			var wholeConfig map[string]any
			if wholeConfig, ok = want.(map[string]any); ok {
				if def, ok := wholeConfig["default"].(string); ok && def != b.manager.DefaultName() {
					return b.difference(reasonNone, fmt.Sprintf("the default is %q in Go, %q in PHP", b.manager.DefaultName(), def))
				}
				connections, ok = wholeConfig["connections"].(map[string]any)
			}
		}
		if !ok {
			return unsupported("config_get of " + key)
		}
		// PHP ships an `alternative` connection; the port doesn't, which its own cases show.
		delete(connections, "alternative")
		for name, raw := range connections {
			if b.invalid[name] {
				return unsupported("config_get of a connection with a value Go's Config can't hold")
			}
			c, err := b.connection(name)
			if err != nil {
				return b.connectionRefused(s, name, err)
			}
			if out := b.compareConfig(c, raw.(map[string]any)); out.kind != equal {
				return out
			}
		}
		names := slices.DeleteFunc(b.manager.Names(), func(name string) bool { return name == "alternative" })
		if len(connections) != len(names) {
			return b.difference(reasonNone, fmt.Sprintf("Go has the connections %v", names))
		}
		return outcome{}
	}
	name, ok := strings.CutPrefix(key, "hashids.connections.")
	if !ok {
		if key == "hashids.default" {
			var want string
			decodeJSON(b.t, s.PHP.OK, &want)
			if want != b.manager.DefaultName() {
				return b.difference(reasonNone, fmt.Sprintf("the default is %q in Go, %q in PHP", b.manager.DefaultName(), want))
			}
			return outcome{}
		}
		return unsupported("config_get of " + key)
	}
	if b.invalid[name] {
		return unsupported("config_get of a connection with a value Go's Config can't hold")
	}
	c, err := b.connection(name)
	if err != nil {
		return b.connectionRefused(s, name, err)
	}
	return b.compareConfig(c, want.(map[string]any))
}

// codec is the instance a step works on: the handle it names, or the default connection.
func (b *bridge) codec(s fixtureStep) (*hashids.Codec, error) {
	if len(s.Target) == 0 {
		return b.connection("")
	}
	var ref any
	decodeJSON(b.t, s.Target, &ref)
	value, ok := b.argument(ref)
	if !ok {
		return nil, errInvalid
	}
	if c, ok := b.handles[value.(string)].(*hashids.Codec); ok {
		return c, nil
	}
	return nil, errInvalid
}

// argument reads an argument: a value, a handle, or the result of an earlier step.
func (b *bridge) argument(value any) (any, bool) {
	ref, ok := value.(map[string]any)
	if !ok {
		return value, true
	}
	if handle, ok := ref["handle"].(string); ok {
		return handle, true
	}
	if step, ok := ref["$step"].(jsonNumber); ok {
		if i, err := whole(step); err == nil && i < len(b.results) && b.results[i] != nil {
			return b.results[i], true
		}
		return nil, false
	}
	return value, true
}

// argumentText reads a string argument, also one that refers to an earlier step's hash.
func (b *bridge) argumentText(value any) (string, bool) {
	v, ok := b.argument(value)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func (b *bridge) encode(s fixtureStep) outcome {
	c, err := b.codec(s)
	if err != nil {
		return unsupported("encode without an instance")
	}
	values, kind := numbers(s.Args)
	if kind != "" {
		return outcome{kind: unmatched, detail: "encode of " + kind + " input"}
	}
	return b.compareString(s, c.Config().MaxBytes, func() (string, error) { return c.EncodeBig(values...) })
}

func (b *bridge) decode(s fixtureStep) outcome {
	c, err := b.codec(s)
	hash, ok := b.argumentText(s.Args[0])
	if err != nil || !ok {
		return unsupported("decode without an instance")
	}
	return b.compareNumbers(s, hash, c.Config().MaxBytes, func() ([]*big.Int, error) { return c.DecodeBig(hash) })
}

// call covers manager_call, the manager's forwarded methods, and facade_call, the package's
// functions. Both answer with the default connection.
func (b *bridge) call(s fixtureStep) outcome {
	facade := s.Call == "facade_call"
	method := s.Args[0].(string)
	args := s.Args[1:]
	switch method {
	case "connection":
		name := ""
		if len(args) > 0 && args[0] != nil {
			name = args[0].(string)
		}
		if facade {
			// The facade function is the one compared: PHP's InvalidArgumentException is its
			// ErrUnknownConnection.
			named, err := laravelhashids.Connection(b.ctx, name)
			if err != nil {
				return b.connectionRefused(s, name, err)
			}
			if c, err := b.connection(name); err != nil || !sameConnection(named, c) {
				return b.difference(reasonNone, "Connection doesn't answer the manager's connection")
			}
			return b.handleResult(s, named, nil)
		}
		c, err := b.connection(name)
		if err != nil {
			return b.connectionRefused(s, name, err)
		}
		return b.handleResult(s, c, nil)
	case "encode":
		values, kind := numbers(args)
		if kind != "" {
			return outcome{kind: unmatched, detail: "encode of " + kind + " input"}
		}
		c, err := b.connection("")
		if err != nil {
			return b.refused(s, err)
		}
		return b.compareString(s, c.Config().MaxBytes, func() (string, error) {
			// PHP has one encode for any size. The Go method compared is the narrowest that holds
			// every number: the Manager's, or the facade function, or the manager the facade
			// hands out with From beyond uint64.
			switch width(values) {
			case widthInt64:
				ints, _ := toInt64s(values)
				if facade {
					return laravelhashids.Encode(b.ctx, ints...)
				}
				return b.manager.Encode(ints...)
			case widthUint64:
				uints := toUint64s(values)
				if facade {
					return laravelhashids.EncodeUint64(b.ctx, uints...)
				}
				return b.manager.EncodeUint64(uints...)
			default:
				m := b.manager
				if facade {
					m = laravelhashids.From(b.ctx)
				}
				return m.EncodeBig(values...)
			}
		})
	case "decode":
		hash, ok := b.argumentText(args[0])
		if !ok {
			return unsupported("decode")
		}
		c, err := b.connection("")
		if err != nil {
			return b.refused(s, err)
		}
		// The width follows PHP's answer: the method that can hold it is the one compared.
		want := b.phpAnswer(s)
		return b.compareNumbers(s, hash, c.Config().MaxBytes, func() ([]*big.Int, error) {
			switch width(want) {
			case widthInt64:
				if facade {
					ints, err := laravelhashids.Decode(b.ctx, hash)
					return toBig(ints), err
				}
				ints, err := b.manager.Decode(hash)
				return toBig(ints), err
			case widthUint64:
				if facade {
					uints, err := laravelhashids.DecodeUint64(b.ctx, hash)
					return bigFromUint64(uints), err
				}
				uints, err := b.manager.DecodeUint64(hash)
				return bigFromUint64(uints), err
			default:
				m := b.manager
				if facade {
					m = laravelhashids.From(b.ctx)
				}
				return m.DecodeBig(hash)
			}
		})
	case "encodeHex":
		c, err := b.connection("")
		if err != nil {
			return b.refused(s, err)
		}
		return b.compareString(s, c.Config().MaxBytes, func() (string, error) {
			if facade {
				return laravelhashids.EncodeHex(b.ctx, args[0].(string))
			}
			return b.manager.EncodeHex(args[0].(string))
		})
	case "decodeHex":
		hash, ok := b.argumentText(args[0])
		if !ok {
			return unsupported("decodeHex")
		}
		c, err := b.connection("")
		if err != nil {
			return b.refused(s, err)
		}
		return b.compareHex(s, hash, c.Config().MaxBytes, func() (string, error) {
			if facade {
				return laravelhashids.DecodeHex(b.ctx, hash)
			}
			return b.manager.DecodeHex(hash)
		}, func(hex string) (string, error) {
			if facade {
				return laravelhashids.EncodeHex(b.ctx, hex)
			}
			return b.manager.EncodeHex(hex)
		})
	}
	if s.PHP.Throws != nil {
		return outcome{uncompared: true} // Go's Manager has no such method either: the call doesn't compile.
	}
	return unsupported("a call of " + method)
}

// width is the narrowest Go type that holds every number: int64, uint64, or none.
const (
	widthInt64 = iota
	widthUint64
	widthBig
)

// width is the narrowest Go type that holds every number: int64, uint64, or none. A negative
// number needs the signed type, so a list that mixes one with a number above math.MaxInt64 has
// no narrow type.
func width(values []*big.Int) int {
	w, negative := widthInt64, false
	for _, n := range values {
		negative = negative || n.Sign() < 0
		if n.Sign() >= 0 && !n.IsInt64() {
			w = widthUint64
		}
		if n.Sign() < 0 && !n.IsInt64() || n.Sign() >= 0 && !n.IsUint64() {
			return widthBig
		}
	}
	if negative && w == widthUint64 {
		return widthBig
	}
	return w
}

// phpAnswer is what PHP's decode returned as numbers: none when it threw.
func (b *bridge) phpAnswer(s fixtureStep) []*big.Int {
	if s.PHP.Throws != nil {
		return nil
	}
	return phpNumbers(b.t, s.PHP.OK)
}

func toUint64s(values []*big.Int) []uint64 {
	uints := make([]uint64, len(values))
	for i, v := range values {
		uints[i] = v.Uint64()
	}
	return uints
}

func bigFromUint64(uints []uint64) []*big.Int {
	values := make([]*big.Int, len(uints))
	for i, n := range uints {
		values[i] = new(big.Int).SetUint64(n)
	}
	return values
}

// sameConnection reports whether two handles work as the same connection. A Manager hands out
// a copy of its connection, so two handles of one connection are not one pointer.
func sameConnection(a, b *hashids.Codec) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a == b || a.Config() == b.Config()
}

// compareString compares a hash with PHP's. PHP's "" for input it can't encode is Go's error.
func (b *bridge) compareString(s fixtureStep, maxBytes int, call func() (string, error)) outcome {
	got, err := call()
	if s.PHP.Throws != nil {
		if err != nil {
			return outcome{}
		}
		return b.difference(reasonNone, "PHP throws, Go answers "+got)
	}
	want := phpString(b.t, s.PHP)
	if errors.Is(err, hashids.ErrTooLong) && len(want) <= maxBytes {
		b.t.Fatalf("ErrTooLong at %d bytes within the %d-byte limit", len(want), maxBytes)
	}
	switch {
	case errors.Is(err, hashids.ErrTooLong) && len(want) > maxBytes:
		return b.difference(reasonMaxBytes, "PHP has no hash byte limit; Go uses Config.MaxBytes")
	case err != nil && want == "":
		return outcome{}
	case err != nil:
		return b.difference(reasonNone, "PHP gives a hash, Go refuses the input: "+err.Error())
	case got != want:
		return b.difference(reasonNone, fmt.Sprintf("Go gives %q, PHP %q", got, want))
	}
	return outcome{value: got}
}

// compareNumbers compares decoded numbers with PHP's array.
func (b *bridge) compareNumbers(s fixtureStep, hash string, maxBytes int, call func() ([]*big.Int, error)) outcome {
	got, err := call()
	if errors.Is(err, hashids.ErrTooLong) && len(hash) <= maxBytes {
		b.t.Fatalf("ErrTooLong at %d bytes within the %d-byte limit", len(hash), maxBytes)
	}
	if s.PHP.Throws != nil {
		if err != nil {
			return outcome{}
		}
		return b.difference(reasonNone, "PHP throws, Go answers")
	}
	want := phpNumbers(b.t, s.PHP.OK)
	switch {
	case errors.Is(err, hashids.ErrTooLong) && len(hash) > maxBytes:
		return b.difference(reasonMaxBytes, "PHP has no hash byte limit; Go uses Config.MaxBytes")
	case err != nil && len(want) == 0:
		return outcome{} // PHP's empty array is Go's typed error.
	case err != nil && strings.Trim(hash, trimCharacters) != hash:
		return b.difference(reasonTrim, "PHP trims the hash and decodes it; Go rejects it")
	case err != nil:
		return b.difference(reasonNone, "PHP decodes a hash Go rejects: "+err.Error())
	case !sameNumbers(got, want):
		return b.difference(reasonNone, fmt.Sprintf("Go decodes %v, PHP %v", got, want))
	}
	return outcome{value: got}
}

// compareHex compares decodeHex's answer. PHP drops each number's first hex digit without
// checking it was the marker encodeHex wrote, so its answer for another hash proves nothing:
// only when EncodeHex gives the hash for that answer did Go have to decode it.
func (b *bridge) compareHex(s fixtureStep, hash string, maxBytes int, call func() (string, error), encode func(string) (string, error)) outcome {
	got, err := call()
	if errors.Is(err, hashids.ErrTooLong) && len(hash) <= maxBytes {
		b.t.Fatalf("ErrTooLong at %d bytes within the %d-byte limit", len(hash), maxBytes)
	}
	if s.PHP.Throws != nil {
		if err != nil {
			return outcome{}
		}
		return b.difference(reasonNone, "PHP throws, Go answers "+got)
	}
	want := phpString(b.t, s.PHP)
	switch {
	case errors.Is(err, hashids.ErrTooLong) && len(hash) > maxBytes:
		return b.difference(reasonMaxBytes, "PHP has no hash byte limit; Go uses Config.MaxBytes")
	case err == nil && got == want:
		return outcome{value: got}
	case err == nil:
		return b.difference(reasonNone, fmt.Sprintf("Go gives %q, PHP %q", got, want))
	case want == "":
		return outcome{} // PHP's empty answer is Go's typed error.
	case strings.Trim(hash, trimCharacters) != hash:
		return b.difference(reasonTrim, "PHP trims the hash and decodes it; Go rejects it")
	}
	if again, hexErr := encode(want); hexErr == nil && again == hash {
		return b.difference(reasonNone, fmt.Sprintf("Go rejects %q, which is EncodeHex(%q): %v", hash, want, err))
	}
	return b.difference(reasonHexMarker, fmt.Sprintf("PHP reads %q from a hash EncodeHex doesn't give", want))
}

// providerResolve covers the container bindings: `hashids` is the manager, and
// `hashids.connection` the default connection. The factory has no Go binding, and neither have
// the class names PHP resolves through aliases: Go has the one function From for the manager and
// the one function Connection for the default connection.
func (b *bridge) providerResolve(s fixtureStep) outcome {
	switch name := s.Args[0].(string); name {
	case "hashids", `Vinkla\Hashids\HashidsManager`:
		// Each resolution takes its own copy, as From gives one: a later `same` step then
		// compares two copies, not one pointer the runner handed out twice. The copy shares the
		// installed connections, which a manager rebuilt from the settings would not.
		facade := laravelhashids.From(b.ctx)
		if !reflect.DeepEqual(facade, b.manager) || !sharesCodecs(facade, b.manager) {
			return b.difference(reasonNone, "From doesn't answer the application's manager")
		}
		if name != "hashids" {
			return outcome{uncompared: true, reason: reasonManager, value: b.register(s, facade)}
		}
		return b.handleResult(s, facade, nil)
	case "hashids.factory", `Vinkla\Hashids\HashidsFactory`:
		// Go has no factory object: hashids.New is the factory. A token stands in so that the
		// steps after this one have a handle; the step itself compares nothing.
		return outcome{uncompared: true, reason: reasonRegister, value: b.register(s, theFactory{})}
	case "hashids.connection", `Hashids\Hashids`:
		// Through the manager the runner holds, because a setDefaultConnection step before this
		// one changed the default that PHP's binding follows.
		c, err := b.connection("")
		if err != nil {
			return b.refused(s, err)
		}
		if name != "hashids.connection" {
			return outcome{uncompared: true, reason: reasonConnection, value: b.register(s, c)}
		}
		return b.handleResult(s, c, nil)
	}
	return unsupported("provider_resolve of " + s.Args[0].(string))
}

// sharesCodecs reports whether two managers hold the same connections, as a copy of a manager
// does and a manager rebuilt from its settings doesn't.
func sharesCodecs(a, b *hashids.Manager) bool {
	codecs := func(m *hashids.Manager) uintptr {
		return reflect.ValueOf(m).Elem().FieldByName("codecs").Pointer()
	}
	return codecs(a) != 0 && codecs(a) == codecs(b)
}

// factoryMake is HashidsFactory::make, which New is.
func (b *bridge) factoryMake(s fixtureStep) outcome {
	var cfg hashids.Config
	refused := false
	if raw, ok := s.Args[0].(map[string]any); ok {
		for _, key := range []string{"salt", "length", "alphabet"} {
			value, present := raw[key]
			if !present {
				continue // a missing key takes its default
			}
			switch key {
			case "salt":
				cfg.Salt, refused = text(value)
			case "alphabet":
				cfg.Alphabet, refused = text(value)
			case "length":
				if n, ok := value.(jsonNumber); ok && !strings.ContainsAny(n.String(), ".eE") {
					cfg.MinLength, _ = whole(n)
				} else {
					refused = true // PHP throws a TypeError
				}
			}
		}
	}
	if refused {
		// Go's Config can't hold the value, so there is nothing to build.
		if s.PHP.Throws != nil {
			return outcome{uncompared: true}
		}
		return b.difference(reasonNone, "PHP builds a connection Go's Config can't describe")
	}
	c, err := hashids.New(cfg)
	if s.PHP.Throws != nil {
		if err == nil && cfg.Alphabet == "" {
			return b.difference(reasonEmptyAlphabet, "PHP throws for an empty alphabet; Go selects DefaultAlphabet")
		}
		if err != nil {
			return outcome{}
		}
		return b.difference(reasonNone, "PHP throws, Go builds the connection")
	}
	if err != nil {
		// PHP builds the connection, for example with a negative length that pads nothing.
		return b.difference(startCause(err), "PHP builds the connection, Go rejects it: "+err.Error())
	}
	return b.handleResult(s, c, nil)
}

// text reads a string setting. Any other type is one PHP throws a TypeError for.
func text(value any) (string, bool) {
	s, ok := value.(string)
	return s, !ok
}

// inspect compares the settings. The derived alphabet, separators and guards are compared in
// the hashids package, where the same settings are its own cases.
func (b *bridge) inspect(s fixtureStep) outcome {
	c, err := b.codec(s)
	if err != nil || s.PHP.Throws != nil {
		return unsupported("inspect without an instance")
	}
	var want struct {
		Salt          string `json:"salt"`
		MinHashLength *int   `json:"min_hash_length"`
	}
	decodeJSON(b.t, s.PHP.OK, &want)
	got := c.Config()
	if want.Salt != got.Salt || want.MinHashLength == nil || *want.MinHashLength != got.MinLength {
		return b.difference(reasonNone, fmt.Sprintf("Go has the salt %q and the length %d; PHP %q and %v",
			got.Salt, got.MinLength, want.Salt, want.MinHashLength))
	}
	return outcome{}
}

// identity covers same, whether two results are one instance, and handle_class.
func (b *bridge) identity(s fixtureStep) outcome {
	instance := func(value any) (any, bool) {
		if raw, ok := value.(json.RawMessage); ok {
			decodeJSON(b.t, raw, &value) // a step's target
		}
		v, ok := b.argument(value)
		if !ok {
			return nil, false
		}
		name, ok := v.(string)
		if !ok {
			return nil, false
		}
		found, ok := b.handles[name]
		return found, ok
	}
	if s.Call == "same" {
		a, ok := instance(s.Args[0])
		if !ok {
			return unsupported("same")
		}
		other, ok := instance(s.Args[1])
		if !ok {
			return unsupported("same")
		}
		var want bool
		decodeJSON(b.t, s.PHP.OK, &want)
		same := a == other
		// A Manager hands out a copy of a connection: two handles of one connection are the same
		// connection, though not one pointer.
		if x, ok := a.(*hashids.Codec); ok {
			if y, ok := other.(*hashids.Codec); ok {
				same = sameConnection(x, y)
			}
		}
		if x, ok := a.(*hashids.Manager); ok {
			if y, ok := other.(*hashids.Manager); ok {
				// From gives a copy of the manager at each call: two are the same manager when
				// their connections and settings are.
				same = reflect.DeepEqual(x, y)
			}
		}
		if _, ok := a.(theFactory); ok {
			// The factory is a token in Go: whether two resolutions are one instance isn't Go's to answer.
			return outcome{uncompared: true, reason: reasonRegister}
		}
		if same != want {
			return b.difference(reasonNone, "Go's instances are the same where PHP's aren't, or the other way round")
		}
		return outcome{}
	}
	if s.Target == nil {
		// No target: PHP names the application's manager.
		if m, ok := b.handles["h1"].(*hashids.Manager); ok && phpClass(b.t, s) == `Vinkla\Hashids\HashidsManager` && reflect.DeepEqual(m, b.manager) {
			return outcome{}
		}
		return unsupported("handle_class without a target")
	}
	found, ok := instance(s.Target)
	if !ok {
		return unsupported("handle_class without a Go instance")
	}
	switch phpClass(b.t, s) {
	case `Hashids\Hashids`:
		if _, ok := found.(*hashids.Codec); ok {
			return outcome{}
		}
	case `Vinkla\Hashids\HashidsManager`:
		if m, ok := found.(*hashids.Manager); ok && reflect.DeepEqual(m, b.manager) {
			return outcome{}
		}
	case `Vinkla\Hashids\HashidsFactory`:
		if _, ok := found.(theFactory); ok {
			// A token stands in for the factory, so the class isn't compared.
			return outcome{uncompared: true, reason: reasonRegister}
		}
	}
	return unsupported("handle_class of " + phpClass(b.t, s))
}

func phpClass(t *testing.T, s fixtureStep) string {
	t.Helper()
	var class string
	if err := json.Unmarshal(s.PHP.OK, &class); err != nil {
		t.Fatalf("PHP's class is not a string: %s", s.PHP.OK)
	}
	return class
}

// numbers maps PHP's arguments to numbers. A lone array is PHP's encode([1, 2, 3]). The kind is
// "" when every argument is a number; otherwise why it isn't one.
func numbers(args []any) ([]*big.Int, string) {
	if len(args) == 1 {
		if list, ok := args[0].([]any); ok {
			args = list
		}
	}
	var values []*big.Int
	for _, arg := range args {
		var digits string
		switch x := arg.(type) {
		case jsonNumber:
			digits = x.String()
		case string:
			digits = x
		default:
			return nil, "untyped"
		}
		if strings.ContainsAny(digits, "+_.eE") {
			return nil, "untyped"
		}
		n, ok := new(big.Int).SetString(digits, 10)
		if !ok {
			return nil, "not-a-number"
		}
		values = append(values, n)
	}
	return values, ""
}

func toInt64s(values []*big.Int) ([]int64, bool) {
	ints := make([]int64, len(values))
	for i, v := range values {
		if !v.IsInt64() {
			return nil, false
		}
		ints[i] = v.Int64()
	}
	return ints, true
}

func toBig(ints []int64) []*big.Int {
	values := make([]*big.Int, len(ints))
	for i, n := range ints {
		values[i] = big.NewInt(n)
	}
	return values
}

func phpString(t *testing.T, result phpResult) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(result.OK, &s); err != nil {
		t.Fatalf("PHP's result is not a string: %s", result.OK)
	}
	return s
}

func phpNumbers(t *testing.T, raw json.RawMessage) []*big.Int {
	t.Helper()
	var value any
	decodeJSON(t, raw, &value)
	items, ok := value.([]any)
	if !ok {
		items = []any{value}
	}
	values := make([]*big.Int, len(items))
	for i, item := range items {
		digits, ok := item.(string)
		if !ok {
			digits = item.(jsonNumber).String()
		}
		values[i], _ = new(big.Int).SetString(digits, 10)
	}
	return values
}

func sameNumbers(got, want []*big.Int) bool {
	return slices.EqualFunc(got, want, func(a, b *big.Int) bool { return a.Cmp(b) == 0 })
}
