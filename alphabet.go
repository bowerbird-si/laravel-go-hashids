package hashids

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
