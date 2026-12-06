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
  On an AMD Ryzen 5 3600, a short hash decodes in about 2 µs. Two shapes made a decoder do the most when
  it was measured: one long number, and as many numbers as fit, each with its own alphabet shuffle. With
  the default limit they take up to 4 ms; with `MaxBytes` at 16384, up to 25 ms, whether the hash is valid
  or has a changed digit. A test fails when this work grows far beyond these figures.
- **Errors are typed and don't echo the input.** A codec built by `New` answers every hash it rejects
  with an error that matches `hashids.ErrInvalidHash`, so a handler can answer every bad hash the same way,
  and logging the error doesn't log what the client sent. A nil or zero `Codec` answers `ErrInvalidOption`
  and a `Manager` without its default connection `ErrUnknownConnection`; those don't match
  `ErrInvalidHash`, so a handler can tell a bad hash from a configuration mistake.
- **A hash is checked.** A hash decodes only when it is one this codec produces. Whitespace around it, a
  hash of a connection with another salt or alphabet, and most damaged hashes are rejected. That is not
  tamper detection: a changed character can be the valid hash of another number (`4w` is 40 and `xw` is
  23 with the salt `My Project`), and connections that share a salt and an alphabet accept each other's
  hashes when they are long enough. A number too large for the requested type is `ErrOutOfRange`, and only
  for a hash that is otherwise valid.
- **Memory doesn't grow with requests.** There is no cache that decoded hashes fill.

What decoding doesn't do:

- **It isn't constant-time.** Its time depends on the input. Nothing secret is compared, so this doesn't
  matter for decoding; it is one more reason the salt isn't a key.
- **It doesn't limit requests.** Rate limiting is up to your application.

## The salt

Keep the salt out of your repository, like other configuration, but don't rely on it staying secret.
`Config`, `Codec`, `Manager` and `ManagerConfig` print and log without the salt, and `encoding/json`
refuses to write a `Config`. `Config.Salt` is an exported field: code that reads the field, or serialises
the struct another way, writes the salt out.

## Rotating the salt

Changing the salt or the alphabet changes a connection's hashes, as a rule, and changing the default
connection changes what the manager encodes with. A hash that changes no longer decodes with that
connection. A hash that stays the same still decodes, as when only `MinLength` grows. Nothing is revoked
either way: the id behind an old hash is still that id, and anyone who could decode the old hashes still
can, because decoding needs no secret.

If you need a new salt, add a connection with it, encode new links with the new connection, and keep
decoding old hashes with the old one until they no longer matter. Rotating the salt doesn't make old links
safer or stop them from working; do it only for a reason of your own. To take a link away, store a flag or
an expiry with the record and check it when you authorise the request.

## Reporting a vulnerability

See [SECURITY.md](https://github.com/bowerbird-si/laravel-go-hashids/blob/main/SECURITY.md): report it
privately on the repository's Security tab.
