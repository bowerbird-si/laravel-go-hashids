package hashids

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"strings"
	"testing"
)

func TestNewRejectsInvalidConfig(t *testing.T) {
	// More than MaxAlphabetLength unique characters.
	var long strings.Builder
	for r := rune(0x21); r < 0x7f; r++ {
		long.WriteRune(r)
	}
	for r := rune(0x100); r < rune(0x100+MaxAlphabetLength); r++ {
		long.WriteRune(r)
	}
	tests := []struct {
		name   string
		config Config
		want   error
	}{
		{"short alphabet", Config{Alphabet: "1234567890"}, nil},
		{"short multibyte alphabet", Config{Alphabet: "áàãăâeéèêiíìĩoó"}, nil},
		{"long alphabet", Config{Alphabet: long.String()}, nil},
		{"space in alphabet", Config{Alphabet: "a cdefghijklmnopq"}, nil},
		{"tab in alphabet", Config{Alphabet: "a\tcdefghijklmnopq"}, nil},
		{"control in alphabet", Config{Alphabet: "a\x00cdefghijklmnopq"}, nil},
		{"invalid UTF-8 alphabet", Config{Alphabet: "abcdefghijklmnop\xff"}, nil},
		{"invalid UTF-8 salt", Config{Salt: "salt with \xff"}, nil},
		{"line feed in salt", Config{Salt: "a\nb"}, nil},
		{"negative MinLength", Config{MinLength: -1}, nil},
		{"large MinLength", Config{MinLength: MaxMinLength + 1}, nil},
		{"negative MaxBytes", Config{MaxBytes: -1}, nil},
		{"large MaxBytes", Config{MaxBytes: MaxMaxBytes + 1}, nil},
		{"MaxBytes below MinLength", Config{MinLength: 10, MaxBytes: 9}, nil},
		{"MaxBytes below a padded hash", Config{MinLength: 100, MaxBytes: 100, Alphabet: "😀😁😂🤣😃😄😅😆😉😊😋😎😍😘🥰😗"}, nil},
	}
	for _, tt := range tests {
		c, err := New(tt.config)
		if !errors.Is(err, ErrInvalidOption) || c != nil {
			t.Errorf("%s: New() = %v, %v; want ErrInvalidOption", tt.name, c, err)
		}
		if err != nil && strings.Contains(err.Error(), "salt with") {
			t.Errorf("%s: the error names the salt: %v", tt.name, err)
		}
	}

	// PHP throws for a short alphabet and for a space; it accepts the others and misbehaves.
	for _, config := range []Config{{Alphabet: "1234567890"}, {Alphabet: "a cdefghijklmnopq"}} {
		if _, err := New(config); !errors.Is(err, ErrInvalidOption) {
			t.Errorf("New(%v): %v", config, err)
		}
	}
}

func TestNewNormalizesConfig(t *testing.T) {
	// PHP ignores a repeated character after its first use.
	c, err := New(Config{Alphabet: "abcdefghijklmnopabcdefghijklmnop"})
	if err != nil {
		t.Fatal(err)
	}
	want, err := New(Config{Alphabet: "abcdefghijklmnop"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := c.Encode(1, 2, 3)
	if got != "ljflhe" {
		t.Errorf("Encode with a repeated alphabet = %q", got)
	}
	if other, _ := want.Encode(1, 2, 3); other != got {
		t.Errorf("the repeated alphabet changes the hash: %q against %q", other, got)
	}
	if got := c.Config(); got.Alphabet != "abcdefghijklmnop" || got.MaxBytes != DefaultMaxBytes {
		t.Errorf("Config() = %v", got)
	}
	if got := new(Codec).Config(); got != (Config{}) {
		t.Errorf("Config() on a value = %v", got)
	}
	defaults, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got := defaults.Config(); got.Alphabet != DefaultAlphabet || got.MaxBytes != DefaultMaxBytes || got.Salt != "" || got.MinLength != 0 {
		t.Errorf("Config() of the defaults = %v", got)
	}
	// A long salt costs nothing per number: only its first characters are read again.
	long, _ := New(Config{Salt: "abcdef" + strings.Repeat("z", 500)})
	if got := long.Config().Salt; got != "abcdef"+strings.Repeat("z", 500) {
		t.Errorf("Config() changed the salt")
	}
}

func TestNilAndZeroCodec(t *testing.T) {
	var nilCodec *Codec
	for name, c := range map[string]*Codec{"nil": nilCodec, "zero": {}} {
		// Every operation refuses; a nil or zero Codec never falls back to an unsalted default.
		checks := map[string]func() error{
			"Encode":       func() error { _, err := c.Encode(1); return err },
			"EncodeUint64": func() error { _, err := c.EncodeUint64(1); return err },
			"EncodeBig":    func() error { _, err := c.EncodeBig(bigOne()); return err },
			"EncodeHex":    func() error { _, err := c.EncodeHex("ff"); return err },
			"Decode":       func() error { _, err := c.Decode("jR"); return err },
			"DecodeUint64": func() error { _, err := c.DecodeUint64("jR"); return err },
			"DecodeBig":    func() error { _, err := c.DecodeBig("jR"); return err },
			"DecodeID":     func() error { _, err := c.DecodeID("jR"); return err },
			"DecodeHex":    func() error { _, err := c.DecodeHex("jR"); return err },
		}
		for op, check := range checks {
			if err := check(); !errors.Is(err, ErrInvalidOption) {
				t.Errorf("%s Codec: %s = %v; want ErrInvalidOption", name, op, err)
			}
		}
		if got := c.Config(); got != (Config{}) {
			t.Errorf("%s Codec: Config() = %v; want a zero Config", name, got)
		}
	}
	if got := fmt.Sprint(nilCodec); got != "<nil>" {
		t.Errorf("a nil Codec prints as %q", got)
	}
	if got := fmt.Sprintf("%v %+v %#v %d %s", new(Codec), *new(Codec), new(Codec), new(Codec), new(Codec)); !strings.HasPrefix(got, "hashids.Codec") {
		t.Errorf("a zero Codec prints as %q", got)
	}
}

func bigOne() *big.Int { return new(big.Int).SetInt64(1) }

func TestEncodeErrors(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Encode(); !errors.Is(err, ErrNoNumbers) {
		t.Errorf("Encode(): %v", err)
	}
	if _, err := c.EncodeUint64(); !errors.Is(err, ErrNoNumbers) {
		t.Errorf("EncodeUint64(): %v", err)
	}
	if _, err := c.EncodeBig(); !errors.Is(err, ErrNoNumbers) {
		t.Errorf("EncodeBig(): %v", err)
	}
	if _, err := c.Encode(1, -1); !errors.Is(err, ErrInvalidNumber) {
		t.Errorf("Encode(1, -1): %v", err)
	}
}

func TestMaxBytes(t *testing.T) {
	c, err := New(Config{MaxBytes: 12})
	if err != nil {
		t.Fatal(err)
	}
	// Five numbers take ten characters and a number near 2^60 takes twelve.
	for _, tt := range []struct {
		numbers []int64
		want    string
	}{
		{[]int64{1, 2, 3, 4, 5}, "ADf9h9i0sQ"},
		{[]int64{1000000000000000000}, "glgmDqLP1n06"},
	} {
		if got, err := c.Encode(tt.numbers...); err != nil || got != tt.want {
			t.Errorf("Encode(%v) = %q, %v; want %q", tt.numbers, got, err, tt.want)
		}
		if _, err := c.Decode(tt.want); err != nil {
			t.Errorf("Decode(%q): %v", tt.want, err)
		}
	}
	// Seven numbers take fourteen, which PHP encodes.
	if _, err := c.Encode(1, 2, 3, 4, 5, 6, 7); !errors.Is(err, ErrTooLong) || errors.Is(err, ErrInvalidHash) {
		t.Errorf("Encode of seven numbers: %v; want ErrTooLong", err)
	}
	_, err = c.Decode("R6frhPimsPtVuR")
	if !errors.Is(err, ErrInvalidHash) || !errors.Is(err, ErrTooLong) {
		t.Errorf("Decode of a hash beyond MaxBytes: %v", err)
	}
	if _, err := c.Decode(strings.Repeat("j", 1<<20)); !errors.Is(err, ErrTooLong) || !errors.Is(err, ErrInvalidHash) {
		t.Errorf("Decode of a very long hash: %v", err)
	}
	// A short invalid hash is invalid, not too long.
	_, err = c.Decode("ADf9h9i0s")
	if !errors.Is(err, ErrInvalidHash) || errors.Is(err, ErrTooLong) {
		t.Errorf("Decode of a short invalid hash: %v", err)
	}
	if _, err := c.EncodeHex(strings.Repeat("f", 73)); !errors.Is(err, ErrTooLong) {
		t.Errorf("EncodeHex beyond MaxBytes: %v", err)
	}
}

func TestDecodeID(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.DecodeID("jR"); err != nil || got != 1 {
		t.Fatalf(`DecodeID("jR") = %d, %v`, got, err)
	}
	for _, hash := range []string{"o2fXhV", "", "jR ", "xjR", "jr"} {
		if got, err := c.DecodeID(hash); !errors.Is(err, ErrInvalidHash) || got != 0 {
			t.Errorf("DecodeID(%q) = %d, %v; want ErrInvalidHash", hash, got, err)
		}
	}
}

func TestFormattingKeepsTheSaltOut(t *testing.T) {
	const salt = "a secret salt"
	config := Config{Salt: salt, MinLength: 8}
	c, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	managerConfig := DefaultManagerConfig()
	managerConfig.Connections["main"] = Config{Salt: salt}
	m, err := NewManager(managerConfig)
	if err != nil {
		t.Fatal(err)
	}
	// Values and pointers alike: the formatting methods have value receivers, so a copy of a
	// Codec or Manager can't print the salt either, whatever the verb.
	values := map[string]any{
		"Config": config, "*Config": &config, "Codec": *c, "*Codec": c,
		"ManagerConfig": managerConfig, "*ManagerConfig": &managerConfig, "Manager": *m, "*Manager": m,
	}
	for name, value := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%d", "%q", "%x", "%12v", "%.3v"} {
			if text := fmt.Sprintf(verb, value); strings.Contains(text, salt) {
				t.Errorf("%s with %q names the salt: %q", name, verb, text)
			}
		}
	}
	logged := []string{
		config.LogValue().String(), c.LogValue().String(), m.LogValue().String(), managerConfig.LogValue().String(),
		slog.Any("config", config).Value.Resolve().String(), slog.Any("codec", c).Value.Resolve().String(),
		slog.Any("manager", m).Value.Resolve().String(), slog.Any("codec copy", *c).Value.Resolve().String(),
		slog.Any("manager copy", *m).Value.Resolve().String(),
	}
	for _, text := range logged {
		if text == "" || strings.Contains(text, salt) {
			t.Errorf("logged %q", text)
		}
	}
	for _, pointer := range []any{(*Codec)(nil), (*Manager)(nil)} {
		if got := fmt.Sprintf("%v %+v %#v %d %s", pointer, pointer, pointer, pointer, pointer); !strings.HasPrefix(got, "<nil>") || strings.Contains(got, salt) {
			t.Errorf("a nil pointer prints as %q", got)
		}
	}
}

// JSON would carry the salt, so a Config is not marshalled, on its own or in a container. A
// Config can still be read from JSON.
func TestConfigIsNotMarshalled(t *testing.T) {
	const salt = "a secret salt"
	cfg := Config{Salt: salt, MinLength: 8}
	manager := ManagerConfig{Default: "main", Connections: map[string]Config{"main": cfg}}
	for name, value := range map[string]any{
		"Config": cfg, "*Config": &cfg,
		"map": map[string]Config{"main": cfg}, "slice": []Config{cfg},
		"ManagerConfig": manager, "*ManagerConfig": &manager,
	} {
		text, err := json.Marshal(value)
		if err == nil || strings.Contains(err.Error(), salt) {
			t.Errorf("%s marshals to %s with error %v; want a refusal without the salt", name, text, err)
		}
	}
	var read Config
	if err := json.Unmarshal([]byte(`{"Salt":"from a file","MinLength":3}`), &read); err != nil || read != (Config{Salt: "from a file", MinLength: 3}) {
		t.Errorf("Unmarshal = %v, %v; want the config it was given", read, err)
	}
}

// The two handlers of log/slog, as applications use them: whatever they are given, a value, a
// pointer, a nil pointer or a map of configs, the salt stays out of the line.
func TestLoggingThroughTheHandlers(t *testing.T) {
	const salt = "a secret salt"
	cfg := Config{Salt: salt}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	mc := DefaultManagerConfig()
	mc.Connections["main"] = cfg
	m, err := NewManager(mc)
	if err != nil {
		t.Fatal(err)
	}
	values := []struct {
		name  string
		value any
	}{
		{"Config", cfg}, {"*Config", &cfg}, {"Codec", *c}, {"*Codec", c}, {"nil *Codec", (*Codec)(nil)},
		{"Manager", *m}, {"*Manager", m}, {"nil *Manager", (*Manager)(nil)},
		{"ManagerConfig", mc}, {"*ManagerConfig", &mc},
		{"map of Config", map[string]Config{"main": cfg}}, {"slice of Config", []Config{cfg}},
	}
	handlers := map[string]func(*bytes.Buffer) slog.Handler{
		"TextHandler": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"JSONHandler": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	}
	for handler, newHandler := range handlers {
		var buf bytes.Buffer
		logger := slog.New(newHandler(&buf))
		for _, v := range values {
			logger.Info("value", "it", v.value)
			logger.Info("any", slog.Any("it", v.value))
			logger.Info("group", slog.Group("g", slog.Any("it", v.value)))
		}
		text := buf.String()
		// A nil pointer makes slog write its own "LogValue panicked" diagnostic, which has line
		// feeds in it: the records are counted, not the lines.
		if records := strings.Count(text, "INFO"); records != 3*len(values) {
			t.Errorf("%s wrote %d records, want %d:\n%s", handler, records, 3*len(values), text)
		}
		if strings.Contains(text, salt) {
			t.Errorf("%s wrote the salt:\n%s", handler, text)
		}
		if !strings.Contains(text, "MinLength:0") || !strings.Contains(text, "Connections:") {
			t.Errorf("%s wrote no description of the config or the manager:\n%s", handler, text)
		}
	}
}

// PHP's constructor throws for an empty alphabet. A zero Config has to be the default connection,
// so an empty Alphabet selects DefaultAlphabet.
func TestEmptyAlphabetIsTheDefault(t *testing.T) {
	empty, err := New(Config{Alphabet: "", Salt: "a salt"})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Config().Alphabet != DefaultAlphabet {
		t.Errorf("an empty alphabet gives %q", empty.Config().Alphabet)
	}
	explicit, err := New(Config{Alphabet: DefaultAlphabet, Salt: "a salt"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := empty.Encode(1, 2, 3)
	if err != nil || got != mustHash(t, explicit, 1, 2, 3) {
		t.Errorf("Encode(1, 2, 3) = %q, %v with an empty alphabet; the default alphabet gives %q", got, err, mustHash(t, explicit, 1, 2, 3))
	}
}

func mustHash(t *testing.T, c *Codec, numbers ...int64) string {
	t.Helper()
	hash, err := c.Encode(numbers...)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

// The boundary of the redaction, as fmt and log/slog behave. A Config, Codec, Manager or
// ManagerConfig prints without its salt wherever its String method is reached: as the value
// itself, in a slice, or in an exported field. In an unexported field of another struct, by
// value or through a pointer to that struct, fmt and the text handler print the salt, because
// they call no method there. A type that keeps one of the four in an unexported field needs a
// Format method and a LogValue of its own, as the docs say.
func TestAStructThatHoldsAConfig(t *testing.T) {
	const salt = "a secret salt"
	cfg := Config{Salt: salt}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	mc := DefaultManagerConfig()
	mc.Connections["main"] = cfg
	m, err := NewManager(mc)
	if err != nil {
		t.Fatal(err)
	}
	type exported struct{ Connection Config }
	type unexported struct {
		connection Config
		codec      Codec
		manager    Manager
		config     ManagerConfig
	}
	type byPointer struct {
		codec   *Codec
		manager *Manager
	}
	values := map[string]struct {
		value any
		leaks bool
	}{
		"an exported field, by value":   {exported{cfg}, false},
		"an exported field, by pointer": {&exported{cfg}, false},
		"a slice of Config":             {[]Config{cfg}, false},
		"unexported values, by value":   {unexported{cfg, *c, *m, mc}, true},
		"unexported values, by pointer": {&unexported{cfg, *c, *m, mc}, true},
		"unexported pointers":           {byPointer{c, m}, false},
		"a Codec":                       {c, false},
		"a Manager":                     {m, false},
	}
	handlers := map[string]func(*bytes.Buffer) slog.Handler{
		"TextHandler": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"JSONHandler": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	}
	for name, v := range values {
		if leaked := strings.Contains(fmt.Sprint(v.value), salt); leaked != v.leaks {
			t.Errorf("fmt of %s prints the salt: %v; want %v", name, leaked, v.leaks)
		}
		for handler, newHandler := range handlers {
			var buf bytes.Buffer
			slog.New(newHandler(&buf)).Info("value", "settings", v.value)
			if leaked, want := strings.Contains(buf.String(), salt), v.leaks && handler == "TextHandler"; leaked != want {
				t.Errorf("%s of %s prints the salt: %v; want %v", handler, name, leaked, want)
			}
		}
	}
}

// redactingSettings is the remedy the docs name for a struct that keeps a Config in an
// unexported field: a Format method, which fmt calls for the verbs a value supports, and a
// LogValue.
type redactingSettings struct{ connection Config }

func (redactingSettings) Format(f fmt.State, _ rune) { io.WriteString(f, "settings{…}") }

func (redactingSettings) LogValue() slog.Value { return slog.StringValue("settings{…}") }

// stringOnlySettings has a String method and nothing else.
type stringOnlySettings struct{ connection Config }

func (stringOnlySettings) String() string { return "settings{…}" }

// The remedy keeps the salt out under the supported verbs and in slog. A String method alone
// doesn't: %#v prints the fields. And the remedy has a boundary of its own: a verb the value
// doesn't support, such as %p, makes fmt print the fields without calling Format, for the bare
// Config as much as for the redacting struct. The docs say to pass cfg.String() when the format
// string isn't fixed.
func TestARedactingStruct(t *testing.T) {
	const salt = "a secret salt"
	cfg := Config{Salt: salt}
	redacting := redactingSettings{cfg}
	texts := []string{
		fmt.Sprint(redacting), fmt.Sprintf("%v %+v %#v %s %d %q %x", redacting, redacting, redacting, redacting, redacting, redacting, redacting),
		redacting.LogValue().String(), slog.Any("settings", redacting).Value.Resolve().String(),
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("value", "settings", redacting)
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("value", "settings", redacting)
	texts = append(texts, buf.String())
	for _, text := range texts {
		if text == "" || strings.Contains(text, salt) {
			t.Errorf("a redacting struct prints %q", text)
		}
	}
	if text := fmt.Sprintf("%#v", stringOnlySettings{Config{Salt: salt}}); !strings.Contains(text, salt) {
		t.Errorf("a String method alone now covers %%#v: %q", text)
	}
	for name, value := range map[string]any{"a redacting struct": redacting, "a Config": cfg} {
		var pointer any = "%p"
		if text := fmt.Sprintf(pointer.(string), value); !strings.Contains(text, salt) {
			t.Errorf("%%p of %s no longer prints the fields: %q", name, text)
		}
	}
	if text := fmt.Sprintf("%s and %d", cfg.String(), 1); strings.Contains(text, salt) {
		t.Errorf("cfg.String() prints the salt: %q", text)
	}
}
