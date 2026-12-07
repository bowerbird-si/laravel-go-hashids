package hashids

import (
	"errors"
	"math/big"
	"strings"
	"testing"
)

// fuzzCodec builds a Codec from fuzzed settings, or skips when New rejects them. The lengths are
// taken below their maximums, so that most settings build.
func fuzzCodec(t testing.TB, salt, alphabet string, minLength, maxBytes uint16) *Codec {
	t.Helper()
	c, err := New(Config{
		Salt:      salt,
		Alphabet:  alphabet,
		MinLength: int(minLength) % (MaxMinLength + 1),
		MaxBytes:  int(maxBytes) % (MaxMaxBytes + 1),
	})
	if err != nil {
		if !errors.Is(err, ErrInvalidOption) {
			t.Fatalf("New: %v", err)
		}
		t.Skip()
	}
	return c
}

// checkDecoded holds the invariants of every decoder on a hash that DecodeBig accepts: the
// narrower decoders give the same numbers when every number fits their type, and only
// ErrOutOfRange, with ErrInvalidHash, when one doesn't.
func checkDecoded(t testing.TB, c *Codec, hash string, numbers []*big.Int) {
	t.Helper()
	if again, err := c.EncodeBig(numbers...); err != nil || again != hash {
		t.Fatalf("EncodeBig(DecodeBig(%q)) = %q, %v", hash, again, err)
	}
	fitsUint, fitsInt := true, true
	for _, n := range numbers {
		fitsUint = fitsUint && n.IsUint64()
		fitsInt = fitsInt && n.IsInt64()
	}
	uints, err := c.DecodeUint64(hash)
	if !fitsUint {
		if !errors.Is(err, ErrOutOfRange) || uints != nil {
			t.Fatalf("DecodeUint64(%q) = %v, %v; a number is above uint64, so want ErrOutOfRange", hash, uints, err)
		}
	} else if err != nil || len(uints) != len(numbers) {
		t.Fatalf("DecodeUint64(%q) = %v, %v; want %v", hash, uints, err, numbers)
	} else {
		for i, n := range numbers {
			if new(big.Int).SetUint64(uints[i]).Cmp(n) != 0 {
				t.Fatalf("DecodeUint64(%q)[%d] = %d, want %s", hash, i, uints[i], n)
			}
		}
	}
	ints, err := c.Decode(hash)
	if !fitsInt {
		if !errors.Is(err, ErrOutOfRange) || ints != nil {
			t.Fatalf("Decode(%q) = %v, %v; a number is above int64, so want ErrOutOfRange", hash, ints, err)
		}
	} else if err != nil || len(ints) != len(numbers) {
		t.Fatalf("Decode(%q) = %v, %v; want %v", hash, ints, err, numbers)
	} else {
		for i, n := range numbers {
			if big.NewInt(ints[i]).Cmp(n) != 0 {
				t.Fatalf("Decode(%q)[%d] = %d, want %s", hash, i, ints[i], n)
			}
		}
	}
	id, err := c.DecodeID(hash)
	switch {
	case len(numbers) == 1 && fitsInt:
		if err != nil || big.NewInt(id).Cmp(numbers[0]) != 0 {
			t.Fatalf("DecodeID(%q) = %d, %v; want %s", hash, id, err, numbers[0])
		}
	case len(numbers) == 1 && !fitsInt:
		if !errors.Is(err, ErrOutOfRange) {
			t.Fatalf("DecodeID(%q) = %d, %v; the number is above int64, so want ErrOutOfRange", hash, id, err)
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
	"3NiziZil", "7GsNsDsG",
}

// FuzzDecode checks that no input makes a decoder panic, misreport or accept a hash that
// Encode doesn't give back. Every setting is varied, byte limit included.
func FuzzDecode(f *testing.F) {
	for _, hash := range fuzzHashes {
		f.Add("", "", uint16(0), uint16(0), hash)
		f.Add("this is my salt", "xzal86grmb4jhysfoqp3we7291kuct5iv0nd", uint16(30), uint16(8), hash)
		f.Add("abc", "cfhistuCFHISTU01", uint16(23), uint16(16384), hash)
		f.Add("世界", "😀😁😂🤣😃😄😅😆😉😊😋😎😍😘🥰😗", uint16(9), uint16(1), hash)
	}
	f.Fuzz(func(t *testing.T, salt, alphabet string, minLength, maxBytes uint16, hash string) {
		c := fuzzCodec(t, salt, alphabet, minLength, maxBytes)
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

// FuzzRoundTrip checks that every number an encoder accepts comes back from every decoder, and
// that the encoders give the same hash wherever their inputs overlap. It starts from each of
// the four encoders, on varied settings.
func FuzzRoundTrip(f *testing.F) {
	for _, numbers := range [][3]string{
		{"1", "2", "3"}, {"0", "0", "0"}, {"18446744073709551615", "9223372036854775808", "1"},
		{"340282366920938463463374607431768211456", "", ""}, {"31", "31", "31"}, {"deadBEEF", "", ""},
	} {
		f.Add("", "", uint16(0), uint16(0), numbers[0], numbers[1], numbers[2], uint8(0))
		f.Add("this is my salt", "", uint16(40), uint16(16384), numbers[0], numbers[1], numbers[2], uint8(1))
		f.Add("", "", uint16(0), uint16(8), numbers[0], numbers[1], numbers[2], uint8(2))
		f.Add("", "", uint16(0), uint16(0), numbers[0], numbers[1], numbers[2], uint8(3))
	}
	f.Fuzz(func(t *testing.T, salt, alphabet string, minLength, maxBytes uint16, first, second, third string, start uint8) {
		c := fuzzCodec(t, salt, alphabet, minLength, maxBytes)
		if start%4 == 2 {
			// The hexadecimal encoder: the first argument is the text it encodes.
			hash, err := c.EncodeHex(first)
			if err != nil {
				if !errors.Is(err, ErrInvalidHex) && !errors.Is(err, ErrTooLong) {
					t.Fatalf("EncodeHex(%q): %v", first, err)
				}
				t.Skip()
			}
			hex, err := c.DecodeHex(hash)
			if err != nil {
				t.Fatalf("DecodeHex(%q) = %v; it is EncodeHex(%q)", hash, err, first)
			}
			if want := strings.ToLower(first); hex != want {
				t.Fatalf("DecodeHex(EncodeHex(%q)) = %q; want %q", first, hex, want)
			}
			if again, err := c.EncodeHex(hex); err != nil || again != hash {
				t.Fatalf("EncodeHex(DecodeHex(%q)) = %q, %v; hex %q", hash, again, err, hex)
			}
			numbers, err := c.DecodeBig(hash)
			if err != nil {
				t.Fatalf("DecodeBig(%q) = %v; it is EncodeHex(%q)", hash, err, first)
			}
			checkDecoded(t, c, hash, numbers)
			return
		}
		var numbers []*big.Int
		for _, digits := range []string{first, second, third} {
			if n, ok := new(big.Int).SetString(digits, 10); ok && n.Sign() >= 0 && n.BitLen() < 4096 {
				numbers = append(numbers, n)
			}
		}
		if len(numbers) == 0 {
			t.Skip()
		}
		var hash string
		var err error
		switch start % 4 {
		case 0:
			hash, err = c.EncodeBig(numbers...)
		case 1:
			// The uint64 encoder: a number above its range is taken modulo 2^64.
			uints := make([]uint64, len(numbers))
			for i, n := range numbers {
				uints[i] = new(big.Int).And(n, new(big.Int).SetUint64(^uint64(0))).Uint64()
				numbers[i] = new(big.Int).SetUint64(uints[i])
			}
			hash, err = c.EncodeUint64(uints...)
		default:
			// The int64 encoder: a number above its range is taken modulo 2^63.
			ints := make([]int64, len(numbers))
			for i, n := range numbers {
				ints[i] = int64(new(big.Int).And(n, new(big.Int).SetUint64(1<<63-1)).Uint64())
				numbers[i] = new(big.Int).SetInt64(ints[i])
			}
			hash, err = c.Encode(ints...)
		}
		if err != nil {
			if !errors.Is(err, ErrTooLong) {
				t.Fatalf("encoding %v: %v", numbers, err)
			}
			t.Skip()
		}
		back, err := c.DecodeBig(hash)
		if err != nil {
			t.Fatalf("DecodeBig(%q) = %v; it is the encoding of %v", hash, err, numbers)
		}
		checkDecoded(t, c, hash, back)
		for i := range back {
			if back[i].Cmp(numbers[i]) != 0 {
				t.Fatalf("DecodeBig(%q)[%d] = %s, want %s", hash, i, back[i], numbers[i])
			}
		}
		// The narrower encoders take the numbers that fit and give the same hash.
		uints, ints := make([]uint64, len(numbers)), make([]int64, len(numbers))
		fitsUint, fitsInt := true, true
		for i, n := range numbers {
			fitsUint = fitsUint && n.IsUint64()
			fitsInt = fitsInt && n.IsInt64()
			if n.IsUint64() {
				uints[i] = n.Uint64()
			}
			if n.IsInt64() {
				ints[i] = n.Int64()
			}
		}
		if fitsUint {
			if again, err := c.EncodeUint64(uints...); err != nil || again != hash {
				t.Fatalf("EncodeUint64(%v) = %q, %v; EncodeBig gives %q", uints, again, err, hash)
			}
		}
		if fitsInt {
			if again, err := c.Encode(ints...); err != nil || again != hash {
				t.Fatalf("Encode(%v) = %q, %v; EncodeBig gives %q", ints, again, err, hash)
			}
		}
	})
}
