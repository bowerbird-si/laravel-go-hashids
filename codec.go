package hashids

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Encode encodes numbers into one hash: PHP's encode(...$numbers).
//
//	h, _ := hashids.New(hashids.Config{Salt: "my project"})
//	hash, err := h.Encode(1, 2, 3)
//
// An empty call returns ErrNoNumbers and a negative number returns ErrInvalidNumber; PHP returns
// "" for both. A hash longer than Config.MaxBytes returns ErrTooLong.
func (c *Codec) Encode(numbers ...int64) (string, error) {
	if !c.ready() {
		return "", ErrInvalidOption
	}
	for _, n := range numbers {
		if n < 0 {
			return "", fmt.Errorf("%w: %d", ErrInvalidNumber, n)
		}
	}
	return encode(c, numbers)
}

// EncodeUint64 is Encode for numbers up to math.MaxUint64, which PHP takes as digit strings.
func (c *Codec) EncodeUint64(numbers ...uint64) (string, error) {
	return encode(c, numbers)
}

// EncodeBig is Encode for numbers of any size, which PHP takes as digit strings for BCMath or
// GMP. The values are not modified.
func (c *Codec) EncodeBig(numbers ...*big.Int) (string, error) {
	return encodeBig(c, numbers)
}

// encode is Encode for either 64-bit integer type. Every number must be non-negative.
func encode[T int64 | uint64](c *Codec, numbers []T) (string, error) {
	if !c.ready() {
		return "", ErrInvalidOption
	}
	if len(numbers) == 0 {
		return "", ErrNoNumbers
	}
	// After the lottery character, every number adds a digit and all but the last a separator.
	if 2*len(numbers)-1 > c.maxBytes {
		return "", ErrTooLong
	}

	base := uint64(len(c.alphabet))
	var sum uint64
	for i, n := range numbers {
		sum += uint64(n) % uint64(i+100)
	}
	lotteryIndex := sum % base

	alphabet := append([]rune(nil), c.alphabet...)
	prefix := make([]rune, len(alphabet))
	lottery := alphabet[lotteryIndex]

	var b strings.Builder
	b.WriteRune(lottery)
	count := 1
	var digits [64]int32
	for i, n := range numbers {
		c.chain(alphabet, prefix, lottery)
		v := uint64(n)
		p := len(digits)
		for {
			p--
			digits[p] = int32(v % base)
			v /= base
			if v == 0 {
				break
			}
		}
		for _, d := range digits[p:] {
			b.WriteRune(alphabet[d])
		}
		count += len(digits) - p
		if i+1 < len(numbers) {
			// PHP picks the separator with its native % operator (Hashids.php:114).
			divisor := uint64(int(alphabet[digits[p]]) + i)
			b.WriteRune(c.seps[phpRemainder(uint64(n), divisor)%uint64(len(c.seps))])
			count++
			if b.Len() > c.maxBytes {
				return "", ErrTooLong
			}
		}
	}
	if b.Len() > c.maxBytes {
		return "", ErrTooLong
	}
	if count >= c.minLength {
		return b.String(), nil
	}
	return c.pad([]rune(b.String()), alphabet, sum), nil
}

// encodeBig is EncodeBig; every value must be non-nil and non-negative.
func encodeBig(c *Codec, numbers []*big.Int) (string, error) {
	if !c.ready() {
		return "", ErrInvalidOption
	}
	if len(numbers) == 0 {
		return "", ErrNoNumbers
	}
	for i, n := range numbers {
		if n == nil || n.Sign() < 0 {
			return "", fmt.Errorf("%w: number %d", ErrInvalidNumber, i)
		}
	}
	// A lower bound on the hash's length in characters, so an oversized input is refused before
	// any work: every number takes at least one digit, a digit holds at most 8 bits because an
	// alphabet has at most 256 characters, every number but the last adds a separator, and the
	// lottery character is one more. Each number is checked against what is left of the budget,
	// so that a long list can't wrap the sum.
	budget := c.maxBytes
	for _, n := range numbers {
		// The word count comes first: BitLen returns an int, which a number with more bits than
		// an int can count would overflow on a 32-bit platform.
		if wordsTooMany(len(n.Bits()), budget, strconv.IntSize/8) {
			return "", ErrTooLong
		}
		cost := 2
		if bits := n.BitLen(); bits > 1 {
			cost += (bits - 1) / 8
		}
		if cost > budget {
			return "", ErrTooLong
		}
		budget -= cost
	}

	base := new(big.Int).SetInt64(int64(len(c.alphabet)))
	term := new(big.Int)
	// Each n % (i + 100) is below i + 100, and there are fewer than MaxMaxBytes numbers, so the
	// sum fits uint64.
	var sum uint64
	for i, n := range numbers {
		sum += term.Rem(n, big.NewInt(int64(i+100))).Uint64()
	}
	lotteryIndex := sum % uint64(len(c.alphabet))

	alphabet := append([]rune(nil), c.alphabet...)
	prefix := make([]rune, len(alphabet))
	lottery := alphabet[lotteryIndex]

	var b strings.Builder
	b.WriteRune(lottery)
	count := 1
	var digits []int32
	for i, n := range numbers {
		c.chain(alphabet, prefix, lottery)
		digits = bigDigits(n, base, digits)
		for j := len(digits) - 1; j >= 0; j-- {
			b.WriteRune(alphabet[digits[j]])
		}
		count += len(digits)
		if i+1 < len(numbers) {
			divisor := uint64(int(alphabet[digits[len(digits)-1]]) + i)
			b.WriteRune(c.seps[phpRemainderBig(n, divisor)%uint64(len(c.seps))])
			count++
			if b.Len() > c.maxBytes {
				return "", ErrTooLong
			}
		}
	}
	if b.Len() > c.maxBytes {
		return "", ErrTooLong
	}
	if count >= c.minLength {
		return b.String(), nil
	}
	return c.pad([]rune(b.String()), alphabet, sum), nil
}

// pad adds PHP's guards and padding to hash, which holds fewer than Config.MinLength characters.
// alphabet is the alphabet after the last number's shuffle.
func (c *Codec) pad(hash []rune, alphabet []rune, sum uint64) string {
	guards := uint64(len(c.guards))
	if len(hash) < c.minLength {
		index := (sum + uint64(hash[0])) % guards
		hash = append([]rune{c.guards[index]}, hash...)
		if len(hash) < c.minLength {
			index = (sum + uint64(hash[2])) % guards
			hash = append(hash, c.guards[index])
		}
	}
	half := len(alphabet) / 2
	for len(hash) < c.minLength {
		alphabet = shuffled(alphabet, alphabet)
		padded := make([]rune, 0, len(alphabet)+len(hash))
		padded = append(padded, alphabet[half:]...)
		padded = append(padded, hash...)
		padded = append(padded, alphabet[:half]...)
		hash = padded
		if excess := len(hash) - c.minLength; excess > 0 {
			hash = hash[excess/2 : excess/2+c.minLength]
		}
	}
	return string(hash)
}

// Decode decodes a hash into its numbers: PHP's decode($hash).
//
// A hash decodes only when this Codec would produce exactly that string for the numbers in it:
// whitespace around it makes it invalid, and so does most damage. That says nothing about the
// number. A changed character can be the valid hash of another number (`4w` is 40 and `xw` is
// 23 with the salt "My Project"), a Codec with another MinLength accepts a hash only when its
// own spelling of the number is the same, and a hash of a connection with other settings can
// decode to another number, or the same one (`qx2` is 52 without a salt and 535 with the salt
// "My Project"). Decode with the connection that made the hash, and authorise the record as for
// any id. Every error a built Codec returns for a hash matches ErrInvalidHash; on a nil or zero
// Codec the method answers ErrInvalidOption. A number above math.MaxInt64 matches
// ErrOutOfRange too; use DecodeUint64 or DecodeBig for those.
func (c *Codec) Decode(hash string) ([]int64, error) {
	values, err := c.DecodeUint64(hash)
	if err != nil {
		return nil, err
	}
	if err := signedRange(values); err != nil {
		return nil, err
	}
	numbers := make([]int64, len(values))
	for i, v := range values {
		numbers[i] = int64(v)
	}
	return numbers, nil
}

func signedRange(values []uint64) error {
	for i, v := range values {
		if v > 1<<63-1 {
			return outOfRange(i)
		}
	}
	return nil
}

// DecodeUint64 is Decode for numbers up to math.MaxUint64.
func (c *Codec) DecodeUint64(hash string) ([]uint64, error) {
	if !c.ready() {
		return nil, ErrInvalidOption
	}
	values, err := c.decode64(hash)
	if !errors.Is(err, errOverflow) {
		return values, err
	}
	// A number exceeds uint64. The arbitrary-size decoder tells a valid hash from a damaged one.
	numbers, err := c.DecodeBig(hash)
	if err != nil {
		return nil, err
	}
	for i, n := range numbers {
		if !n.IsUint64() {
			return nil, outOfRange(i)
		}
	}
	return nil, outOfRange(len(numbers))
}

// DecodeBig is Decode for numbers of any size. The returned values belong to the caller.
func (c *Codec) DecodeBig(hash string) ([]*big.Int, error) {
	if !c.ready() {
		return nil, ErrInvalidOption
	}
	payload, err := c.payload(hash)
	if err != nil {
		return nil, err
	}

	base := new(big.Int).SetInt64(int64(len(c.alphabet)))
	alphabet := append([]rune(nil), c.alphabet...)
	prefix := make([]rune, len(alphabet))
	pos := make([]int32, len(alphabet))

	var numbers []*big.Int
	start := 1
	for i := 1; i <= len(payload); i++ {
		if i < len(payload) && c.code(payload[i]) < len(alphabet) {
			continue
		}
		if i == start {
			// No digit between the lottery character or a separator and the next one. Encode
			// writes a digit for every number, so the hash can't be one of this Codec's.
			return nil, ErrInvalidHash
		}
		c.chain(alphabet, prefix, payload[0])
		c.positions(alphabet, pos)
		numbers = append(numbers, spellValue(payload[start:i], base, func(r rune) int { return int(pos[c.code(r)]) }))
		start = i + 1
	}
	// PHP accepts a hash only when encoding its numbers gives it back.
	if again, err := encodeBig(c, numbers); err != nil || again != hash {
		return nil, ErrInvalidHash
	}
	return numbers, nil
}

// decode64 is DecodeUint64 for a hash whose numbers all fit uint64. It returns errOverflow when
// one doesn't.
func (c *Codec) decode64(hash string) ([]uint64, error) {
	payload, err := c.payload(hash)
	if err != nil {
		return nil, err
	}

	base := uint64(len(c.alphabet))
	alphabet := append([]rune(nil), c.alphabet...)
	prefix := make([]rune, len(alphabet))
	pos := make([]int32, len(alphabet))

	values := make([]uint64, 0, 4)
	start := 1
	for i := 1; i <= len(payload); i++ {
		if i < len(payload) && c.code(payload[i]) < int(base) {
			continue
		}
		if i == start {
			return nil, ErrInvalidHash // an empty number: see DecodeBig
		}
		c.chain(alphabet, prefix, payload[0])
		c.positions(alphabet, pos)
		var value uint64
		for _, r := range payload[start:i] {
			d := uint64(pos[c.code(r)])
			if value > (1<<64-1-d)/base {
				return nil, errOverflow
			}
			value = value*base + d
		}
		values = append(values, value)
		start = i + 1
	}
	if again, err := encode(c, values); err != nil || again != hash {
		return nil, ErrInvalidHash
	}
	return values, nil
}

// DecodeID decodes a hash of exactly one number, such as a route parameter. A hash that is not
// valid, or that holds another number of values, matches ErrInvalidHash.
func (c *Codec) DecodeID(hash string) (int64, error) {
	if !c.ready() {
		return 0, ErrInvalidOption
	}
	values, err := c.DecodeUint64(hash)
	if err != nil {
		return 0, err
	}
	if err := signedRange(values); err != nil {
		return 0, err
	}
	if len(values) != 1 {
		return 0, fmt.Errorf("%w: it holds %d numbers, not 1", ErrInvalidHash, len(values))
	}
	return int64(values[0]), nil
}

// payload validates hash and returns the part between its guards: the lottery character and the
// numbers. PHP replaces the guards with spaces, splits, and keeps the middle part when there are
// two or three of them. The padding outside the guards is checked by encoding the numbers again.
func (c *Codec) payload(hash string) ([]rune, error) {
	if len(hash) > c.maxBytes {
		return nil, fmt.Errorf("%w: %w", ErrInvalidHash, ErrTooLong)
	}
	if !utf8.ValidString(hash) {
		return nil, ErrInvalidHash
	}
	runes := []rune(hash)
	if len(runes) < c.minLength {
		// Encode pads every hash to MinLength characters, so a shorter one is never one of its own.
		return nil, ErrInvalidHash
	}
	guards := len(c.alphabet) + len(c.seps)

	// Encode writes at most two guards, and padding can put characters before the first.
	first, last, count := -1, -1, 0
	for i, r := range runes {
		if c.code(r) >= guards {
			if first < 0 {
				first = i
			}
			last = i
			count++
		}
	}
	switch count {
	case 1:
		runes = runes[first+1:]
	case 2:
		runes = runes[first+1 : last]
	}

	// The lottery character and at least one digit: a number's hash is never empty.
	if count > 2 || len(runes) < 2 || c.code(runes[0]) < 0 || c.code(runes[0]) >= len(c.alphabet) {
		return nil, ErrInvalidHash
	}
	for _, r := range runes[1:] {
		if code := c.code(r); code < 0 || code >= guards {
			return nil, ErrInvalidHash
		}
	}
	return runes, nil
}

// EncodeHex encodes a hexadecimal string of either letter case: PHP's encodeHex($str). An empty
// or non-hexadecimal string returns ErrInvalidHex; PHP returns "".
func (c *Codec) EncodeHex(hex string) (string, error) {
	if !c.ready() {
		return "", ErrInvalidOption
	}
	chunks, rest := len(hex)/12, len(hex)%12
	if rest > 0 {
		chunks++
	}
	if chunks == 0 {
		return "", ErrInvalidHex
	}
	if 2*chunks-1 > c.maxBytes {
		return "", ErrTooLong
	}
	numbers := make([]uint64, chunks)
	for i := range numbers {
		end := min(i*12+12, len(hex))
		var value uint64
		for j := i * 12; j < end; j++ {
			digit := hexDigit(hex[j])
			if digit < 0 {
				return "", ErrInvalidHex
			}
			value = value<<4 | uint64(digit)
		}
		// PHP: hexdec('1' . $chunk). The 1 keeps a leading zero of the chunk.
		numbers[i] = value | 1<<(4*(end-i*12))
	}
	return encode(c, numbers)
}

// DecodeHex decodes a hash from EncodeHex into lowercase hexadecimal: PHP's decodeHex($hash).
// Unlike PHP it accepts a string only when EncodeHex would give it back for the hex it returns,
// so the marker digit PHP drops is checked. Anything else matches ErrInvalidHash; PHP returns a
// damaged string, or throws.
func (c *Codec) DecodeHex(hash string) (string, error) {
	if !c.ready() {
		return "", ErrInvalidOption
	}
	numbers, err := c.DecodeUint64(hash)
	if err != nil {
		if errors.Is(err, ErrOutOfRange) {
			// A chunk has at most 13 hexadecimal digits, so a larger number is not one.
			return "", fmt.Errorf("%w: not a hash of EncodeHex", ErrInvalidHash)
		}
		return "", err
	}
	var b strings.Builder
	for i, n := range numbers {
		// PHP: dechex($number) without its first digit, the 1 that EncodeHex added. Every chunk
		// but the last has 12 hexadecimal digits.
		chunk := strconv.FormatUint(n, 16)
		if chunk[0] != '1' || len(chunk) < 2 || len(chunk) > 13 || (i+1 < len(numbers) && len(chunk) != 13) {
			return "", fmt.Errorf("%w: not a hash of EncodeHex", ErrInvalidHash)
		}
		b.WriteString(chunk[1:])
	}
	return b.String(), nil
}

// hexDigit is the value of a hexadecimal ASCII character, or -1.
func hexDigit(ch byte) int {
	switch {
	case ch >= '0' && ch <= '9':
		return int(ch - '0')
	case ch >= 'a' && ch <= 'f':
		return int(ch-'a') + 10
	case ch >= 'A' && ch <= 'F':
		return int(ch-'A') + 10
	}
	return -1
}

// wordsTooMany reports whether a number of the given word count needs more digits than the byte
// budget holds. A big.Word is wordBytes bytes, so it is at least that many digits: one word more
// than the budget holds is past it. The word count is checked before BitLen, whose int a number
// with more bits than an int can count would overflow on a 32-bit platform.
func wordsTooMany(words, budget, wordBytes int) bool {
	return words > budget/wordBytes+1
}
