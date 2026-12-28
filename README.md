# laravel-go-hashids

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-hashids/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-hashids/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-hashids) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-hashids/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20332%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`vinkla/hashids`](https://github.com/vinkla/laravel-hashids): turn ids into short strings such
as `jR` and back, so a URL can show `/users/jR` instead of `/users/1`. The `hashids` package implements the
[hashids/hashids](https://github.com/vinkla/hashids) 5.0.2 algorithm with the standard library only, and
gives the same hashes as PHP for the same salt, minimum length and alphabet. The `laravelhashids` package
installs named connections in a Laravel for Go application.

**A hash is not a secret.** Hashids hides the number from a casual reader; it is not encryption, and the
salt is not a key. Anyone who has seen a few hashes can decode the others, and anyone with the salt can make
a valid hash for any number. Never use a hash as a password, a signature or a permission check: decode it,
then look the record up and authorise the request as you would for any other id. See
[Security](docs/security.md).

**Status:** alpha.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-hashids
```

```go
package hashids_test

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-hashids"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	c, err := hashids.New(hashids.Config{Salt: "my project", MinLength: 8})
	if err != nil {
		log.Fatal(err)
	}

	hash, err := c.Encode(4815162342)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(hash)

	id, err := c.DecodeID(hash)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(id)
	// Output:
	// K00dnOxR
	// 4815162342
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles and runs it.

In a Laravel for Go application, list the package and set the salt in the environment
(`HASHIDS_SALT=My Project`). A route then decodes its parameter:

```go
laravel.Run(laravel.Options{
	Packages: []laravel.Package{laravelhashids.Package{}},
	Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
		route.Get("/users/{user}", func(r *web.Request) *web.Response {
			id, err := laravelhashids.DecodeID(r, r.PathValue("user"))
			if err != nil {
				return web.Abort(http.StatusNotFound)
			}
			// A hash is an id, not a permission: load the user and authorise the request here.
			return web.Text(fmt.Sprintf("user %d", id))
		})
	}},
})
```

`/users/7lbrDq0` answers `user 4815162342`; a parameter that is not a valid hash of one number is a 404.
Another valid hash is another id (`EV` is 1 with that salt), so the route authorises the user as for any
id. The running version of this route is `ExampleDecodeID` in
[`laravelhashids/example_test.go`](laravelhashids/example_test.go). See [Laravel for Go](docs/laravel.md).

## PHP parity

<!-- kit:parity -->
Follows [vinkla/hashids](https://github.com/vinkla/laravel-hashids) 14.0.0 (commit `76b31ac86114`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 83 | 42 | 41 | 0 | 332 | 2026-12-06 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-hashids/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

The fixtures are hashes, decoded values and errors that the pinned PHP environment produces with
hashids/hashids 5.0.2 and vinkla/hashids 14.0.0. For every input both accept, Go gives PHP's hash; the
differences below are mostly input Go rejects.

## Differences from PHP

Each difference is deliberate. The [migration guide](docs/migrating-from-php.md) shows each PHP call next
to its Go equivalent.

### Typed input and errors

- `Encode` takes integers. A float or a boolean doesn't compile where PHP casts it. Parse a digit string
  yourself with `big.Int.SetString` and pass it to `EncodeBig`: Go reads it as a decimal, as PHP's BCMath
  does (with GMP, PHP reads a leading zero as an octal number).
- The numbers are a list without keys, so their positions are the indices. PHP uses the array's keys.
- Invalid input is an error where PHP returns `''` or `[]`: no numbers (`ErrNoNumbers`), a negative number
  (`ErrInvalidNumber`), a string that isn't hexadecimal (`ErrInvalidHex`), a hash that isn't valid
  (`ErrInvalidHash`). A valid hash holding a number too large for the requested type is `ErrOutOfRange`.
- `DecodeHex` accepts a string only when `EncodeHex` gives it back for the hex it returns, so the marker
  digit is checked. PHP drops each number's first hex digit without checking that it was the marker, so
  it returns a damaged string for other hashes (`f` for the hash of 47), and throws `TypeError` for a
  number above `PHP_INT_MAX`.

### Decoding untrusted input

- `Decode` doesn't trim. Whitespace around a hash makes it invalid. PHP trims `" \t\n\r\0\x0B"` first, and
  with such a character in the alphabet it can't decode its own hashes.
- `MinLength` is 0 to 1024. PHP has no upper bound, and a negative value pads nothing.
- An alphabet has 16 to 256 unique characters. PHP has no upper bound.
- An alphabet with any whitespace or control character is rejected. A space gives the same error as in PHP.
  PHP accepts the others, and a hash that ends with one of the six characters its `trim()` removes, such
  as a line feed, then fails to decode.
- A salt or an alphabet must be valid UTF-8. PHP guesses the encoding of other bytes and replaces them.
- A salt with a line feed is rejected. PHP's character splitter can't split at a line feed, so some of its
  hashes depend on that defect and some salts crash.
- A hash is at most 4096 bytes by default (`Config.MaxBytes`, up to 16384), checked before any other work.
  PHP has no limit, and a long hash costs it quadratic work.
- There is no shuffle cache. PHP's grows with every distinct first character a decoded hash brings.

### Kept from PHP on purpose

- The separator after a number above `PHP_INT_MAX` follows PHP's native `%`, which saturates the number to
  `PHP_INT_MAX`, and gives 0 once the number no longer fits a float. Multi-number hashes made by PHP and by
  Go are the same ([vinkla/hashids#193](https://github.com/vinkla/hashids/issues/193)).
- An empty call is refused, a character repeated in an alphabet counts once, and the separators and guards
  are derived as in PHP.

### Internals without a Go counterpart

- `GUARD_DIV` and `SEP_DIV` are steps of the algorithm, not part of the API.
- The `MathInterface`, `Gmp` and `BCMath` classes: Go uses integers and `math/big`, and needs no extension.
- The protected `shuffle()`, `hash()`, `unhash()` and `multiByteSplit()`: `Encode` and `Decode` do the same
  steps, on runes.

### The Laravel bridge

- Only the connection `main` is shipped. PHP's example `alternative` connection has a placeholder length
  that throws `TypeError`.
- Laravel for Go has no config files. There is no `config/hashids.php` to publish or merge and no config
  key `hashids`: the `HASHIDS_*` environment variables configure `main`, and code configures the rest.
  There is no `driver` key and no Composer discovery: the package is listed in `laravel.Options.Packages`.
- Connections are immutable and built once, when the application starts, so a bad one stops the start.
  `reconnect()` and `disconnect()` have nothing to do. `Names()` lists every configured connection (PHP
  lists the ones used so far). `Config()` returns a copy of the settings (PHP returns the live config
  repository). There is no `createConnection()` hook and no factory object: `hashids.New` is the factory.
- `WithDefault` returns another manager and leaves the application's manager alone. PHP's
  `setDefaultConnection()` changes it in place.
- `Connection(name)` and `Default()` return a copy of the connection, and `From(ctx)` a copy of the
  application's manager. PHP returns the instances themselves; in Go, assigning through a handle changes
  that handle only.
- There is no `extend()`: configure a connection in code before the application starts.
- An empty connection name selects the default connection, and `"0"` is a connection name (PHP's `?:`
  reads `"0"` as the default too). Names are literal: PHP reads a name with a dot as a path into nested
  config. `Connection(name).Config()` gives a connection's settings, without the name.
- The package functions cover `encode`, `decode`, `encodeHex`, `decodeHex` and `connection`; the other
  manager methods are reached through `From(ctx)`. There is no facade alias (import the package under any
  name) and no deferred provider (`provides()`).
- There is no container, so there are no aliases: `From(ctx)` is the one way to the application's
  manager and `Connection(ctx, "")` to its default connection. PHP also resolves the class names
  `HashidsManager`, `Hashids` and `HashidsFactory`.
- An empty alphabet selects the default alphabet, so a zero `Config` is the default connection. PHP's
  constructor throws for an empty alphabet.

## Installation and configuration

```sh
go get github.com/bowerbird-si/laravel-go-hashids
```

| Setting | `hashids.Config` | Environment (connection `main`) | Default |
| --- | --- | --- | --- |
| Salt | `Salt` | `HASHIDS_SALT` | none |
| Minimum length | `MinLength` (0 to 1024) | `HASHIDS_LENGTH` | 0 |
| Alphabet | `Alphabet` (16 to 256 unique characters) | `HASHIDS_ALPHABET` | `hashids.DefaultAlphabet`: the 62 ASCII letters and digits |
| Longest hash, in bytes | `MaxBytes` (up to 16384) | none | 4096 |
| Default connection | `ManagerConfig.Default` | `HASHIDS_CONNECTION` | `main` |

`hashids.New` checks a `Config` and returns an error for a setting it can't use; `NewManager` and the
Laravel package check every connection when they start. Changing the salt, the alphabet or the default
connection changes a connection's hashes, as a rule, and an old hash then decodes to the same number, to
another one, or not at all. That revokes nothing: see [Security](docs/security.md#rotating-the-salt).

The guide has the details:

- [Getting started](docs/getting-started.md): encode, decode, errors, large numbers and hexadecimal.
- [Connections](docs/connections.md): several salts in one program with `hashids.Manager`.
- [Laravel for Go](docs/laravel.md): the environment, connections in code, routes.
- [Migrating from PHP](docs/migrating-from-php.md): each PHP call and its Go equivalent.
- [Security](docs/security.md): what a hash protects and what it doesn't.

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-hashids` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

The `hashids` package imports only the standard library; `laravelhashids` adds Laravel for Go. Both are
tested on 64-bit platforms; `hashids` also builds and passes its tests on 32-bit platforms.

<!-- kit:counts -->
62 tests · 332 PHP fixtures · 2 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-hashids`](https://github.com/bowerbird-si/laravel-rust-hashids): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [vinkla/hashids](https://github.com/vinkla/laravel-hashids), the
[hashids/hashids](https://github.com/vinkla/hashids) algorithm it uses, and
[Laravel Manager](https://github.com/GrahamCampbell/Laravel-Manager), which its manager extends. Their
licence notices are in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active. MIT licensed, see [LICENSE](LICENSE).

Community package, not affiliated with Laravel.
