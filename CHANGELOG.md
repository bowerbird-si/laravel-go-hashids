# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.4.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.3

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-hashids v0.3.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-hashids@v0.4.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-hashids v0.4.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.3.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-hashids v0.2.1
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-hashids@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-hashids v0.3.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.2.1] - 2026-12-12

### Fixed

- Reduce allocations when converting large numbers to hash digits and when decoding a single ID.
- Enforce each codec's byte limit in the core and Laravel parity runners. Check the word-count
  guard at the boundary for each word width.

### Changed

- Refresh the decoder CPU measurements and upgrade the package kit to v0.3.20.

## [0.2.0] - 2026-12-11

Requires go.laravel.com v0.3.0 (was v0.2.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.3.0 (was v0.2.0).
- Use Go 1.27.5 for development and CI. The minimum Go version remains 1.27.

### Migration from 0.1

Update the package and framework requirements in `go.mod`.

Before:

```text
require (
    github.com/bowerbird-si/laravel-go-hashids v0.1.0
    go.laravel.com v0.2.0
)
```

After:

```text
require (
    github.com/bowerbird-si/laravel-go-hashids v0.2.0
    go.laravel.com v0.3.0
)
```

Run `go mod tidy`. No package API changes are needed.

## [0.1.0] - 2026-12-09

### Added

- Encode and decode numbers, numbers of any size and hexadecimal strings, with the output of
  hashids/hashids 5.0.2.
- Named connections with a default connection, like the manager of vinkla/hashids. `Connection` and
  `Default` hand out a copy of the connection, so a handle can't change the manager.
- A Laravel for Go package that installs the connections, reads `HASHIDS_*` variables and
  resolves the connections from a request's context, like the facade of vinkla/hashids.
- A byte limit on hashes, `Config.MaxBytes`, so that decoding untrusted input does bounded work.
- Typed errors: an invalid hash gives an error that matches `ErrInvalidHash` and never repeats the
  hash; a nil or zero `Codec` answers `ErrInvalidOption`.
- `Config`, `Codec`, `Manager` and `ManagerConfig` print and log without the salt, and `encoding/json`
  refuses to write a `Config`, because the JSON would carry it.
