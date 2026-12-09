package hashids

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// The vectors are the tests and README of hashids/hashids, run on PHP 8.5.
func TestEncodePHPVectors(t *testing.T) {
	accented := "áàãăâeéèêiíìĩoóòõôơuúùũưyýỳđ"
	custom := Config{Salt: "this is my salt", MinLength: 30, Alphabet: "xzal86grmb4jhysfoqp3we7291kuct5iv0nd"}
	tests := []struct {
		config  Config
		numbers []int64
		want    string
	}{
		// defaultParamsProvider
		{Config{}, []int64{0}, "gY"},
		{Config{}, []int64{1}, "jR"},
		{Config{}, []int64{928728}, "R8ZN0"},
		{Config{}, []int64{1, 2, 3}, "o2fXhV"},
		{Config{}, []int64{1, 0, 0}, "jRfMcP"},
		{Config{}, []int64{0, 0, 1}, "jQcMcW"},
		{Config{}, []int64{0, 0, 0}, "gYcxcr"},
		{Config{}, []int64{1000000000000}, "gLpmopgO6"},
		{Config{}, []int64{9007199254740991}, "lEW77X7g527"},
		{Config{}, []int64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}, "BrtltWt2tyt1tvt7tJt2t1tD"},
		{Config{}, []int64{10000000000, 0, 0, 0, 999999999999999}, "G6XOnGQgIpcVcXcqZ4B8Q8B9y"},
		{Config{}, []int64{9007199254740991, 9007199254740991, 9007199254740991}, "5KoLLVL49RLhYkppOplM6piwWNNANny8N"},
		{Config{}, []int64{1000000001, 1000000002, 1000000003, 1000000004, 1000000005}, "BPg3Qx5f8VrvQkS16wpmwIgj9Q4Jsr93gqx"},
		{Config{}, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}, "1wfphpilsMtNumCRFRHXIDSqT2UPcWf1hZi3s7tN"},
		// customParamsProvider
		{custom, []int64{0}, "nej1m3d5a6yn875e7gr9kbwpqol02q"},
		{custom, []int64{1}, "dw1nqdp92yrajvl9v6k3gl5mb0o8ea"},
		{custom, []int64{928728}, "onqr0bk58p642wldq14djmw21ygl39"},
		{custom, []int64{1, 2, 3}, "18apy3wlqkjvd5h1id7mn5ore2d06b"},
		{custom, []int64{1, 0, 0}, "o60edky1ng3vl9hbfavwr5pa2q8mb9"},
		{custom, []int64{0, 0, 1}, "o60edky1ng3vlqfbfp4wr5pa2q8mb9"},
		{custom, []int64{0, 0, 0}, "qek2a08gpl575efrfd7yomj9dwbr63"},
		{custom, []int64{1000000000000}, "m3d5a6yn875rae8y81a94gr9kbwpqo"},
		{custom, []int64{9007199254740991}, "1q3y98ln48w96kpo0wgk314w5mak2d"},
		{custom, []int64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}, "op7qrcdc3cgc2c0cbcrcoc5clce4d6"},
		{custom, []int64{10000000000, 0, 0, 0, 999999999999999}, "5430bd2jo0lxyfkfjfyojej5adqdy4"},
		{custom, []int64{9007199254740991, 9007199254740991, 9007199254740991}, "aa5kow86ano1pt3e1aqm239awkt9pk380w9l3q6"},
		{custom, []int64{1000000001, 1000000002, 1000000003, 1000000004, 1000000005}, "mmmykr5nuaabgwnohmml6dakt00jmo3ainnpy2mk"},
		{custom, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}, "w1hwinuwt1cbs6xwzafmhdinuotpcosrxaz0fahl"},
		// bigNumberDataProvider
		{Config{Salt: "this is my salt"}, []int64{2147483647}, "ykJWW1g"},
		{Config{Salt: "this is my salt"}, []int64{4294967295}, "j4r6j8Y"},
		{Config{Salt: "this is my salt"}, []int64{math.MaxInt64}, "jvNx4BjM5KYjv"},
		// The README of hashids/hashids
		{Config{Salt: "My Project"}, []int64{1, 2, 3}, "Z4UrtW"},
		{Config{Salt: "My Other Project"}, []int64{1, 2, 3}, "gPUasb"},
		{Config{MinLength: 10}, []int64{1}, "VolejRejNm"},
		{Config{Alphabet: "abcdefghijklmnopqrstuvwxyz"}, []int64{1, 2, 3}, "mdfphx"},
		{Config{}, []int64{5, 5, 5}, "A6t1tQ"},
		{Config{}, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "wpfLh9iwsqt0uyCEFjHM"},
		// The README of vinkla/hashids
		{Config{}, []int64{4815162342}, "9M2Zzo4"},
		// jsHashidsDataProvider
		{Config{Alphabet: accented}, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "íóuđáìàúãỳăyâôeyiôuĩ"},
		{Config{Salt: "世界", Alphabet: accented}, []int64{9007199254740991}, "óôòúỳưúoỳééưýy"},
		{Config{Alphabet: "cCsSfFhHuUiItT01"}, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "10h10i00s100t010u110C000F1000H0110I1010"},
		{Config{MinLength: 9, Alphabet: "零0一1二2三3四4五5六6七7七8八9九"}, []int64{4231}, "5三77九58三九"},
		// Run on PHP 8.5: alphabets outside the ASCII range, repeated characters, and guards
		// taken from the separators.
		{Config{Alphabet: "😀😁😂🤣😃😄😅😆😉😊😋😎😍😘🥰😗"}, []int64{1, 2, 3}, "😍😊😁😅😂😆"},
		{Config{Salt: "😀😁"}, []int64{1, 2, 3}, "9vHEuR"},
		{Config{Alphabet: "abcdefghijklmnop"}, []int64{1, 2, 3}, "ljflhe"},
		{Config{Alphabet: "abdegjklmnopqrvw"}, []int64{1, 2, 3}, "qqbmdl"},
		{Config{Salt: "abc", MinLength: 23, Alphabet: "cfhistuCFHISTU01"}, []int64{0, 1, 2}, "0101010h00C0S10h1010101"},
	}
	for _, tt := range tests {
		c, err := New(tt.config)
		if err != nil {
			t.Fatalf("New(%v): %v", tt.config, err)
		}
		got, err := c.Encode(tt.numbers...)
		if err != nil {
			t.Fatalf("Encode(%v): %v", tt.numbers, err)
		}
		if got != tt.want {
			t.Errorf("Encode(%v) with %v = %q, want %q", tt.numbers, tt.config, got, tt.want)
			continue
		}
		back, err := c.Decode(got)
		if err != nil {
			t.Errorf("Decode(%q): %v", got, err)
			continue
		}
		if len(back) != len(tt.numbers) {
			t.Errorf("Decode(%q) = %v, want %v", got, back, tt.numbers)
			continue
		}
		for i := range back {
			if back[i] != tt.numbers[i] {
				t.Errorf("Decode(%q) = %v, want %v", got, back, tt.numbers)
				break
			}
		}
	}
}

func TestEncodeUint64Vectors(t *testing.T) {
	c, err := New(Config{Salt: "this is my salt"})
	if err != nil {
		t.Fatal(err)
	}
	// bigNumberDataProvider's last row.
	got, err := c.EncodeUint64(math.MaxUint64)
	if err != nil || got != "zXVjmzBamYlqX" {
		t.Fatalf("EncodeUint64(MaxUint64) = %q, %v", got, err)
	}
	back, err := c.DecodeUint64(got)
	if err != nil || len(back) != 1 || back[0] != math.MaxUint64 {
		t.Fatalf("DecodeUint64(%q) = %v, %v", got, back, err)
	}
	for name, decode := range map[string]func(string) error{
		"Decode":   func(h string) error { _, err := c.Decode(h); return err },
		"DecodeID": func(h string) error { _, err := c.DecodeID(h); return err },
	} {
		if err := decode(got); !errors.Is(err, ErrOutOfRange) || !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%s of a number above MaxInt64: %v", name, err)
		}
	}
}

// PHP picks the separator of a number above PHP_INT_MAX with its native % operator, which turns
// the number into PHP_INT_MAX: vinkla/hashids#193.
func TestSeparatorAboveMaxInt64(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		numbers []uint64
		want    string
	}{
		{[]uint64{math.MaxUint64, 1}, "BEpR8m5g8V6WES7"},
		{[]uint64{math.MaxUint64, 2}, "DErJYo5RYX8gESB"},
		{[]uint64{1 << 63, 2}, "vZ1QMAnvlOonjCW"},
		{[]uint64{1 << 63, 1}, "r912Gwjo8KRjYU8"},
		{[]uint64{math.MaxInt64, 1}, "qZ1QEvgn7JYgZC8"},
	} {
		got, err := c.EncodeUint64(tt.numbers...)
		if err != nil || got != tt.want {
			t.Errorf("EncodeUint64(%v) = %q, %v; want %q", tt.numbers, got, err, tt.want)
		}
	}

	// Only a valid hash reports a number out of range. Changing the separator invalidates it.
	_, err = c.Decode("r912Gwjo8KRjYU8")
	if !errors.Is(err, ErrOutOfRange) || !errors.Is(err, ErrInvalidHash) {
		t.Errorf("Decode of a valid hash above MaxInt64: %v", err)
	}
	_, err = c.Decode("r912Gwjo8KRjYc8")
	if !errors.Is(err, ErrInvalidHash) || errors.Is(err, ErrOutOfRange) || errors.Is(err, ErrTooLong) {
		t.Errorf("Decode of a hash with a changed separator: %v", err)
	}
}

func TestEncodeBig(t *testing.T) {
	c, err := New(Config{Salt: "this is my salt"})
	if err != nil {
		t.Fatal(err)
	}
	pow := func(e uint) *big.Int { return new(big.Int).Lsh(big.NewInt(1), e) }
	threshold := new(big.Int).Sub(pow(1024), pow(970))

	// PHP turns a number above PHP_INT_MAX into PHP_INT_MAX for the separator, until the number
	// no longer fits a float: then it gives 0, which selects the first separator.
	one, err := c.Encode(1)
	if err != nil {
		t.Fatal(err)
	}
	separator := func(value *big.Int) rune {
		t.Helper()
		hash, err := c.EncodeBig(value, big.NewInt(1))
		if err != nil {
			t.Fatal(err)
		}
		// The hash ends with the separator and the digits of 1.
		runes := []rune(hash)
		return runes[len(runes)-len([]rune(one))]
	}
	if got := separator(new(big.Int).Sub(threshold, big.NewInt(1))); got != 'T' {
		t.Errorf("separator below the float range = %q, want 'T'", got)
	}
	for _, value := range []*big.Int{threshold, new(big.Int).Add(threshold, big.NewInt(1)), pow(1100)} {
		if got := separator(value); got != c.seps[0] {
			t.Errorf("separator at or above the float range = %q, want %q", got, c.seps[0])
		}
	}

	huge := pow(130)
	got, err := c.EncodeBig(huge, big.NewInt(1))
	if err != nil || got != "mMzqaybkLXpajNDk5gK8prxvETj" {
		t.Fatalf("EncodeBig(2^130, 1) = %q, %v", got, err)
	}
	back, err := c.DecodeBig(got)
	if err != nil || len(back) != 2 || back[0].Cmp(huge) != 0 || back[1].Sign() != 1 {
		t.Fatalf("DecodeBig(%q) = %v, %v", got, back, err)
	}
	if _, err := c.DecodeUint64(got); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("DecodeUint64 of a number above uint64: %v", err)
	}
	for _, value := range []*big.Int{big.NewInt(-1), nil} {
		if _, err := c.EncodeBig(value); !errors.Is(err, ErrInvalidNumber) {
			t.Errorf("EncodeBig(%v): %v", value, err)
		}
	}
}

func TestHexPHPVectors(t *testing.T) {
	custom := Config{Salt: "this is my salt", MinLength: 30, Alphabet: "xzal86grmb4jhysfoqp3we7291kuct5iv0nd"}
	tests := []struct {
		config Config
		hex    string
		want   string
	}{
		// defaultParamsHexProvider
		{Config{}, "deadbeef", "wpVL4j9g"},
		{Config{}, "abcdef123456", "kmP69lB3xv"},
		{Config{}, "ABCDDD6666DDEEEEEEEEE", "47JWg0kv4VU0G2KBO2"},
		{Config{}, "507f1f77bcf86cd799439011", "y42LW46J9luq3Xq9XMly"},
		{Config{}, "f00000fddddddeeeee4444444ababab", "m1rO8xBQNquXmLvmO65BUO9KQmj"},
		{Config{}, "abcdef123456abcdef123456abcdef123456", "wBlnMA23NLIQDgw7XxErc2mlNyAjpw"},
		{Config{}, "f000000000000000000000000000000000000000000000000000f", "VwLAoD9BqlT7xn4ZnBXJFmGZ51ZqrBhqrymEyvYLIP199"},
		{Config{}, "fffffffffffffffffffffffffffffffffffffffffffffffffffff", "nBrz1rYyV0C0XKNXxB54fWN0yNvVjlip7127Jo3ri0Pqw"},
		// customParamsHexProvider
		{custom, "deadbeef", "0dbq3jwa8p4b3gk6gb8bv21goerm96"},
		{custom, "abcdef123456", "190obdnk4j02pajjdande7aqj628mr"},
		{custom, "ABCDDD6666DDEEEEEEEEE", "a1nvl5d9m3yo8pj1fqag8p9pqw4dyl"},
		{custom, "507f1f77bcf86cd799439011", "1nvlml93k3066oas3l9lr1wn1k67dy"},
		{custom, "f00000fddddddeeeee4444444ababab", "mgyband33ye3c6jj16yq1jayh6krqjbo"},
		{custom, "abcdef123456abcdef123456abcdef123456", "9mnwgllqg1q2tdo63yya35a9ukgl6bbn6qn8"},
		{custom, "f000000000000000000000000000000000000000000000000000f", "edjrkn9m6o69s0ewnq5lqanqsmk6loayorlohwd963r53e63xmml29"},
		{custom, "fffffffffffffffffffffffffffffffffffffffffffffffffffff", "grekpy53r2pjxwyjkl9aw0k3t5la1b8d5r1ex9bgeqmy93eata0eq0"},
		// Leading zeros survive, also across the 12-character chunk boundary (run on PHP 8.5).
		{Config{}, "0000", "35Zp"},
		{Config{}, "0000000000000", "R06yBJyQMEh7"},
		{Config{}, "ffffffffffff", "wOmk1mEL8z"},
		{Config{}, "fffffffffffff", "9lQ2WQpZ7oCE"},
	}
	for _, tt := range tests {
		c, err := New(tt.config)
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.EncodeHex(tt.hex)
		if err != nil || got != tt.want {
			t.Errorf("EncodeHex(%q) with %v = %q, %v; want %q", tt.hex, tt.config, got, err, tt.want)
			continue
		}
		// PHP's test compares against strtolower($hex).
		back, err := c.DecodeHex(got)
		if err != nil || back != strings.ToLower(tt.hex) {
			t.Errorf("DecodeHex(%q) = %q, %v; want %q", got, back, err, strings.ToLower(tt.hex))
		}
	}
}

// Unlike PHP, DecodeHex accepts a string only when EncodeHex would give it back for the hex it
// returns. PHP returns the number's hexadecimal digits without their first, whatever the hash.
func TestDecodeHexIsStrict(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		numbers []int64
		hash    string
	}{
		{[]int64{0}, "gY"},
		{[]int64{1}, "jR"},
		{[]int64{5}, "nR"},
		{[]int64{47}, "lY5"},
		{[]int64{31, 31}, "Ewi5"},
	} {
		hash, err := c.Encode(tt.numbers...)
		if err != nil || hash != tt.hash {
			t.Fatalf("Encode(%v) = %q, %v; want %q", tt.numbers, hash, err, tt.hash)
		}
		if got, err := c.DecodeHex(hash); !errors.Is(err, ErrInvalidHash) || got != "" {
			t.Errorf("DecodeHex(%q) = %q, %v; want ErrInvalidHash", hash, got, err)
		}
	}
	// A number above PHP_INT_MAX reaches PHP's dechex() as a string and throws TypeError. In Go
	// every hash that didn't come from EncodeHex is refused alike; nothing throws.
	bigHash, err := c.EncodeUint64(math.MaxUint64)
	if err != nil {
		t.Fatal(err)
	}
	wideHash, err := c.EncodeBig(new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		t.Fatal(err)
	}
	for _, hash := range []string{bigHash, wideHash} {
		if got, err := c.DecodeHex(hash); !errors.Is(err, ErrInvalidHash) || got != "" {
			t.Errorf("DecodeHex(%q) = %q, %v; want ErrInvalidHash", hash, got, err)
		}
	}
	// A number's digits can be a chunk of EncodeHex: 31 is 0x1f, which encodes the hex "f".
	for _, tt := range []struct{ hex, hash string }{{"f", "XW"}, {"ff", "wRz"}, {"0", "BX"}, {"00", "x6J"}} {
		if got, err := c.EncodeHex(tt.hex); err != nil || got != tt.hash {
			t.Errorf("EncodeHex(%q) = %q, %v; want %q", tt.hex, got, err, tt.hash)
			continue
		}
		if got, err := c.DecodeHex(tt.hash); err != nil || got != tt.hex {
			t.Errorf("DecodeHex(%q) = %q, %v; want %q", tt.hash, got, err, tt.hex)
		}
	}
	if _, err := c.EncodeHex(""); !errors.Is(err, ErrInvalidHex) {
		t.Errorf("EncodeHex(\"\"): %v", err)
	}
	for _, hex := range []string{"z", "0x1", "deadbeef ", " deadbeef", "0x", "g", "12 4", "١٢", "\xff"} {
		if _, err := c.EncodeHex(hex); !errors.Is(err, ErrInvalidHex) {
			t.Errorf("EncodeHex(%q): %v", hex, err)
		}
	}
}

func TestDecodeRejectsInvalidHashes(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, hash := range []string{
		// PHP trims these and decodes "  jR  " to [1].
		"  jR  ", "jR\n", "\tjR\x00\x0b", "jR ", " jR",
		// PHP gives [] for each of these.
		"", " ", "j R", "f", "g", "hgY", "xgY", "gYjR", "axgY", "a", "ab", "aba", "abcd",
		"jR\x80", "jR\xff", "jé", "j!", "jR!", "JR", "j", "jj", "1LLb3b4ck",
	} {
		if got, err := c.Decode(hash); !errors.Is(err, ErrInvalidHash) || got != nil {
			t.Errorf("Decode(%q) = %v, %v; want ErrInvalidHash", hash, got, err)
		}
	}
	// A leading zero digit is another spelling of a number, which Encode never writes.
	for _, hash := range []string{"ggY", "gggY", "jggY"} {
		if _, err := c.Decode(hash); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("Decode(%q): %v", hash, err)
		}
	}
	if got, err := c.Decode("zgY"); err != nil || len(got) != 1 || got[0] != 1114 {
		t.Fatalf(`Decode("zgY") = %v, %v`, got, err)
	}
}

// A decode error may be logged, so it must not carry the hash a client sent.
func TestDecodeErrorsOmitTheHash(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	const hash = "jRk5l5mOnRxQz1"
	for name, decode := range map[string]func() error{
		"Decode":       func() error { _, err := c.Decode(hash); return err },
		"DecodeUint64": func() error { _, err := c.DecodeUint64(hash); return err },
		"DecodeBig":    func() error { _, err := c.DecodeBig(hash); return err },
		"DecodeID":     func() error { _, err := c.DecodeID(hash); return err },
		"DecodeHex":    func() error { _, err := c.DecodeHex(hash); return err },
	} {
		if err := decode(); !errors.Is(err, ErrInvalidHash) || strings.Contains(err.Error(), hash) {
			t.Errorf("%s: %v", name, err)
		}
	}
	long := hash + strings.Repeat("k", 5000)
	if _, err := c.Decode(long); !errors.Is(err, ErrTooLong) || strings.Contains(err.Error(), "kk") {
		t.Errorf("Decode of a hash beyond MaxBytes: %v", err)
	}
}

// The three encoders give the same hash or the same error, and the three decoders the same
// numbers or the same error. The byte limit is the place to look: the arbitrary-size encoder
// refuses by a lower bound on the hash's length, and a bound that counted a digit twice made it
// reject a hash of exactly MaxBytes that the other encoders returned.
func TestEncodersAndDecodersAgree(t *testing.T) {
	rng := rand.New(rand.NewPCG(2026, 12))
	for _, maxBytes := range []int{1, 2, 5, 8, 9, 12, 13, 40, 100, 257, DefaultMaxBytes, MaxMaxBytes} {
		c, err := New(Config{MaxBytes: maxBytes, MinLength: min(3, maxBytes)})
		if err != nil {
			t.Fatal(err)
		}
		for range 400 {
			list := make([]uint64, 1+rng.IntN(12))
			for i := range list {
				// Small numbers, numbers near the 64-bit limit and anything between.
				switch rng.IntN(4) {
				case 0:
					list[i] = uint64(rng.IntN(1000))
				case 1:
					list[i] = math.MaxUint64 - uint64(rng.IntN(1000))
				default:
					list[i] = rng.Uint64() >> rng.IntN(64)
				}
			}
			wide := make([]*big.Int, len(list))
			for i, n := range list {
				wide[i] = new(big.Int).SetUint64(n)
			}
			fast, fastErr := c.EncodeUint64(list...)
			slow, slowErr := c.EncodeBig(wide...)
			if (fastErr == nil) != (slowErr == nil) || fast != slow {
				t.Fatalf("MaxBytes %d, %v: EncodeUint64 = %q, %v; EncodeBig = %q, %v",
					maxBytes, list, fast, fastErr, slow, slowErr)
			}
			if fastErr != nil {
				if !errors.Is(fastErr, ErrTooLong) {
					t.Fatalf("MaxBytes %d, %v: %v", maxBytes, list, fastErr)
				}
				continue
			}
			fromBig, bigErr := c.DecodeBig(fast)
			if bigErr != nil || !slices.EqualFunc(fromBig, wide, func(a, b *big.Int) bool { return a.Cmp(b) == 0 }) {
				t.Fatalf("MaxBytes %d: DecodeBig(%q) = %v, %v; want %v", maxBytes, fast, fromBig, bigErr, list)
			}
			fromFast, fastErr := c.DecodeUint64(fast)
			if fastErr != nil || !slices.Equal(fromFast, list) {
				t.Fatalf("MaxBytes %d: DecodeUint64(%q) = %v, %v; want %v", maxBytes, fast, fromFast, fastErr, list)
			}
		}
	}
}

func TestByteLimitRegression(t *testing.T) {
	c, err := New(Config{MaxBytes: 8})
	if err != nil {
		t.Fatal(err)
	}
	// Eight-character hashes that fill MaxBytes exactly.
	for _, tt := range []struct {
		numbers []uint64
		want    string
	}{
		{[]uint64{31, 31, 31, 31}, "3NiziZil"},
		{[]uint64{32, 32, 32, 32}, "7GsNsDsG"},
	} {
		if got, err := c.EncodeUint64(tt.numbers...); err != nil || got != tt.want {
			t.Fatalf("EncodeUint64(%v) = %q, %v; want %q", tt.numbers, got, err, tt.want)
		}
		wide := make([]*big.Int, len(tt.numbers))
		ints := make([]int64, len(tt.numbers))
		for i, n := range tt.numbers {
			wide[i], ints[i] = new(big.Int).SetUint64(n), int64(n)
		}
		if got, err := c.EncodeBig(wide...); err != nil || got != tt.want {
			t.Errorf("EncodeBig(%v) = %q, %v; want %q", tt.numbers, got, err, tt.want)
		}
		if got, err := c.Encode(ints...); err != nil || got != tt.want {
			t.Errorf("Encode(%v) = %q, %v; want %q", ints, got, err, tt.want)
		}
		for name, decode := range map[string]func(string) error{
			"Decode":       func(h string) error { _, err := c.Decode(h); return err },
			"DecodeUint64": func(h string) error { _, err := c.DecodeUint64(h); return err },
			"DecodeBig":    func(h string) error { _, err := c.DecodeBig(h); return err },
		} {
			if err := decode(tt.want); err != nil {
				t.Errorf("%s(%q): %v", name, tt.want, err)
			}
		}
	}
}

// Hashes that no encoder writes are refused before any work: one shorter than MinLength and one
// whose first character the codec doesn't know.
func TestDecodeRejectsEarly(t *testing.T) {
	c, err := New(Config{MinLength: MaxMinLength})
	if err != nil {
		t.Fatal(err)
	}
	for _, hash := range []string{"jR", "VolejRejNm", "éR", "\xffR"} {
		if _, err := c.Decode(hash); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("Decode(%q): %v; want ErrInvalidHash", hash, err)
		}
	}
}

// bigDigits is where a number becomes digits. It divides the limbs itself, so it is checked
// against math/big, one division per digit, around every boundary a limb and a group have.
func TestBigDigits(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	one := big.NewInt(1)
	slowDigits := func(value, base *big.Int) []int32 {
		v, remainder := new(big.Int).Set(value), new(big.Int)
		var out []int32
		for {
			v.QuoRem(v, base, remainder)
			out = append(out, int32(remainder.Uint64()))
			if v.Sign() == 0 {
				return out
			}
		}
	}
	for _, length := range []int64{2, 16, 36, 54, 94, 166, 255, 256} {
		base := big.NewInt(length)
		// 0, 1 and every power of the base, with the numbers on either side of it.
		values := []*big.Int{big.NewInt(0), big.NewInt(1)}
		for k := int64(1); k <= 128; k++ {
			power := new(big.Int).Exp(base, big.NewInt(k), nil)
			values = append(values, new(big.Int).Sub(power, one), power, new(big.Int).Add(power, one))
		}
		for range 40 {
			value := new(big.Int)
			for range 1 + rng.IntN(24) {
				value.Lsh(value, 64)
				value.Or(value, new(big.Int).SetUint64(rng.Uint64()))
			}
			values = append(values, value)
		}
		var out []int32
		for _, value := range values {
			out = bigDigits(value, base, out)
			if want := slowDigits(value, base); !slices.Equal(out, want) {
				t.Fatalf("base %d, a %d-bit number: %d digits, want %d", length, value.BitLen(), len(out), len(want))
			}
		}
	}
}

// PHP takes a numeric string as a number. Go has no string overload: the digit string is parsed
// first, and a decimal with a leading zero is still a decimal.
func TestDigitStringsAreParsedAsDecimal(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		digits string
		number int64
	}{{"123", 123}, {"00123", 123}, {"0", 0}} {
		n, ok := new(big.Int).SetString(tt.digits, 10)
		if !ok {
			t.Fatalf("%q doesn't parse", tt.digits)
		}
		got, err := c.EncodeBig(n)
		if err != nil {
			t.Fatal(err)
		}
		if want, _ := c.Encode(tt.number); got != want {
			t.Errorf("EncodeBig(SetString(%q)) = %q; Encode(%d) gives %q", tt.digits, got, tt.number, want)
		}
	}
}

// The guard before BitLen counts the bytes of a native word: eight on a 64-bit platform and four
// on a 32-bit one, where the same number takes twice the words. A guard that assumed eight
// refused valid hashes on 386. Checked with every width, so the test needs no 386 host.
func TestWordCountGuard(t *testing.T) {
	// The longest number the ASCII alphabet encodes to 4096 bytes: 4094 digits of at most 7 bits.
	words := (4094*7 + 63) / 64
	for _, wordBytes := range []int{8, 4, 2} {
		if wordsTooMany(words, 4096, wordBytes) {
			t.Errorf("with %d-byte words, %d words are refused for a budget of 4096", wordBytes, words)
		}
		for _, past := range []int{4096/wordBytes + 2, 4096/wordBytes + 3} {
			if !wordsTooMany(past, 4096, wordBytes) {
				t.Errorf("with %d-byte words, %d words are accepted for a budget of 4096", wordBytes, past)
			}
		}
	}
}
