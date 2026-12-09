# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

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
