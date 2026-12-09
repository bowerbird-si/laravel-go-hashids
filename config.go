package hashids

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Config is one connection's settings: an entry under `connections` in PHP's config/hashids.php.
// The zero Config is HashidsFactory's default: no salt, no minimum length and DefaultAlphabet.
type Config struct {
	// Salt makes hashes differ between projects. PHP: `salt`, default "".
	Salt string
	// MinLength pads shorter hashes with guards and extra characters. PHP: `length`, default 0.
	MinLength int
	// Alphabet is the characters a hash is built from; "" selects DefaultAlphabet. A character that
	// repeats is used once, as in PHP. It needs MinAlphabetLength to MaxAlphabetLength unique
	// characters, none a space or a control character.
	Alphabet string
	// MaxBytes is the longest hash, in bytes, that Encode returns and Decode accepts. 0 selects
	// DefaultMaxBytes. PHP has no limit.
	MaxBytes int
}

// String describes the config without its salt.
func (c Config) String() string {
	return fmt.Sprintf("Config{MinLength:%d Alphabet:%q MaxBytes:%d}", c.MinLength, c.Alphabet, c.MaxBytes)
}

// GoString is used by fmt's %#v verb. The salt is left out.
func (c Config) GoString() string {
	return "hashids." + c.String()
}

// LogValue logs the config without its salt.
func (c Config) LogValue() slog.Value {
	return slog.StringValue(c.String())
}

// Format writes the same description as String for every verb, so no format string can print a
// salt.
func (c Config) Format(f fmt.State, verb rune) {
	describe(f, verb, c.String(), c.GoString())
}

// MarshalJSON refuses to write a Config: JSON of a config would carry the salt, into a log line
// or a response. Unmarshal reads one, so a Config can come from JSON; it just can't be written
// back. Print or log the Config instead, which leaves the salt out.
func (Config) MarshalJSON() ([]byte, error) {
	return nil, errors.New("hashids: a Config holds the salt and is not marshalled to JSON")
}

// Codec encodes non-negative integers as short, reversible strings: PHP's Hashids\Hashids.
//
// Hashids is obfuscation, not encryption. A few hashes are enough to recover the shuffled
// alphabet, so a hash is never a secret, a signature or a permission check.
//
// A Codec is immutable after New and safe for concurrent use. Methods on a nil or zero Codec
// return ErrInvalidOption: they never panic and never fall back to an unsalted default.
type Codec struct {
	cfg       Config
	salt      []rune // the part of the salt a shuffle after New can read
	alphabet  []rune
	seps      []rune
	guards    []rune
	ascii     [128]int16 // a digit's position, or a separator's or guard's offset after the digits
	extra     map[rune]int16
	minLength int
	maxBytes  int
}

// New builds a Codec: PHP's `new Hashids($salt, $minHashLength, $alphabet)`, which is also what
// HashidsFactory::make does with a connection's config.
func New(cfg Config) (*Codec, error) {
	if cfg.MaxBytes == 0 {
		cfg.MaxBytes = DefaultMaxBytes
	}
	if cfg.MinLength < 0 || cfg.MinLength > MaxMinLength {
		return nil, fmt.Errorf("%w: MinLength %d is not between 0 and %d", ErrInvalidOption, cfg.MinLength, MaxMinLength)
	}
	if cfg.MaxBytes < 0 || cfg.MaxBytes > MaxMaxBytes {
		return nil, fmt.Errorf("%w: MaxBytes %d is not between 0 and %d", ErrInvalidOption, cfg.MaxBytes, MaxMaxBytes)
	}
	if !utf8.ValidString(cfg.Salt) {
		return nil, fmt.Errorf("%w: Salt is not valid UTF-8", ErrInvalidOption)
	}
	if strings.ContainsRune(cfg.Salt, '\n') {
		// PHP detects the encoding of text that isn't UTF-8 from a configured list and replaces
		// bytes it can't read, and its character splitter can't split at a line feed.
		return nil, fmt.Errorf("%w: Salt contains a line feed", ErrInvalidOption)
	}
	if cfg.Alphabet == "" {
		cfg.Alphabet = DefaultAlphabet
	}
	if !utf8.ValidString(cfg.Alphabet) {
		return nil, fmt.Errorf("%w: Alphabet is not valid UTF-8", ErrInvalidOption)
	}

	// PHP: implode('', array_unique(multiByteSplit($alphabet))), which keeps the first of each.
	seen := make(map[rune]bool, utf8.RuneCountInString(cfg.Alphabet))
	alphabet := make([]rune, 0, utf8.RuneCountInString(cfg.Alphabet))
	for _, r := range cfg.Alphabet {
		if seen[r] {
			continue
		}
		if r == ' ' {
			return nil, fmt.Errorf("%w: Alphabet contains a space", ErrInvalidOption)
		}
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			// PHP accepts these. A hash that ends with a character its trim() removes, such as a line
			// feed, then fails to decode.
			return nil, fmt.Errorf("%w: Alphabet contains the whitespace or control character %q", ErrInvalidOption, r)
		}
		seen[r] = true
		alphabet = append(alphabet, r)
	}
	if len(alphabet) < MinAlphabetLength {
		return nil, fmt.Errorf("%w: Alphabet has %d unique characters, fewer than %d", ErrInvalidOption, len(alphabet), MinAlphabetLength)
	}
	if len(alphabet) > MaxAlphabetLength {
		return nil, fmt.Errorf("%w: Alphabet has %d unique characters, more than %d", ErrInvalidOption, len(alphabet), MaxAlphabetLength)
	}
	// Config() reports the alphabet without repeats, as PHP's array_unique leaves it.
	cfg.Alphabet = string(alphabet)

	salt := []rune(cfg.Salt)

	// PHP: the separators are the separator characters the alphabet contains, in their own order,
	// and the alphabet loses them.
	var seps []rune
	digits := make([]rune, 0, len(alphabet))
	isSeparator := make(map[rune]bool, len(separatorCharacters))
	for _, r := range separatorCharacters {
		isSeparator[r] = true
	}
	// array_intersect($sepsArray, $alphabetArray) keeps the separators' order: the set `seen` above
	// still holds the alphabet's characters.
	for _, r := range separatorCharacters {
		if seen[r] {
			seps = append(seps, r)
		}
	}
	for _, r := range alphabet {
		if !isSeparator[r] {
			digits = append(digits, r)
		}
	}
	alphabet = digits

	if len(salt) > 0 {
		seps = shuffled(seps, salt)
	}

	// PHP: take characters from the front of the alphabet as separators when there are too few.
	// SEP_DIV is 3.5, so the target is ceil(len(alphabet) / 3.5).
	if len(seps) == 0 || 2*len(alphabet) > 7*len(seps) {
		if want := (2*len(alphabet) + 6) / 7; want > len(seps) {
			diff := want - len(seps)
			seps = append(seps, alphabet[:diff]...)
			alphabet = alphabet[diff:]
		}
	}

	if len(salt) > 0 {
		alphabet = shuffled(alphabet, salt)
	}

	// GUARD_DIV is 12: a twelfth of the characters become guards and leave the alphabet.
	guardCount := (len(alphabet) + 11) / 12
	var guards []rune
	if len(alphabet) < 3 {
		guards, seps = seps[:guardCount], seps[guardCount:]
	} else {
		guards, alphabet = alphabet[:guardCount], alphabet[guardCount:]
	}

	// A shuffle after New salts with the first len(alphabet) characters of lottery + salt +
	// alphabet, so it reads at most len(alphabet)-1 characters of the salt. The alphabet has at
	// least 2 characters: 16 unique characters lose at most 14 to the separators.
	c := &Codec{
		salt:      salt[:min(len(salt), len(alphabet)-1)],
		alphabet:  alphabet,
		seps:      seps,
		guards:    guards,
		extra:     make(map[rune]int16),
		minLength: cfg.MinLength,
		maxBytes:  cfg.MaxBytes,
	}
	for i := range c.ascii {
		c.ascii[i] = -1
	}

	widest := 0
	classify := func(r rune, code int16) {
		if n := utf8.RuneLen(r); n > widest {
			widest = n
		}
		if r < 128 {
			c.ascii[r] = code
		} else {
			c.extra[r] = code
		}
	}
	for i, r := range c.alphabet {
		classify(r, int16(i))
	}
	for i, r := range c.seps {
		classify(r, int16(len(c.alphabet)+i))
	}
	for i, r := range c.guards {
		classify(r, int16(len(c.alphabet)+len(c.seps)+i))
	}
	if cfg.MinLength*widest > cfg.MaxBytes {
		return nil, fmt.Errorf("%w: MaxBytes %d cannot hold a hash of MinLength %d with this alphabet",
			ErrInvalidOption, cfg.MaxBytes, cfg.MinLength)
	}

	c.cfg = cfg
	return c, nil
}

// Config returns the settings this Codec uses: the alphabet without repeats and with "" replaced
// by DefaultAlphabet, and the effective MaxBytes. The zero Config belongs to a nil Codec.
func (c *Codec) Config() Config {
	if c == nil {
		return Config{}
	}
	return c.cfg
}

// String describes the codec without its salt. The receiver is a value, so fmt prints a Codec
// value and a *Codec alike without the salt; a nil pointer prints as <nil>.
func (c Codec) String() string {
	return "hashids.Codec" + c.cfg.String()
}

// GoString is used by fmt's %#v verb. The salt is left out.
func (c Codec) GoString() string {
	return c.String()
}

// LogValue logs the codec without its salt.
func (c Codec) LogValue() slog.Value {
	return slog.StringValue(c.String())
}

// Format writes the same description as String for every verb, so no format string can print a
// salt.
func (c Codec) Format(f fmt.State, verb rune) {
	describe(f, verb, c.String(), c.GoString())
}

// ready reports whether New built c.
func (c *Codec) ready() bool {
	return c != nil && c.alphabet != nil
}

// code returns where r sits in the Codec: a digit's position, a separator's or guard's offset
// after the digits, or -1 when a hash can't contain r.
func (c *Codec) code(r rune) int {
	if r < 128 {
		return int(c.ascii[r])
	}
	if code, ok := c.extra[r]; ok {
		return int(code)
	}
	return -1
}
