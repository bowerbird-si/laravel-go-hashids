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
| A panic from crafted input | Every decoder validates before indexing; a group with no digit is refused before the alphabet is shuffled; methods on a nil or zero `Codec` return `ErrInvalidOption`, and on a nil or zero `Manager` `ErrInvalidOption` or `ErrUnknownConnection` | `FuzzDecode`, `FuzzRoundTrip` in `fuzz_test.go`, on every setting, with a corpus committed in `testdata/fuzz`; `TestNilAndZeroCodec`, `TestNilManager` |
| Unbounded CPU from a long hash | `len(hash) > Config.MaxBytes` is rejected before any other work; `MaxBytes` defaults to 4096 and is capped at 16384; the alphabet is capped at 256 unique characters and `MinLength` at 1024 | `budget_unix_test.go::TestDecodeWorkIsBounded`, `BenchmarkDecodeLongNumber`, `BenchmarkDecodeManyNumbers` |
| Unbounded memory over many requests | No shuffle cache (PHP's grows with every distinct lottery character it sees); the codec is immutable, a `Manager` hands out copies of its codecs, and `laravelhashids.From` a copy of the manager | `parity.toml` row `hashids.shuffle.cache`; `TestManagerHandsOutCopies`, `laravelhashids_test.go::TestFromHandsOutACopy` |
| Input reflected into logs or responses | Decode errors never contain the hash; `Config`, `Codec`, `Manager` and `ManagerConfig` print and log via `slog.LogValuer` without the salt; `encoding/json` refuses to write a `Config`, so a map of configs can't put salts into a JSON log either. Outside the guard, as the docs say: `Config.Salt` is an exported field; one of the four types kept as a value in an unexported field of another struct prints with `fmt` and the text handler (log the value on its own, or give that struct a `Format` method and a `LogValue`, since a `String` method alone leaves `%#v` printing the fields); and a verb the value doesn't support, such as `%p`, prints the fields whatever the struct implements, so `cfg.String()` is passed when the format string isn't fixed | `TestDecodeErrorsOmitTheHash`, `TestFormattingKeepsTheSaltOut`, `TestManagerFormattingKeepsSaltsOut`, `TestConfigIsNotMarshalled`, `TestLoggingThroughTheHandlers`, `TestAStructThatHoldsAConfig`, `TestARedactingStruct` |
| Integer overflow on 32-bit platforms | Every index is checked against the alphabet before it is used; `encodeBig` checks the word count, at `strconv.IntSize/8` bytes per `big.Word`, before `BitLen`, and each number's cost against the byte budget as it goes; `EncodeHex` counts its chunks without an addition that could wrap | `GOARCH=386 go test` for the `hashids` package; `TestByteLimitRegression`, `TestEncodersAndDecodersAgree`. `laravelhashids` doesn't build on 386: `go.laravel.com@v0.2.0/pagination` has a constant that overflows a 32-bit `int` |
| Aliasing: two strings decoding to the same id | Decoding re-encodes the numbers and compares; no trimming; `DecodeHex` checks the marker digit | `TestDecodeRejectsInvalidHashes`, the conformance fixtures |
| Numbers that overflow the caller's type | `ErrOutOfRange` (with `ErrInvalidHash`), only for an otherwise valid hash; `DecodeUint64` and `DecodeBig` for larger numbers | `TestEncodeUint64Vectors`, `TestSeparatorAboveMaxInt64`, `FuzzRoundTrip` |
| Settings that make the codec misbehave | `New` rejects invalid UTF-8, a line feed in the salt, whitespace or control characters in the alphabet, and out-of-range lengths, once at startup | `TestNewRejectsInvalidConfig` |

Measured on one machine (AMD Ryzen 5 3600, Go 1.27): encoding one number takes about 0.8 µs and decoding
about 2 µs (`go test -run '^$' -bench . -benchmem`). Two shapes made a decoder do the most when they were
measured, and `TestDecodeWorkIsBounded` runs both through `DecodeBig` and `DecodeID` at both limits,
counting CPU time: one long number, whose digits are converted one by one, and as many numbers as fit,
each with its own alphabet shuffle. Observed: about 2 ms and 4 ms with the default `MaxBytes` of 4096,
and about 30 ms and 25 ms with 16384, whether the hash is valid or has a changed digit. The work of a long
number grows with the square of its length. The test fails above 1 s of CPU time for `DecodeBig` and
2 s for `DecodeID`, so it catches a new step in the algorithm's growth rather than a slow or busy runner.

## What it deliberately is not

- **Not encryption.** The salt only shuffles the alphabet. Someone who can get hashes of numbers
  they choose, made with the same salt, can rebuild the shuffled alphabet and decode every hash of
  that connection. Anyone who can encode can decode.
- **Not a signature.** Anyone with the salt can make a valid hash for any number. A valid hash proves
  nothing about who made it.
- **Not a permission check.** The docs tell users to authorise the decoded id like any other id and to
  answer "not found" alike for an invalid hash and a record the user may not see.
- **Not tamper detection.** Re-encoding proves that the input is a valid spelling under this codec. A
  changed character can be the valid hash of another number: with the salt `My Project`, `4w` is 40 and
  `xw` is 23. The docs say so wherever they describe the check.
- **Not isolation between connections.** Acceptance is canonical re-encoding under the receiving
  settings, nothing more. Two connections with the same salt and alphabet accept each other's hashes
  whenever their spelling of the number is the same: PHP 5.0.2 and this package both encode 7 as `Xy`
  with `MinLength` 0 and 2, and each decodes the other's hash. A hash of a connection with other
  settings can decode to another number, or to the same one: `qx2` is 52 without a salt and 535 with
  the salt `My Project`, and 52 is `PoB` under two salts that differ in their last character, in PHP
  and here.
- **Not revocation.** Changing settings doesn't reject old hashes: each decodes to the same number,
  another one, or not at all. A codec accepts a hash only when it is its own spelling: raising
  `MinLength` keeps every hash that is already long enough, and lowering it rejects the padded ones.
  Nothing takes an old link away; to do that, the application stores a flag or an expiry with the
  record.
- **Not constant-time.** Parsing and arithmetic depend on the input. Nothing secret is compared, so
  there is no timing oracle worth defending.
- **Not a rate limiter.** The bound is per request; request volume is the application's concern.

## Guidance the docs give

- Authorise the decoded id; never treat a hash as access control.
- Don't put secrets or personal data in the numbers.
- Use a random token or a signed URL where a link must not be guessed.
- Rotate the salt only by re-encoding stored ids, or by adding a connection and decoding old hashes with
  the old one, and never rely on new settings to reject an old URL: an old hash may decode to the same
  number or another one. Revoking a link is the application's job.
- Decode with the connection that made a hash, and authorise the record found.
- `Config.Salt` is an exported field: `encoding/json` refuses to write it, and the docs tell code that
  reads the field, serialises the struct another way, or keeps a `Config` in an unexported field to
  log the `Config` on its own or redact with a `Format` method and a `LogValue`.

## Review triggers

Revisit this note when a decoder changes, when `MaxBytes`, `MaxAlphabetLength` or `MaxMinLength`
changes, when a cache is proposed, or when the package is used for anything other than ids in URLs.
