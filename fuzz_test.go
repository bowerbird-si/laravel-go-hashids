package hashids

import (
	"errors"
	"math/big"
	"strings"
	"testing"
)

// fuzzCodec builds a Codec from fuzzed settings, or skips when New rejects them.
func fuzzCodec(t testing.TB, salt, alphabet string, minLength uint16) *Codec {
	t.Helper()
	c, err := New(Config{Salt: salt, Alphabet: alphabet, MinLength: int(minLength)})
	if err != nil {
		if !errors.Is(err, ErrInvalidOption) {
			t.Fatalf("New: %v", err)
		}
		t.Skip()
	}
	return c
}

// checkDecoded holds the invariants of every decoder on a hash that DecodeBig accepts.
func checkDecoded(t testing.TB, c *Codec, hash string, numbers []*big.Int) {
	t.Helper()
	if again, err := c.EncodeBig(numbers...); err != nil || again != hash {
		t.Fatalf("EncodeBig(DecodeBig(%q)) = %q, %v", hash, again, err)
	}
	uints, err := c.DecodeUint64(hash)
	if err == nil {
		if len(uints) != len(numbers) {
			t.Fatalf("DecodeUint64(%q) = %d numbers, DecodeBig %d", hash, len(uints), len(numbers))
		}
		for i, n := range numbers {
			if new(big.Int).SetUint64(uints[i]).Cmp(n) != 0 {
				t.Fatalf("DecodeUint64(%q)[%d] = %d, want %s", hash, i, uints[i], n)
			}
		}
	} else if !errors.Is(err, ErrInvalidHash) || !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("DecodeUint64(%q): %v", hash, err)
	}
	ints, err := c.Decode(hash)
	if err == nil {
		if len(ints) != len(numbers) {
			t.Fatalf("Decode(%q) has %d numbers, DecodeBig %d", hash, len(ints), len(numbers))
		}
		for i, n := range numbers {
			if big.NewInt(ints[i]).Cmp(n) != 0 {
				t.Fatalf("Decode(%q)[%d] = %d, want %s", hash, i, ints[i], n)
			}
		}
	} else if !errors.Is(err, ErrInvalidHash) || !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("Decode(%q): %v", hash, err)
	}
	id, err := c.DecodeID(hash)
	switch {
	case len(numbers) == 1 && numbers[0].IsInt64():
		if err != nil || big.NewInt(id).Cmp(numbers[0]) != 0 {
			t.Fatalf("DecodeID(%q) = %d, %v; want %s", hash, id, err, numbers[0])
		}
	case err == nil || !errors.Is(err, ErrInvalidHash):
		t.Fatalf("DecodeID(%q) = %d, %v; want an error matching ErrInvalidHash", hash, id, err)
	}
	hex, err := c.DecodeHex(hash)
	if err != nil {
		if !errors.Is(err, ErrInvalidHash) || hex != "" {
			t.Fatalf("DecodeHex(%q) = %q, %v", hash, hex, err)
		}
		return
	}
	if again, err := c.EncodeHex(hex); err != nil || again != hash {
		t.Fatalf("EncodeHex(DecodeHex(%q)) = %q, %v; hex %q", hash, again, err, hex)
	}
}

var fuzzHashes = []string{
	"", "jR", "gY", "o2fXhV", "wpVL4j9g", "  jR  ", "jR\n", "j!", "\xff", "jR\xff", "ggY", "jggY",
	"r912Gwjo8KRjYU8", "r912Gwjo8KRjYc8", "Ewi5", "wRz", "f", "a", "aba", "abcd", "0101010h00C0S10h1010101",
	"a" + strings.Repeat("g", 300) + "Ya", strings.Repeat("g", 5000), "j" + strings.Repeat("f", 2000),
}

// FuzzDecode checks that no input makes a decoder panic, misreport or accept a hash that
// Encode doesn't give back.
func FuzzDecode(f *testing.F) {
	for _, hash := range fuzzHashes {
		f.Add("", "", uint16(0), hash)
		f.Add("this is my salt", "xzal86grmb4jhysfoqp3we7291kuct5iv0nd", uint16(30), hash)
		f.Add("abc", "cfhistuCFHISTU01", uint16(23), hash)
		f.Add("世界", "😀😁😂🤣😃😄😅😆😉😊😋😎😍😘🥰😗", uint16(9), hash)
	}
	f.Fuzz(func(t *testing.T, salt, alphabet string, minLength uint16, hash string) {
		c := fuzzCodec(t, salt, alphabet, minLength)
		numbers, err := c.DecodeBig(hash)
		if err != nil {
			if !errors.Is(err, ErrInvalidHash) || numbers != nil {
				t.Fatalf("DecodeBig(%q) = %v, %v", hash, numbers, err)
			}
			for name, decode := range map[string]func(string) error{
				"DecodeUint64": func(h string) error { _, err := c.DecodeUint64(h); return err },
				"Decode":       func(h string) error { _, err := c.Decode(h); return err },
				"DecodeID":     func(h string) error { _, err := c.DecodeID(h); return err },
				"DecodeHex":    func(h string) error { _, err := c.DecodeHex(h); return err },
			} {
				if err := decode(hash); !errors.Is(err, ErrInvalidHash) {
					t.Fatalf("%s(%q) = %v while DecodeBig rejects it", name, hash, err)
				}
			}
			return
		}
		checkDecoded(t, c, hash, numbers)
	})
}

// FuzzRoundTrip checks that every number EncodeBig accepts comes back from every decoder.
func FuzzRoundTrip(f *testing.F) {
	for _, numbers := range [][3]string{{"1", "2", "3"}, {"0", "0", "0"}, {"18446744073709551615", "9223372036854775808", "1"}, {"340282366920938463463374607431768211456", "", ""}} {
		f.Add("", "", uint16(0), numbers[0], numbers[1], numbers[2])
		f.Add("this is my salt", "", uint16(40), numbers[0], numbers[1], numbers[2])
	}
	f.Fuzz(func(t *testing.T, salt, alphabet string, minLength uint16, first, second, third string) {
		c := fuzzCodec(t, salt, alphabet, minLength)
		var numbers []*big.Int
		for _, digits := range []string{first, second, third} {
			if n, ok := new(big.Int).SetString(digits, 10); ok && n.Sign() >= 0 && n.BitLen() < 4096 {
				numbers = append(numbers, n)
			}
		}
		if len(numbers) == 0 {
			t.Skip()
		}
		hash, err := c.EncodeBig(numbers...)
		if err != nil {
			if !errors.Is(err, ErrTooLong) {
				t.Fatalf("EncodeBig(%v): %v", numbers, err)
			}
			t.Skip()
		}
		back, err := c.DecodeBig(hash)
		if err != nil {
			t.Fatalf("DecodeBig(%q) = %v; it is EncodeBig(%v)", hash, err, numbers)
		}
		checkDecoded(t, c, hash, back)
		for i := range back {
			if back[i].Cmp(numbers[i]) != 0 {
				t.Fatalf("DecodeBig(%q)[%d] = %s, want %s", hash, i, back[i], numbers[i])
			}
		}
		if len(numbers) <= 20 {
			uints := make([]uint64, len(numbers))
			fits := true
			for i, n := range numbers {
				fits = fits && n.IsUint64()
				uints[i] = n.Uint64()
			}
			if fits {
				if again, err := c.EncodeUint64(uints...); err != nil || again != hash {
					t.Fatalf("EncodeUint64(%v) = %q, %v; EncodeBig gives %q", uints, again, err, hash)
				}
			}
		}
	})
}
