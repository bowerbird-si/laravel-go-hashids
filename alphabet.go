package hashids

import "math/big"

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

// bigDigits returns the digits of value in base, the last digit first, and leaves value alone:
// PHP's protected hash($input, $alphabet) before the digits are spelled. It reuses out's space.
func bigDigits(value, base *big.Int, out []int32) []int32 {
	v, remainder := new(big.Int), new(big.Int)
	v.Set(value)
	out = out[:0]
	for {
		v.QuoRem(v, base, remainder)
		out = append(out, int32(remainder.Uint64()))
		if v.Sign() == 0 {
			return out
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
