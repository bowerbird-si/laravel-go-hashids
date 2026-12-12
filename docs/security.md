# Security

A hash hides a number from a casual reader, and nothing more: this page says what it protects, what it doesn't, and what to do instead.

## A hash is not a secret

Hashids is obfuscation with a salt. It is not encryption, and the salt is not a key.

- **Anyone who can get hashes can decode.** Someone who can get hashes of numbers they choose, made
  with the same salt, can rebuild the shuffled alphabet and decode every hash of that connection.
- **Anyone with the salt can encode.** A valid hash is not proof that your application made it, so a hash is
  not a signature.
- **A hash is not a permission.** Decoding `/orders/pw9vVbv1ko` tells you which order was asked for, not
  whether the request may see it.

So:

- Authorise the decoded id like any other id: load the record, check that the user may see it, and answer
  "not found" when they may not.
- Don't put secrets or personal data in the numbers. Encode database ids, not phone numbers or amounts that
  must stay private.
- For a link that must not be guessed, such as a password reset or an unlisted share, use a random token from
  `crypto/rand` and store it, or sign the URL. Don't use a hash.

Hashids is good for what it does: shorter URLs that don't show how many rows a table has or invite
counting through ids one by one.

## Decoding untrusted input

A route parameter is untrusted input. `Decode`, `DecodeID`, `DecodeUint64`, `DecodeBig` and `DecodeHex` are
written for it:

- **No input panics.** Two fuzz targets, `FuzzDecode` and `FuzzRoundTrip`, run random salts, alphabets,
  lengths, byte limits and hashes through the decoders. The corpus they grew is in the repository and runs
  with the tests.
- **The work is bounded.** A hash longer than `Config.MaxBytes` (4096 bytes by default, at most 16384) is
  rejected before anything else. The alphabet has at most 256 characters and `MinLength` is at most 1024.
  Re-measured on an AMD Ryzen 5 3600 with Go 1.27.5 using
  `go test -p 4 -run '^TestDecodeWorkIsBounded$' -v -count=5 .`. The two shapes measured here are an
  ASCII hash holding one long number and a valid three-byte-alphabet hash holding as many numbers as
  fit. Across `DecodeBig` and `DecodeID`, median CPU time at 4096 bytes was 1.7–2.3 ms for the long
  number (valid or damaged) and 3.6 ms for the many-number hash. At 16384 bytes the medians were
  17–24 ms and about 15 ms, respectively. The test fails above 1 s of CPU time for `DecodeBig` and 2 s for `DecodeID`, so it catches a
  new step in the algorithm's growth, not a slower machine.
- **Errors are typed and don't echo the input.** A codec built by `New` answers every hash it rejects
  with an error that matches `hashids.ErrInvalidHash`, so a handler can answer every bad hash the same way,
  and logging the error doesn't log what the client sent. A nil or zero `Codec` answers `ErrInvalidOption`
  and a `Manager` without its default connection `ErrUnknownConnection`; those don't match
  `ErrInvalidHash`, so a handler can tell a bad hash from a configuration mistake.
- **A hash is checked.** A hash decodes only when this codec would produce exactly that string for the
  numbers in it. Whitespace around it and most damaged hashes are rejected. That is neither tamper
  detection nor isolation between connections: a changed character can be the valid hash of another
  number (`4w` is 40 and `xw` is 23 with the salt `My Project`), and a hash of a connection with other
  settings can decode to another number (`qx2` is 52 without a salt and 535 with the salt `My Project`)
  or to the same one. A codec with another `MinLength` accepts a hash only when it is also its own
  spelling of the number. Decode with the connection that made the hash, and authorise the record as for
  any id. A number too large for the requested type is `ErrOutOfRange`, and only for a hash that is
  otherwise valid.
- **Memory doesn't grow with requests.** There is no cache that decoded hashes fill.

What decoding doesn't do:

- **It isn't constant-time.** Its time depends on the input. Nothing secret is compared, so this doesn't
  matter for decoding; it is one more reason the salt isn't a key.
- **It doesn't limit requests.** Rate limiting is up to your application.

## The salt

Keep the salt out of your repository, like other configuration, but don't rely on it staying secret.
`Config`, `Codec`, `Manager` and `ManagerConfig` print and log without the salt, and `encoding/json`
refuses to write a `Config`. Three places still print it:

- `Config.Salt` is an exported field: code that reads the field, or serialises the struct another way,
  writes the salt out.
- A struct of your own that keeps one of the four types in an unexported field, as a value: `fmt` and the
  text handler of `log/slog` print that field's contents, because they call no method there. Log the
  value on its own, or give your struct a `Format` method and a `LogValue`. A `String` method alone
  leaves `%#v` printing the fields.
- A format string with a verb the value doesn't support, such as `%p` on a struct: `fmt` then prints the
  fields, `Format` method or not. Pass `cfg.String()` when the format string isn't fixed.

## Rotating the salt

Changing the salt or the alphabet changes a connection's hashes, as a rule, and changing the default
connection changes what the manager encodes with. An old hash can then decode to the same id, to another
id, or not at all. Raising `MinLength` keeps every hash that is already long enough; lowering it rejects
the hashes that were padded, because the codec's own spelling of the number is shorter. Nothing is
revoked by any of it: the id behind an old hash is still that id, and anyone who could decode the old
hashes still can, because decoding needs no secret.

If you need a new salt, add a connection with it, encode new links with the new connection, and keep
decoding old hashes with the old one until they no longer matter. Don't rely on the new salt to reject
an old URL: it may answer with the same id or another one. To take a link away, store a flag or an
expiry with the record and check it when you authorise the request. Rotating the salt doesn't make old
links safer; do it only for a reason of your own.

## Reporting a vulnerability

See [SECURITY.md](https://github.com/bowerbird-si/laravel-go-hashids/blob/main/SECURITY.md): report it
privately on the repository's Security tab.
