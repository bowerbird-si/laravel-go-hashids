# Getting started

This page installs the `hashids` package and shows how to encode ids, decode them and handle the errors.

## Install

```sh
go get github.com/bowerbird-si/laravel-go-hashids@main
```

The package is a pre-release; it installs from the main branch until its first release. It needs Go 1.27
and imports only the standard library. It builds on 32-bit platforms too; the `laravelhashids` package adds
the framework, which needs a 64-bit platform.

```go
import "github.com/bowerbird-si/laravel-go-hashids"
```

## Make a codec

`hashids.New` takes a `Config` and returns a `*Codec`:

```go
c, err := hashids.New(hashids.Config{Salt: "my project", MinLength: 8})
if err != nil {
	log.Fatal(err)
}
```

| Field | What it does | Zero value |
| --- | --- | --- |
| `Salt` | Makes your hashes differ from other projects' | no salt |
| `MinLength` | Pads shorter hashes to this many characters, 0 to 1024 | no padding |
| `Alphabet` | The characters a hash is built from: 16 to 256 unique characters, no whitespace or control characters | `hashids.DefaultAlphabet` |
| `MaxBytes` | The longest hash, in bytes, that `Encode` returns and `Decode` accepts, up to 16384 | 4096 |

The zero `Config` gives the same hashes as PHP's `new Hashids()`. A character repeated in the alphabet
counts once, as in PHP.

`New` returns an error matching `hashids.ErrInvalidOption` for a setting it can't use: a salt or alphabet
that isn't UTF-8, a salt with a line feed, too few or too many alphabet characters, a space or control
character in the alphabet, or a `MinLength` or `MaxBytes` out of range.

A `Codec` never changes after `New`, so you can share one between goroutines. Build it once, when the
program starts.

## Encode

```go
c, _ := hashids.New(hashids.Config{})
hash, err := c.Encode(1)       // "jR"
hash, err = c.Encode(0)        // "gY"
hash, err = c.Encode(1, 2, 3)  // "o2fXhV"
```

One hash can hold several numbers. The same settings always give the same hash, and other settings give
other hashes, as a rule:

| Config | Call | Hash |
| --- | --- | --- |
| `Config{Salt: "My Project"}` | `Encode(1, 2, 3)` | `Z4UrtW` |
| `Config{Salt: "My Other Project"}` | `Encode(1, 2, 3)` | `gPUasb` |
| `Config{MinLength: 10}` | `Encode(1)` | `VolejRejNm` |
| `Config{Alphabet: "abcdefghijklmnopqrstuvwxyz"}` | `Encode(1, 2, 3)` | `mdfphx` |
| `Config{Salt: "my project", MinLength: 8}` | `Encode(4815162342)` | `K00dnOxR` |

`Encode` returns `ErrNoNumbers` when called with no numbers, `ErrInvalidNumber` for a negative number, and
`ErrTooLong` when the hash would be longer than `MaxBytes`. PHP returns an empty string for the first two.

## Decode

```go
numbers, err := c.Decode("o2fXhV") // [1 2 3]
id, err := c.DecodeID("jR")        // 1
```

Use `DecodeID` for a hash of exactly one number, such as a route parameter: a hash of no number or of
several numbers is an error.

A hash decodes only when this codec would produce exactly that string for the numbers it holds. Whitespace
around it (`"  jR  "`) is an error. That is all the check says: it doesn't vouch for the number. A changed
character can be the valid hash of another number (`4w` is 40 and `xw` is 23 with the salt `My Project`),
and a hash made with other settings can decode to yet another number (`qx2` is 52 without a salt and 535
with the salt `My Project`). Decode with the connection that made the hash, and authorise the record you
get as for any id. Every hash a codec rejects is an error that matches `hashids.ErrInvalidHash`:

```go
id, err := c.DecodeID(r.PathValue("order"))
if errors.Is(err, hashids.ErrInvalidHash) {
	return web.Abort(http.StatusNotFound)
}
```

The error never contains the hash, so you can log it.

## Large numbers

`Encode` and `Decode` use `int64`. For larger numbers:

| Numbers up to | Encode | Decode |
| --- | --- | --- |
| `math.MaxInt64` | `Encode(...int64)` | `Decode`, `DecodeID` |
| `math.MaxUint64` | `EncodeUint64(...uint64)` | `DecodeUint64` |
| any size | `EncodeBig(...*big.Int)` | `DecodeBig` |

```go
c, _ := hashids.New(hashids.Config{Salt: "this is my salt"})
hash, _ := c.Encode(math.MaxInt64)        // "jvNx4BjM5KYjv"
hash, _ = c.EncodeUint64(math.MaxUint64)  // "zXVjmzBamYlqX"
```

PHP takes such numbers as digit strings. In Go, parse the string first:

```go
c, _ := hashids.New(hashids.Config{})
n, ok := new(big.Int).SetString("340282366920938463463374607431768211456", 10)
if !ok {
	return errors.New("not a number")
}
hash, _ := c.EncodeBig(n) // "x6yAV3RXwvrB4x7x4jovKBYyJ"
```

When a valid hash holds a number that doesn't fit the type you asked for, the error matches both
`ErrInvalidHash` and `ErrOutOfRange`: `Decode` of `zXVjmzBamYlqX` with that salt fails this way, and
`DecodeUint64` returns `math.MaxUint64`.

## Hexadecimal

`EncodeHex` encodes a hexadecimal string, such as a MongoDB ObjectId, and `DecodeHex` gives it back in
lowercase:

```go
c, _ := hashids.New(hashids.Config{})
hash, _ := c.EncodeHex("deadbeef")                  // "wpVL4j9g"
hex, _ := c.DecodeHex(hash)                         // "deadbeef"
hash, _ = c.EncodeHex("507f1f77bcf86cd799439011")   // "y42LW46J9luq3Xq9XMly"
```

`EncodeHex` returns `ErrInvalidHex` for an empty string or one with other characters (`"0x1f"`).
`DecodeHex` accepts a string only when `EncodeHex` gives it back for the hex it returns, so a damaged
hash is `ErrInvalidHash` where PHP returns a damaged string.

## Errors

| Error | When |
| --- | --- |
| `ErrInvalidOption` | `New` or `NewManager` can't use a setting; a method is called on a nil or zero `Codec`, or on a nil `Manager` |
| `ErrNoNumbers` | `Encode` with no numbers |
| `ErrInvalidNumber` | A negative number, or a nil `*big.Int` |
| `ErrInvalidHex` | `EncodeHex` of an empty or non-hexadecimal string |
| `ErrTooLong` | A hash longer than `Config.MaxBytes` |
| `ErrInvalidHash` | Every hash a decoder rejects |
| `ErrOutOfRange` | A valid hash holds a number too large for the requested type |
| `ErrUnknownConnection` | A connection name that isn't configured, or a method called on a zero `Manager` ([Connections](connections.md)) |

Match them with `errors.Is`. A nil or zero `Codec` answers `ErrInvalidOption`, and a `Manager` without its
default connection `ErrUnknownConnection`, from its decode methods too. Those errors don't match
`ErrInvalidHash`, so a handler can tell a bad hash from a configuration mistake.

## Keep the salt out of logs

`Config`, `Codec`, `Manager` and `ManagerConfig` print and log (`fmt`, `log/slog`) without the salt.
`encoding/json` refuses to write a `Config`, alone or in a map, because the JSON would carry the salt; it
still reads one. `Config.Salt` is an exported field, so code that reads the field, or serialises the struct
another way, writes it out.

Two more places print it. A struct of your own that keeps one of the four types in an unexported field, as
a value: `fmt` and the text handler of `log/slog` print that field, because they call no method there. Log
the value on its own, or give your struct a `Format` method and a `LogValue`; a `String` method alone
leaves `%#v` printing the fields. And a format string with a verb the value doesn't support, such as `%p`
on a struct: `fmt` prints the fields, `Format` method or not. Pass `cfg.String()` when the format string
isn't fixed.

## Next

- [Connections](connections.md) for several salts in one program.
- [Laravel for Go](laravel.md) to configure it from the environment.
- [Security](security.md) before you put a hash in a URL.
