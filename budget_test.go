package hashids

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// bigAlphabet has MaxAlphabetLength unique characters.
func bigAlphabet() string {
	var b strings.Builder
	for r := rune(0x21); r < 0x7f; r++ {
		b.WriteRune(r)
	}
	for r := rune(0x100); b.Len() < MaxAlphabetLength*2; r++ {
		b.WriteRune(r)
	}
	runes := []rune(b.String())
	return string(runes[:MaxAlphabetLength])
}

// madeUpHash builds a hash of maxBytes bytes from the codec's own digits, separators and guards.
func madeUpHash(c *Codec, maxBytes int, next func(i int, alphabet, seps, guards []rune) rune) string {
	var b strings.Builder
	for i := 0; b.Len() < maxBytes; i++ {
		b.WriteRune(next(i, c.alphabet, c.seps, c.guards))
	}
	runes := []rune(b.String())
	// Cut the last character, which may have crossed the limit.
	for len(string(runes)) > maxBytes {
		runes = runes[:len(runes)-1]
	}
	return string(runes)
}

func first(runes []rune, i int) rune { return runes[i%len(runes)] }

// Decode reads untrusted input, so its work is bounded by Config.MaxBytes, whatever the input.
func TestDecodeWorkIsBounded(t *testing.T) {
	c, err := New(Config{Alphabet: bigAlphabet(), MaxBytes: MaxMaxBytes, MinLength: MaxMinLength})
	if err != nil {
		t.Fatal(err)
	}
	inputs := map[string]func(i int, alphabet, seps, guards []rune) rune{
		// One long number: the arbitrary-size decoder reads it and encodes it again.
		"one long number": func(i int, alphabet, _, _ []rune) rune { return first(alphabet, i*7) },
		// As many numbers as fit: each one shuffles the largest alphabet.
		"many numbers": func(i int, alphabet, seps, _ []rune) rune {
			if i%2 == 0 {
				return first(alphabet, i)
			}
			return first(seps, i/2)
		},
		// Padding around two guards, as Encode writes for a long minimum length.
		"guards and padding": func(i int, alphabet, _, guards []rune) rune {
			switch i {
			case 100, 5000:
				return first(guards, 0)
			}
			return first(alphabet, i*13)
		},
	}
	for name, next := range inputs {
		hash := madeUpHash(c, MaxMaxBytes, next)
		if len(hash) > MaxMaxBytes || MaxMaxBytes-len(hash) > 4 {
			t.Fatalf("%s: the input is %d bytes", name, len(hash))
		}
		start := time.Now()
		values, err := c.DecodeBig(hash)
		elapsed := time.Since(start)
		if err == nil || values != nil || !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%s: DecodeBig = %v, %v; want ErrInvalidHash", name, values, err)
		}
		if _, err := c.DecodeUint64(hash); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%s: DecodeUint64: %v", name, err)
		}
		// Far above the measured time: the test fails on a new quadratic step, not on a slow runner.
		if elapsed > 2*time.Second {
			t.Errorf("%s: decoding %d bytes took %s", name, len(hash), elapsed)
		}
		t.Logf("%s: %d bytes decoded and rejected in %s", name, len(hash), elapsed)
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

func BenchmarkDecodeAdversarial(b *testing.B) {
	c, _ := New(Config{Alphabet: bigAlphabet(), MaxBytes: MaxMaxBytes})
	hash := madeUpHash(c, MaxMaxBytes, func(i int, alphabet, _, _ []rune) rune { return first(alphabet, i*7) })
	b.Logf("input: %d bytes", len(hash))
	b.ReportAllocs()
	for b.Loop() {
		c.DecodeBig(hash)
	}
}
