package hashids

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// asciiAlphabet has every printable ASCII character but the space: the most digits in a byte
// budget, because one of its digits takes a byte and fewer than seven bits.
func asciiAlphabet() string {
	var b strings.Builder
	for r := rune(0x21); r < 0x7f; r++ {
		b.WriteRune(r)
	}
	return b.String()
}

// wideAlphabet has MaxAlphabetLength characters of three bytes each: the fewest digits in a byte
// budget, and so the largest numbers.
func wideAlphabet() string {
	var b strings.Builder
	for r := rune(0x800); r < rune(0x900); r++ {
		b.WriteRune(r)
	}
	return b.String()
}

// madeUpHash builds a hash of maxBytes bytes from the codec's own digits, separators and guards.
func madeUpHash(c *Codec, next func(i int, alphabet, seps, guards []rune) rune) string {
	const maxBytes = MaxMaxBytes
	var b strings.Builder
	for i := 0; b.Len() < maxBytes; i++ {
		b.WriteRune(next(i, c.alphabet, c.seps, c.guards))
	}
	runes := []rune(b.String())
	for len(string(runes)) > maxBytes {
		runes = runes[:len(runes)-1]
	}
	return string(runes)
}

func first(runes []rune, i int) rune { return runes[i%len(runes)] }

// plainDigits returns the codec's characters that are neither a guard nor a separator: the
// characters a hash's digits are made of.
func plainDigits(c *Codec) []rune {
	var plain []rune
	for _, r := range c.alphabet {
		if !containsRune(c.seps, r) && !containsRune(c.guards, r) {
			plain = append(plain, r)
		}
	}
	return plain
}

func containsRune(runes []rune, r rune) bool {
	for _, x := range runes {
		if x == r {
			return true
		}
	}
	return false
}

// longestHash encodes base^(digits-1): a number of digits digits, whose hash is the longest one
// number gives when every character of the alphabet is width bytes wide.
func longestHash(tb testing.TB, c *Codec, digits, width int) (string, *big.Int) {
	tb.Helper()
	base := len(c.alphabet)
	value := new(big.Int).Exp(big.NewInt(int64(base)), big.NewInt(int64(digits-1)), nil)
	hash, err := c.EncodeBig(value)
	want := (1 + digits) * width
	if err != nil || len(hash) != want {
		tb.Fatalf("EncodeBig of %d digits = %d bytes, %v; want %d bytes", digits, len(hash), err, want)
	}
	if c.maxBytes-len(hash) >= width {
		tb.Fatalf("a hash of %d bytes is not the longest one that fits %d bytes", len(hash), c.maxBytes)
	}
	return hash, value
}

// Decode reads untrusted input, so its work is bounded by Config.MaxBytes, whatever the input.
// The work grows with the square of the length (a number is converted digit by digit), so the
// test puts the most a hash can hold through every decoder, on the slowest runner's alphabet.
func TestDecodeWorkIsBounded(t *testing.T) {
	for _, alphabet := range []struct{ name, chars string }{
		{"ASCII", asciiAlphabet()},
		{"three-byte", wideAlphabet()},
	} {
		c, err := New(Config{Alphabet: alphabet.chars, MaxBytes: MaxMaxBytes, MinLength: MaxMinLength})
		if err != nil {
			t.Fatal(err)
		}
		width := utf8.RuneLen(c.alphabet[0])
		valid, number := longestHash(t, c, c.maxBytes/width-1, width)

		// The last digit changed for another one: a hash no codec writes, that reads as one
		// long number until it is encoded again.
		runes := []rune(valid)
		for _, r := range plainDigits(c) {
			if r != runes[len(runes)-1] && utf8.RuneLen(r) == width {
				runes[len(runes)-1] = r
				break
			}
		}
		damaged := string(runes)
		if damaged == valid {
			t.Fatal("no second digit of the same width")
		}

		inputs := []struct {
			name  string
			hash  string
			valid bool
		}{
			{"the longest valid hash", valid, true},
			{"the same, damaged", damaged, false},
			{"many small numbers", madeUpHash(c, func(i int, alphabet, seps, _ []rune) rune {
				if i%2 == 0 {
					return first(alphabet, i)
				}
				return first(seps, i/2)
			}), false},
			{"padding around two guards", madeUpHash(c, func(i int, alphabet, _, guards []rune) rune {
				switch i {
				case 100, 5000:
					return first(guards, 0)
				}
				return first(alphabet, i*13)
			}), false},
		}
		for _, in := range inputs {
			start := time.Now()
			values, err := c.DecodeBig(in.hash)
			elapsed := time.Since(start)
			switch {
			case in.valid:
				if err != nil || len(values) != 1 || values[0].Cmp(number) != 0 {
					t.Errorf("%s, %s: DecodeBig = %d values, %v; want the number back", alphabet.name, in.name, len(values), err)
				}
			default:
				if err == nil || values != nil || !errors.Is(err, ErrInvalidHash) {
					t.Errorf("%s, %s: DecodeBig = %v, %v; want ErrInvalidHash", alphabet.name, in.name, values, err)
				}
			}
			// Decode goes through the uint64 decoder first, then DecodeBig.
			start = time.Now()
			_, err = c.DecodeID(in.hash)
			idElapsed := time.Since(start)
			if in.valid {
				if !errors.Is(err, ErrOutOfRange) {
					t.Errorf("%s, %s: DecodeID = %v; want ErrOutOfRange", alphabet.name, in.name, err)
				}
			} else if !errors.Is(err, ErrInvalidHash) {
				t.Errorf("%s, %s: DecodeID = %v", alphabet.name, in.name, err)
			}
			if elapsed > 2*time.Second || idElapsed > 4*time.Second {
				t.Errorf("%s, %s: %d bytes took DecodeBig %s and DecodeID %s", alphabet.name, in.name, len(in.hash), elapsed, idElapsed)
			}
			t.Logf("%s, %s: %d bytes in DecodeBig %s, DecodeID %s", alphabet.name, in.name, len(in.hash), elapsed, idElapsed)
		}
	}
}

func BenchmarkEncode(b *testing.B) {
	c, _ := New(Config{Salt: "this is my salt", MinLength: 8})
	b.ReportAllocs()
	for b.Loop() {
		c.Encode(4815162342)
	}
}

func BenchmarkDecode(b *testing.B) {
	c, _ := New(Config{Salt: "this is my salt", MinLength: 8})
	hash, _ := c.Encode(4815162342)
	b.ReportAllocs()
	for b.Loop() {
		c.DecodeID(hash)
	}
}

// BenchmarkDecodeAdversarial measures the most a hash can make a decoder do: the longest valid
// hash, damaged, decoded again by the default alphabet.
func BenchmarkDecodeAdversarial(b *testing.B) {
	c, _ := New(Config{MaxBytes: MaxMaxBytes})
	hash, _ := longestHash(b, c, c.maxBytes-1, 1)
	// The last digit changed for another one, so the number is encoded again and differs.
	runes := []rune(hash)
	for _, r := range plainDigits(c) {
		if r != runes[len(runes)-1] {
			runes[len(runes)-1] = r
			break
		}
	}
	hash = string(runes)
	b.Logf("input: %d bytes", len(hash))
	b.ReportAllocs()
	for b.Loop() {
		c.DecodeBig(hash)
	}
}
