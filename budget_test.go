package hashids

import (
	"math/big"
	"strconv"
	"strings"
	"testing"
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

// madeUpHash builds a hash of MaxBytes bytes from the codec's own digits, separators and guards.
func madeUpHash(c *Codec, next func(i int, alphabet, seps, guards []rune) rune) string {
	var b strings.Builder
	for i := 0; b.Len() < c.maxBytes; i++ {
		b.WriteRune(next(i, c.alphabet, c.seps, c.guards))
	}
	runes := []rune(b.String())
	for len(string(runes)) > c.maxBytes {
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

// longestList encodes as many one-digit numbers as MaxBytes holds: the hash with the most
// numbers, one alphabet shuffle for each.
func longestList(tb testing.TB, c *Codec, width int) (string, int) {
	tb.Helper()
	count := c.maxBytes / width / 2
	numbers := make([]*big.Int, count)
	for i := range numbers {
		numbers[i] = big.NewInt(0)
	}
	hash, err := c.EncodeBig(numbers...)
	want := 2 * count * width
	if err != nil || len(hash) != want {
		tb.Fatalf("EncodeBig of %d numbers = %d bytes, %v; want %d bytes", count, len(hash), err, want)
	}
	if c.maxBytes-len(hash) >= 2*width {
		tb.Fatalf("a hash of %d bytes doesn't hold the most numbers that fit %d bytes", len(hash), c.maxBytes)
	}
	return hash, count
}

// damaged returns hash with its last digit changed for another one of the same width: a hash
// no codec writes, which reads as the same numbers until they are encoded again.
func damaged(tb testing.TB, c *Codec, hash string, width int) string {
	tb.Helper()
	runes := []rune(hash)
	for _, r := range plainDigits(c) {
		if r != runes[len(runes)-1] && utf8.RuneLen(r) == width {
			runes[len(runes)-1] = r
			return string(runes)
		}
	}
	tb.Fatal("no second digit of the same width")
	return ""
}

func BenchmarkEncode(b *testing.B) {
	c, _ := New(Config{Salt: "this is my salt", MinLength: 8})
	b.ReportAllocs()
	for b.Loop() {
		c.Encode(4815162342)
	}
}

func BenchmarkDecodeID(b *testing.B) {
	c, _ := New(Config{Salt: "this is my salt", MinLength: 8})
	hash, _ := c.Encode(4815162342)
	b.ReportAllocs()
	for b.Loop() {
		c.DecodeID(hash)
	}
}

// The next two benchmarks are the two shapes that made a decoder do the most when they were
// measured: a damaged hash of one long number, and a valid hash of as many numbers as fit.

func BenchmarkDecodeLongNumber(b *testing.B) {
	for _, limit := range []int{DefaultMaxBytes, MaxMaxBytes} {
		b.Run(strconv.Itoa(limit), func(b *testing.B) {
			c, _ := New(Config{MaxBytes: limit})
			hash, _ := longestHash(b, c, c.maxBytes-1, 1)
			hash = damaged(b, c, hash, 1)
			b.ReportAllocs()
			for b.Loop() {
				c.DecodeBig(hash)
			}
		})
	}
}

func BenchmarkDecodeManyNumbers(b *testing.B) {
	for _, limit := range []int{DefaultMaxBytes, MaxMaxBytes} {
		b.Run(strconv.Itoa(limit), func(b *testing.B) {
			c, _ := New(Config{Alphabet: wideAlphabet(), MaxBytes: limit})
			hash, _ := longestList(b, c, utf8.RuneLen(c.alphabet[0]))
			b.ReportAllocs()
			for b.Loop() {
				c.DecodeBig(hash)
			}
		})
	}
}

func BenchmarkBigDigits(b *testing.B) {
	for _, digits := range []int{8, DefaultMaxBytes - 1, MaxMaxBytes - 1} {
		b.Run(strconv.Itoa(digits), func(b *testing.B) {
			base := big.NewInt(44)
			value := new(big.Int).Exp(base, big.NewInt(int64(digits-1)), nil)
			out := make([]int32, 0, digits)
			b.ReportAllocs()
			for b.Loop() {
				out = bigDigits(value, base, out)
			}
		})
	}
}
