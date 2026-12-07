//go:build unix

package hashids

import (
	"errors"
	"math/big"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

// Decode reads untrusted input, so its work is bounded by Config.MaxBytes, whatever the input.
// Two shapes cost the most, and the test runs both through every decoder, at the default limit
// and at the largest, on the alphabet with the most digits and on the one with the widest
// characters: one long number, whose digits are converted one by one, and as many numbers as
// fit, each with its own alphabet shuffle.
func TestDecodeWorkIsBounded(t *testing.T) {
	alphabets := []struct{ name, chars string }{
		{"ASCII", asciiAlphabet()},
		{"three-byte", wideAlphabet()},
	}
	for _, limit := range []int{DefaultMaxBytes, MaxMaxBytes} {
		for _, alphabet := range alphabets {
			c, err := New(Config{Alphabet: alphabet.chars, MaxBytes: limit, MinLength: min(limit, MaxMinLength)})
			if err != nil {
				t.Fatal(err)
			}
			width := utf8.RuneLen(c.alphabet[0])
			long, number := longestHash(t, c, c.maxBytes/width-1, width)
			list, count := longestList(t, c, width)
			zeros := make([]*big.Int, count)
			for i := range zeros {
				zeros[i] = big.NewInt(0)
			}
			inputs := []struct {
				name    string
				hash    string
				numbers []*big.Int // what a valid hash holds; nil when it is invalid
				one     bool       // DecodeID answers ErrOutOfRange instead of ErrInvalidHash
			}{
				{"the longest valid hash", long, []*big.Int{number}, true},
				{"the same, damaged", damaged(t, c, long, width), nil, false},
				{"a hash with the most numbers", list, zeros, false},
				{"the same, damaged", damaged(t, c, list, width), nil, false},
				{"small numbers, made up", madeUpHash(c, func(i int, alphabet, seps, _ []rune) rune {
					if i%2 == 0 {
						return first(alphabet, i)
					}
					return first(seps, i/2)
				}), nil, false},
				{"padding around two guards", madeUpHash(c, func(i int, alphabet, _, guards []rune) rune {
					switch i {
					case 100, 5000:
						return first(guards, 0)
					}
					return first(alphabet, i*13)
				}), nil, false},
			}
			for _, in := range inputs {
				start := cpuTime(t)
				values, err := c.DecodeBig(in.hash)
				elapsed := cpuTime(t) - start
				if in.numbers == nil {
					if err == nil || values != nil || !errors.Is(err, ErrInvalidHash) {
						t.Errorf("%d bytes, %s, %s: DecodeBig = %d values, %v; want ErrInvalidHash", limit, alphabet.name, in.name, len(values), err)
					}
				} else if err != nil || !sameNumbers(values, in.numbers) {
					t.Errorf("%d bytes, %s, %s: DecodeBig = %d values, %v; want the %d numbers back", limit, alphabet.name, in.name, len(values), err, len(in.numbers))
				}
				// DecodeID goes through the uint64 decoder first, then DecodeBig.
				start = cpuTime(t)
				_, err = c.DecodeID(in.hash)
				idElapsed := cpuTime(t) - start
				switch {
				case in.one && !errors.Is(err, ErrOutOfRange):
					t.Errorf("%d bytes, %s, %s: DecodeID = %v; want ErrOutOfRange", limit, alphabet.name, in.name, err)
				case !in.one && !errors.Is(err, ErrInvalidHash):
					t.Errorf("%d bytes, %s, %s: DecodeID = %v; want ErrInvalidHash", limit, alphabet.name, in.name, err)
				}
				// The limits are 1 s of CPU time for DecodeBig and 2 s for DecodeID, far above the
				// 30 ms measured: the test fails on a new step in the algorithm's growth, not on a
				// slow or busy runner.
				if elapsed > time.Second || idElapsed > 2*time.Second {
					t.Errorf("%d bytes, %s, %s: DecodeBig used %s of CPU time and DecodeID %s", limit, alphabet.name, in.name, elapsed, idElapsed)
				}
				t.Logf("MaxBytes %d, %s, %s: %d bytes used DecodeBig %s, DecodeID %s of CPU time", limit, alphabet.name, in.name, len(in.hash), elapsed, idElapsed)
			}
		}
	}
}

// cpuTime is the CPU time the test process has used. It is measured instead of the wall clock,
// because a busy machine can pause a process for seconds without the work growing.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	return timeval(usage.Utime) + timeval(usage.Stime)
}

func timeval(tv syscall.Timeval) time.Duration {
	return time.Duration(tv.Sec)*time.Second + time.Duration(tv.Usec)*time.Microsecond
}
