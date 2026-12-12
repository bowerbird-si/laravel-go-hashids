package hashids

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
)

// text reads a string argument: JSON text, or a byte string that isn't UTF-8 (bytes_hex).
func text(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	case map[string]any:
		if encoded, ok := v["bytes_hex"].(string); ok {
			raw, err := hex.DecodeString(encoded)
			return string(raw), err
		}
	}
	return "", fmt.Errorf("not a string: %v", value)
}

// whole reads an integer argument.
func whole(value any) (int, error) {
	n, ok := value.(json.Number)
	if !ok {
		return 0, fmt.Errorf("not a whole number: %v", value)
	}
	var i int
	_, err := fmt.Sscan(n.String(), &i)
	return i, err
}

// phpString reads PHP's string result.
func phpString(t *testing.T, result phpResult) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(result.OK, &s); err != nil {
		t.Fatalf("PHP's result is not a string: %s", result.OK)
	}
	return s
}

// phpNumbers reads PHP's number, or its array of integers and of digit strings above PHP_INT_MAX.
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
			digits = item.(json.Number).String()
		}
		values[i], _ = new(big.Int).SetString(digits, 10)
	}
	return values
}

func sameNumbers(got, want []*big.Int) bool {
	return slices.EqualFunc(got, want, func(a, b *big.Int) bool { return a.Cmp(b) == 0 })
}

// compareString compares Go's hash with PHP's. PHP's "" for input it can't encode is Go's error.
func (r *run) compareString(s fixtureStep, got string, err error, maxBytes int) outcome {
	if s.PHP.Throws != nil {
		if err != nil {
			return outcome{}
		}
		return r.difference("PHP throws, Go answers " + got)
	}
	want := phpString(r.t, s.PHP)
	if errors.Is(err, ErrTooLong) && len(want) <= maxBytes {
		r.t.Fatalf("ErrTooLong at %d bytes within the %d-byte limit", len(want), maxBytes)
	}
	switch {
	case want == "" && err != nil:
		return outcome{} // PHP's empty answer is Go's typed error.
	case errors.Is(err, ErrTooLong) && len(want) > maxBytes:
		return outcome{kind: different, reason: reasonMaxBytes, detail: "PHP puts no limit on a hash's length; Go's is Config.MaxBytes"}
	case err != nil:
		return r.difference("PHP gives a hash, Go rejects the input: " + err.Error())
	case got != want:
		return r.difference(fmt.Sprintf("Go gives %q, PHP %q", got, want))
	}
	return outcome{value: got}
}

// difference reports a step that doesn't match PHP. The reason is the case's own ability when
// differences.json lists it, and otherwise none: such a step fails the case.
func (r *run) difference(detail string) outcome {
	return outcome{kind: different, reason: reasonConfig, detail: detail}
}

func (r *run) encode(s fixtureStep) outcome {
	c := r.target(s)
	if c == nil {
		return unsupportedStep("encode")
	}
	values, kind := r.numbers(s.Args)
	switch kind {
	case "untyped", "keyed":
		// A float, a boolean or an array with keys has no Go argument to compare with.
		return outcome{kind: unsupported, detail: "encode of " + kind + " input"}
	case "not-a-number":
		// PHP gives "" for what Go's typed arguments can't hold. No Go call was made, so the
		// step says nothing about parity: a case needs another step that compares something.
		if s.PHP.Throws == nil && phpString(r.t, s.PHP) == "" {
			return outcome{uncompared: true}
		}
	}
	got, err := c.EncodeBig(values...)
	out := r.compareString(s, got, err, c.Config().MaxBytes)
	if out.kind == different && leadingZero(s.Args) {
		// Go reads a digit string as a decimal. With GMP, PHP reads a leading zero as an octal
		// number and rejects "08": differences.json lists that under hashids.encode.numeric-string.
		return outcome{kind: different, reason: "hashids.encode.numeric-string", detail: out.detail}
	}
	return out
}

// leadingZero reports whether an argument is a digit string that starts with a zero.
func leadingZero(args []any) bool {
	for _, arg := range args {
		switch v := arg.(type) {
		case string:
			if len(v) > 1 && v[0] == '0' {
				return true
			}
		case []any:
			if leadingZero(v) {
				return true
			}
		}
	}
	return false
}

// numbers maps PHP's arguments to numbers. A lone array is PHP's encode([1, 2, 3]). The kind is
// "" when every argument is a number; otherwise why it isn't one.
func (r *run) numbers(args []any) ([]*big.Int, string) {
	if len(args) == 1 {
		if list, ok := args[0].([]any); ok {
			args = list
		}
	}
	var values []*big.Int
	for _, arg := range args {
		switch x := arg.(type) {
		case json.Number:
			if strings.ContainsAny(x.String(), ".eE") {
				return nil, "untyped"
			}
			n, _ := new(big.Int).SetString(x.String(), 10)
			values = append(values, n)
		case string:
			n, ok := new(big.Int).SetString(x, 10)
			if !ok || strings.ContainsAny(x, "+_") {
				return nil, "not-a-number"
			}
			values = append(values, n)
		case bool:
			return nil, "untyped"
		case map[string]any:
			if _, ok := x["php_float"]; ok {
				return nil, "untyped"
			}
			return nil, "keyed" // encode([5 => 1, 2 => 2]) uses the keys as positions
		default:
			return nil, "not-a-number" // null, or an array among the arguments
		}
	}
	return values, ""
}

// refName reads a handle name: a step's result where it returned an instance.
func refName(value any) (string, bool) {
	name, ok := value.(string)
	return name, ok
}

// argument reads an argument: a value, a handle, or the result of an earlier step.
func (r *run) argument(value any) (any, bool) {
	ref, ok := value.(map[string]any)
	if !ok {
		return value, true
	}
	if handle, ok := ref["handle"].(string); ok {
		return handle, true
	}
	step, ok := ref["$step"].(json.Number)
	if !ok {
		return value, true // a value such as {"bytes_hex": "…"}
	}
	var i int
	_, _ = fmt.Sscan(step.String(), &i)
	if i < len(r.results) && r.results[i] != nil {
		return r.results[i], true
	}
	return nil, false
}

// argumentText reads a string argument that may refer to an earlier step's hash.
func (r *run) argumentText(value any) (string, bool) {
	v, ok := r.argument(value)
	if !ok {
		return "", false
	}
	s, err := text(v)
	return s, err == nil
}

func (r *run) decode(s fixtureStep) outcome {
	c := r.target(s)
	hash, ok := r.argumentText(s.Args[0])
	if c == nil || !ok {
		return unsupportedStep("decode")
	}
	got, err := c.DecodeBig(hash)
	if errors.Is(err, ErrTooLong) && len(hash) <= c.Config().MaxBytes {
		r.t.Fatalf("ErrTooLong at %d bytes within the %d-byte limit", len(hash), c.Config().MaxBytes)
	}
	if s.PHP.Throws != nil {
		if err != nil {
			return outcome{}
		}
		return r.difference("PHP throws, Go answers")
	}
	want := phpNumbers(r.t, s.PHP.OK)
	trimmed := strings.Trim(hash, trimCharacters) != hash
	switch {
	case err != nil && len(want) == 0:
		return outcome{} // PHP's empty array is Go's typed error.
	case err != nil && trimmed:
		return outcome{kind: different, reason: reasonTrim, detail: "PHP trims the hash and decodes it; Go rejects it"}
	case errors.Is(err, ErrTooLong) && len(hash) > c.Config().MaxBytes:
		return outcome{kind: different, reason: reasonMaxBytes, detail: "PHP reads a hash of any length; Go's limit is Config.MaxBytes"}
	case err != nil:
		return r.difference("PHP decodes a hash Go rejects: " + err.Error())
	case len(want) == 0:
		return r.difference(fmt.Sprintf("Go decodes %v, PHP nothing", got))
	case !sameNumbers(got, want):
		return r.difference(fmt.Sprintf("Go decodes %v, PHP %v", got, want))
	}
	return outcome{value: got}
}

func (r *run) encodeHex(s fixtureStep) outcome {
	c := r.target(s)
	in, ok := r.argumentText(s.Args[0])
	if c == nil || !ok {
		return unsupportedStep("encode_hex")
	}
	got, err := c.EncodeHex(in)
	return r.compareString(s, got, err, c.Config().MaxBytes)
}

func (r *run) decodeHex(s fixtureStep) outcome {
	c := r.target(s)
	hash, ok := r.argumentText(s.Args[0])
	if c == nil || !ok {
		return unsupportedStep("decode_hex")
	}
	got, err := c.DecodeHex(hash)
	if errors.Is(err, ErrTooLong) && len(hash) <= c.Config().MaxBytes {
		r.t.Fatalf("ErrTooLong at %d bytes within the %d-byte limit", len(hash), c.Config().MaxBytes)
	}
	if s.PHP.Throws != nil {
		if err != nil {
			return outcome{} // PHP throws, Go rejects the hash.
		}
		return r.difference("PHP throws, Go answers " + got)
	}
	want := phpString(r.t, s.PHP)
	switch {
	case errors.Is(err, ErrTooLong) && len(hash) > c.Config().MaxBytes:
		return outcome{kind: different, reason: reasonMaxBytes, detail: "PHP reads a hash of any length; Go uses Config.MaxBytes"}
	case err == nil && got == want:
		return outcome{value: got}
	case err == nil:
		return r.difference(fmt.Sprintf("Go gives %q, PHP %q", got, want))
	case want == "":
		return outcome{} // PHP's empty answer is Go's typed error.
	case strings.Trim(hash, trimCharacters) != hash:
		return outcome{kind: different, reason: reasonTrim, detail: "PHP trims the hash and decodes it; Go rejects it"}
	default:
		if again, hexErr := c.EncodeHex(want); hexErr == nil && again == hash {
			// The hash is what EncodeHex gives for PHP's answer, so Go had to decode it.
			return r.difference(fmt.Sprintf("Go rejects %q, which is EncodeHex(%q): %v", hash, want, err))
		}
		// PHP drops each number's first hex digit without checking it was the marker.
		return outcome{kind: different, reason: reasonHexMarker, detail: fmt.Sprintf("PHP reads %q from a hash EncodeHex doesn't give; Go rejects it", want)}
	}
}

func (r *run) shuffleStep(s fixtureStep) outcome {
	alphabet, err := text(s.Args[0])
	if err != nil {
		return unsupportedStep("shuffle")
	}
	salt, err := text(s.Args[1])
	if err != nil {
		return unsupportedStep("shuffle")
	}
	if s.PHP.Throws != nil {
		// PHP's splitter can't split a salt at a line feed; Go has no splitter to fail.
		return outcome{kind: different, reason: reasonLineFeed, detail: "PHP throws, Go shuffles"}
	}
	got := string(shuffled([]rune(alphabet), []rune(salt)))
	if want := phpString(r.t, s.PHP); got != want {
		return r.difference(fmt.Sprintf("shuffle: Go gives %q, PHP %q", got, want))
	}
	return outcome{value: got}
}

func (r *run) hashStep(s fixtureStep) outcome {
	values, kind := r.numbers(s.Args[:1])
	alphabet, err := text(s.Args[1])
	if kind != "" || err != nil {
		return unsupportedStep("hash")
	}
	letters := []rune(alphabet)
	digits := bigDigits(values[0], big.NewInt(int64(len(letters))), nil)
	var b strings.Builder
	for i := len(digits) - 1; i >= 0; i-- {
		b.WriteRune(letters[digits[i]])
	}
	if got, want := b.String(), phpString(r.t, s.PHP); got != want {
		return r.difference(fmt.Sprintf("hash: Go gives %q, PHP %q", got, want))
	}
	return outcome{value: b.String()}
}

func (r *run) unhashStep(s fixtureStep) outcome {
	input, err := text(s.Args[0])
	if err != nil {
		return unsupportedStep("unhash")
	}
	alphabet, err := text(s.Args[1])
	if err != nil {
		return unsupportedStep("unhash")
	}
	letters := []rune(alphabet)
	// A character the alphabet doesn't know counts as its first: PHP's false is 0.
	position := func(d rune) int { return max(slices.Index(letters, d), 0) }
	got := spellValue([]rune(input), big.NewInt(int64(len(letters))), position)
	want := phpNumbers(r.t, s.PHP.OK)
	if len(want) != 1 || got.Cmp(want[0]) != 0 {
		return r.difference(fmt.Sprintf("unhash: Go gives %s, PHP %v", got, want))
	}
	return outcome{value: got}
}

// identity covers same, whether two results are one instance, and handle_class.
func (r *run) identity(s fixtureStep) outcome {
	handle := func(value any) (string, bool) {
		v, ok := r.argument(value)
		if !ok {
			return "", false
		}
		name, ok := refName(v)
		return name, ok && r.codecs[name] != nil
	}
	if s.Call == "same" {
		a, ok := handle(s.Args[0])
		if !ok {
			return unsupportedStep("same")
		}
		b, ok := handle(s.Args[1])
		if !ok {
			return unsupportedStep("same")
		}
		var want bool
		decodeJSON(r.t, s.PHP.OK, &want)
		if (a == b) != want {
			return r.difference("Go's instances are the same where PHP's aren't, or the other way round")
		}
		return outcome{}
	}
	var want string
	decodeJSON(r.t, s.PHP.OK, &want)
	if r.target(s) == nil || want != `Hashids\Hashids` {
		return unsupportedStep("handle_class of " + want)
	}
	return outcome{}
}
