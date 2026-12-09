package hashids

import (
	"errors"
	"fmt"
	"math"
	"math/big"
)

const (
	// DefaultAlphabet is the alphabet hashids/hashids and HashidsFactory use when none is configured.
	DefaultAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890"

	// MinAlphabetLength is the fewest unique characters an alphabet needs, as in PHP.
	MinAlphabetLength = 16

	// MaxAlphabetLength is the most unique characters an alphabet may have. PHP has no limit; the
	// bound keeps the work per number small.
	MaxAlphabetLength = 256

	// MaxMinLength is the largest Config.MinLength. PHP has no limit, and a huge one exhausts memory.
	MaxMinLength = 1024

	// DefaultMaxBytes is the Config.MaxBytes a zero Config uses.
	DefaultMaxBytes = 4096

	// MaxMaxBytes is the largest Config.MaxBytes.
	MaxMaxBytes = 16384
)

// separatorCharacters is PHP's `$seps`: the characters that separate numbers in a hash.
const separatorCharacters = "cfhistuCFHISTU"

var (
	// ErrInvalidOption reports a Config that New or NewManager cannot use. Methods on a nil or zero
	// Codec return it too, and so do methods on a nil Manager.
	ErrInvalidOption = errors.New("hashids: invalid option")
	// ErrNoNumbers is returned by Encode, EncodeUint64 and EncodeBig called with no numbers.
	// PHP returns "".
	ErrNoNumbers = errors.New("hashids: no numbers to encode")
	// ErrInvalidNumber is returned for a negative number or a nil *big.Int. PHP returns "".
	ErrInvalidNumber = errors.New("hashids: number must be non-negative")
	// ErrInvalidHex is returned by EncodeHex for an empty or non-hexadecimal string. PHP returns "".
	ErrInvalidHex = errors.New("hashids: invalid hexadecimal string")
	// ErrInvalidHash is matched by every error a Decode method returns when it rejects a hash: the
	// input is not a hash this Codec produces, or it is a valid hash that this decoder can't answer,
	// because it holds another number of values or a number outside the decoder's type (then
	// ErrOutOfRange matches too). PHP returns an empty array, or "". It is not matched by what a
	// nil or zero Codec answers, ErrInvalidOption, nor by ErrUnknownConnection from a Manager
	// without its default connection: those are configuration mistakes, not bad input.
	ErrInvalidHash = errors.New("hashids: invalid hash")
	// ErrOutOfRange is matched, together with ErrInvalidHash, when a valid hash holds a number that
	// does not fit the requested type. PHP returns such a number as a decimal string.
	ErrOutOfRange = errors.New("hashids: number out of range")
	// ErrTooLong is returned by Encode when its hash would be longer than Config.MaxBytes, and matched
	// together with ErrInvalidHash when a hash given to a Decode method is. PHP has no limit.
	ErrTooLong = errors.New("hashids: hash too long")
	// ErrUnknownConnection is returned for a connection name that isn't configured, and by the
	// methods of a zero Manager that need a connection, since its default connection is missing.
	// PHP throws InvalidArgumentException "Connection [x] not configured.".
	ErrUnknownConnection = errors.New("hashids: unknown connection")

	// errOverflow tells DecodeUint64 that a number exceeds uint64 and DecodeBig must settle the hash.
	errOverflow = errors.New("hashids: number exceeds uint64")
)

// floatInfinity is the first integer PHP's string-to-number conversion rounds to +Inf.
var floatInfinity = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 1024), new(big.Int).Lsh(big.NewInt(1), 970))

// phpRemainder is PHP's native `%` on Hashids.php:114, which turns a number above PHP_INT_MAX into
// PHP_INT_MAX. d is positive.
func phpRemainder(n uint64, d uint64) uint64 {
	if n > math.MaxInt64 {
		return math.MaxInt64 % d
	}
	return n % d
}

// phpRemainderBig is phpRemainder for a non-negative number of any size: past every value a float
// can hold, PHP's conversion gives 0.
func phpRemainderBig(n *big.Int, d uint64) uint64 {
	if n.BitLen() <= 63 {
		return n.Uint64() % d
	}
	if n.Cmp(floatInfinity) < 0 {
		return math.MaxInt64 % d
	}
	return 0
}

// outOfRange reports a valid hash whose number at index i does not fit the requested type.
func outOfRange(i int) error {
	return fmt.Errorf("%w: number %d %w", ErrInvalidHash, i, ErrOutOfRange)
}
