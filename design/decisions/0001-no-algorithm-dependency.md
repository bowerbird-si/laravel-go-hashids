# 0001: Implement the algorithm, no dependency

Status: accepted, December 2026.

## Context

The package has two parts: the hashids/hashids 5.0.2 algorithm (`hashids`) and the vinkla/hashids bridge
(`laravelhashids`). The bridge needs Laravel for Go; the algorithm needs nothing.

A Go implementation of the algorithm exists: [speps/go-hashids](https://github.com/speps/go-hashids)
(MIT). We evaluated it as the encoder behind `hashids.Codec`. The port's requirements, from the PHP
fixtures and from decoding untrusted route parameters:

1. **The same hashes as PHP for every input PHP accepts**, including numbers above `math.MaxInt64` (PHP
   takes them as digit strings through BCMath or GMP) and the separator PHP's native `%` gives for them
   (it saturates to `PHP_INT_MAX`, [vinkla/hashids#193](https://github.com/vinkla/hashids/issues/193)).
   The 328 fixtures pin this.
2. **Bounded work on untrusted input.** The length of a hash is checked against `Config.MaxBytes` before
   anything else, the alphabet and `MinLength` have upper bounds, and nothing grows with the number of
   requests (no shuffle cache).
3. **Strict, typed errors.** Every decode failure matches `ErrInvalidHash`, never echoes the input and
   never panics; `ErrOutOfRange` only for an otherwise valid hash; `DecodeHex` accepts only hashes from
   `EncodeHex`.
4. **Strict settings.** UTF-8 salts and alphabets, no line feed in a salt, no whitespace or control
   character in an alphabet, checked once in `New`.
5. **An immutable codec** that is safe for concurrent use and never prints its salt.

## Decision

Implement the algorithm in the `hashids` package with the standard library only (`math/big` for numbers
above `uint64`). `deps_test.go` fails when a non-test file in the package imports anything else.

## Why

- Its hashes are not PHP's. Read at v2.0.1, by its source: `EncodeHex` and `DecodeHex` encode each
  hex digit as one number (`0x10` to `0x1f`) where PHP encodes chunks of 12 hex digits with a marker
  digit, so every hex hash differs; a repeated alphabet character is an error where PHP keeps the
  first; the minimum alphabet length is counted in bytes, not characters; its separator rule keeps
  a branch PHP 5.0.2 doesn't have (`sepsLength == 1`, and truncating the separators).
- It works on `int` and `int64` only, and its `unhash` multiplies without an overflow check.
  Numbers above `math.MaxInt64` and PHP's separator for them (requirement 1) would need a second
  implementation beside it, and the two would have to agree.
- Requirements 2 to 4 sit before, inside and after each call: a length check first, the setting checks
  in the constructor, the strict re-encoding check on decode, and the error types. Wrapping another
  package's API for them means relying on its internals not changing, and the fixtures would test the
  wrapper's guesses about them.
- The algorithm is small: the encoder, decoder and shuffle are about 500 lines in `codec.go` and
  `alphabet.go`. Owning them costs less than wrapping and tracking a dependency, and it keeps the package
  free of dependencies for programs that only want to encode ids, without Laravel for Go.
- A security fix, a fuzz finding or a parity fix lands in one repository and one release.

## Consequences

- We maintain the algorithm. PHP stays the oracle: every change is checked against the shared
  fixtures (the Rust port owns them; `scripts/kit parity sync` copies them), and the seed corpora
  of the two fuzz targets run with `go test`.
- `NOTICE` and the credits don't name speps/go-hashids, because none of its code is used; this record
  keeps the evaluation.
- If hashids/hashids changes its algorithm, the `track-upstream` workflow ports the change here.
