# Threat model

What the `hashids` decoders guard against when they read untrusted input, and what Hashids deliberately is
not. The public version is `docs/security.md`; keep the two consistent. `kit.toml` has
`security_sensitive = true`: the package protects no secret, but it parses untrusted input on every
request that carries a hash.

## Assets and attackers

- **Asset:** the availability of the application that decodes route parameters, and the correctness of
  the id it gets back.
- **Not an asset:** the numbers behind the hashes, and the salt. Neither is secret (see below).
- **Attacker:** any client that can send a URL. They can also see as many hashes as the application
  shows them, and may know the salt.

## What decoding guards against

| Threat | Guard | Evidence |
| --- | --- | --- |
| A panic from crafted input | Every decoder validates before indexing; methods on a nil or zero `Codec` or `Manager` return `ErrInvalidOption` | `FuzzDecode`, `FuzzRoundTrip` in `fuzz_test.go`, on every setting, with a corpus committed in `testdata/fuzz`; `TestNilAndZeroCodec`, `TestNilManager` |
| Unbounded CPU from a long hash | `len(hash) > Config.MaxBytes` is rejected before any other work; `MaxBytes` defaults to 4096 and is capped at 16384; the alphabet is capped at 256 unique characters and `MinLength` at 1024 | `budget_test.go::TestDecodeWorkIsBounded`, `BenchmarkDecodeAdversarial` |
| Unbounded memory over many requests | No shuffle cache (PHP's grows with every distinct lottery character it sees); the codec is immutable | `parity.toml` row `hashids.shuffle.cache` |
| Input reflected into logs or responses | Decode errors never contain the hash; `Config`, `Codec`, `Manager` and `ManagerConfig` print and log via `slog.LogValuer` without the salt | `TestDecodeErrorsOmitTheHash`, `TestFormattingKeepsTheSaltOut`, `TestManagerFormattingKeepsSaltsOut` |
| Aliasing: two strings decoding to the same id | Decoding re-encodes the numbers and compares; no trimming; `DecodeHex` checks the marker digit | `TestDecodeRejectsInvalidHashes`, the conformance fixtures |
| Numbers that overflow the caller's type | `ErrOutOfRange` (with `ErrInvalidHash`), only for an otherwise valid hash; `DecodeUint64` and `DecodeBig` for larger numbers | `TestEncodeUint64Vectors`, `TestSeparatorAboveMaxInt64`, `FuzzRoundTrip` |
| Settings that make the codec misbehave | `New` rejects invalid UTF-8, a line feed in the salt, whitespace or control characters in the alphabet, and out-of-range lengths, once at startup | `TestNewRejectsInvalidConfig` |

Measured on one machine (AMD Ryzen 5 3600, Go 1.27): encoding one number takes about 0.8 µs and decoding
about 2 µs (`go test -run '^$' -bench . -benchmem`). The most a hash can make a decoder do is the
longest valid hash, 16 KiB of single-byte characters: it is decoded and encoded again in about 25 ms, and
the same hash with its last digit changed is rejected in the same time (`TestDecodeWorkIsBounded`,
`BenchmarkDecodeAdversarial`). The work grows with the square of the length, so the default
`MaxBytes` of 4096 keeps it under 2 ms. The test sets its limit far above that, so it fails on a new
step in the algorithm rather than on a slow runner.

## What it deliberately is not

- **Not encryption.** The salt only shuffles the alphabet. Someone who can get hashes of numbers
  they choose, made with the same salt, can rebuild the shuffled alphabet and decode every hash of
  that connection. Anyone who can encode can decode.
- **Not a signature.** Anyone with the salt can make a valid hash for any number. A valid hash proves
  nothing about who made it.
- **Not a permission check.** The docs tell users to authorise the decoded id like any other id and to
  answer "not found" alike for an invalid hash and a record the user may not see.
- **Not constant-time.** Parsing and arithmetic depend on the input. Nothing secret is compared, so
  there is no timing oracle worth defending.
- **Not a rate limiter.** The bound is per request; request volume is the application's concern.

## Guidance the docs give

- Authorise the decoded id; never treat a hash as access control.
- Don't put secrets or personal data in the numbers.
- Use a random token or a signed URL where a link must not be guessed.
- Rotate the salt only by re-encoding stored ids, or by adding a connection and decoding old hashes with
  the old one: changing the salt, the alphabet, `MinLength` or the default connection invalidates
  existing hashes and URLs.
- `Config.Salt` is an exported field: code that marshals or prints the struct by field must leave it out.

## Review triggers

Revisit this note when a decoder changes, when `MaxBytes`, `MaxAlphabetLength` or `MaxMinLength`
changes, when a cache is proposed, or when the package is used for anything other than ids in URLs.
