package hashids

import (
	"math"
	"math/big"
	"math/bits"
	"strconv"
)

// shuffled is PHP's protected shuffle($alphabet, $salt): a Fisher-Yates pass that the salt
// drives. It returns alphabet itself when the salt is empty.
func shuffled(alphabet, salt []rune) []rune {
	if len(salt) == 0 {
		return alphabet
	}
	result := append([]rune(nil), alphabet...)
	shuffle(result, salt)
	return result
}

// shuffle is the pass itself. It shuffles alphabet in place; salt must not overlap alphabet.
func shuffle(alphabet, salt []rune) {
	if len(salt) == 0 {
		return
	}
	for i, v, p := len(alphabet)-1, 0, 0; i > 0; i-- {
		p += int(salt[v])
		j := (int(salt[v]) + v + p) % i
		alphabet[i], alphabet[j] = alphabet[j], alphabet[i]
		v = (v + 1) % len(salt)
	}
}

// chain is the shuffle Encode and Decode run before each number: PHP's
// shuffle($alphabet, mb_substr($lottery . $this->salt . $alphabet, 0, mb_strlen($alphabet))).
// It shuffles alphabet in place, using prefix as scratch of the same length.
func (c *Codec) chain(alphabet, prefix []rune, lottery rune) {
	prefix[0] = lottery
	n := copy(prefix[1:], c.salt)
	copy(prefix[1+n:], alphabet)
	shuffle(alphabet, prefix)
}

// positions fills pos with each digit's position in the shuffled alphabet; c.code maps a digit
// to its index in pos.
func (c *Codec) positions(alphabet []rune, pos []int32) {
	for i, r := range alphabet {
		pos[c.code(r)] = int32(i)
	}
}

// bigDigits returns the digits of value in base, the last digit first: PHP's protected
// hash($input, $alphabet) before the digits are spelled. It reuses out's space and leaves value
// alone.
//
// math/big has no division by a small number: [big.Int.QuoRem] allocates the quotient and walks
// all of it for every digit. The limbs are divided directly instead, base^k at a time.
func bigDigits(value, base *big.Int, out []int32) []int32 {
	out = out[:0]
	b := base.Uint64()
	if value.Sign() == 0 {
		return append(out, 0)
	}
	// Copy the native words into 64-bit limbs without making a second copy as bytes.
	var small [1]uint64
	words := value.Bits()
	wordCount := 64 / strconv.IntSize
	count := (len(words) + wordCount - 1) / wordCount
	limbs := small[:]
	if count > len(small) {
		limbs = make([]uint64, count)
	}
	for i, word := range words {
		limbs[i/wordCount] |= uint64(word) << ((i % wordCount) * strconv.IntSize)
	}
	// The largest power of base below 2^64: k digits per pass over the limbs.
	divisor, k := b, 1
	for divisor <= math.MaxUint64/b {
		divisor *= b
		k++
	}
	for {
		var rest uint64
		for i := len(limbs) - 1; i >= 0; i-- {
			quotient, remainder := bits.Div64(rest, limbs[i], divisor)
			limbs[i], rest = quotient, remainder
		}
		for len(limbs) > 0 && limbs[len(limbs)-1] == 0 {
			limbs = limbs[:len(limbs)-1]
		}
		if len(limbs) == 0 {
			// The last group: its digits, not the ones in front of the number.
			for rest > 0 {
				out = append(out, int32(rest%b))
				rest /= b
			}
			return out
		}
		for range k {
			out = append(out, int32(rest%b))
			rest /= b
		}
	}
}

// spellValue is PHP's protected unhash($input, $alphabet): the number the digits spell in base,
// where position gives a digit's place in the alphabet.
func spellValue(digits []rune, base *big.Int, position func(rune) int) *big.Int {
	value, digit := new(big.Int), new(big.Int)
	for _, r := range digits {
		value.Mul(value, base)
		value.Add(value, digit.SetInt64(int64(position(r))))
	}
	return value
}
