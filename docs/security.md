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
  On an AMD Ryzen 5 3600, a short hash decodes in about 2 µs and the longest hash the default allows in
  under 2 ms. With `MaxBytes` at 16384, the most a hash can make a decoder do, a valid 16 KiB hash or one
  with a changed digit, takes about 25 ms. A test fails when this work grows far beyond these figures.
- **Errors are typed and don't echo the input.** Every decode error matches `hashids.ErrInvalidHash`, so a
  handler can answer every bad hash the same way, and logging the error doesn't log what the client sent.
- **A hash is checked strictly.** Only a hash the codec itself makes decodes: a changed character, whitespace
  around it or a hash of another connection is rejected. A number too large for the requested type is
  `ErrOutOfRange`, and only for a hash that is otherwise valid.
- **Memory doesn't grow with requests.** There is no cache that decoded hashes fill.

What decoding doesn't do:

- **It isn't constant-time.** Its time depends on the input. Nothing secret is compared, so this doesn't
  matter for decoding; it is one more reason the salt isn't a key.
- **It doesn't limit requests.** Rate limiting is up to your application.

## The salt

Keep the salt out of your repository, like other configuration, but don't rely on it staying secret.
`Config`, `Codec` and `Manager` print and log without the salt. `Config.Salt` is an exported field, so code
that marshals a `Config`, for example to JSON, writes the salt out.

## Rotating the salt

Changing the salt, the alphabet, `MinLength` or the default connection changes every hash. Hashes already
in links, emails and other systems stop decoding.

If you need a new salt, add a connection with it, encode new links with the new connection, and keep
decoding old hashes with the old one until they no longer matter. Since anyone can decode a hash, rotating
the salt doesn't make old hashes safer; do it only for a reason of your own.

## Reporting a vulnerability

See [SECURITY.md](https://github.com/bowerbird-si/laravel-go-hashids/blob/main/SECURITY.md): report it
privately on the repository's Security tab.
