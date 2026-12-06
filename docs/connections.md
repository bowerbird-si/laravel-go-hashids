# Connections

A `hashids.Manager` holds several named codecs, each with its own settings, and forwards to a default one.

Use connections when different kinds of ids need different hashes: orders with one salt and a minimum
length, users with another. This is PHP's `HashidsManager`; in a Laravel for Go app the
[Laravel package](laravel.md) builds the manager for you.

## Build a manager

```go
config := hashids.DefaultManagerConfig()
config.Connections["orders"] = hashids.Config{Salt: "orders", MinLength: 10}

m, err := hashids.NewManager(config)
if err != nil {
	log.Fatal(err)
}

orders, err := m.Connection("orders")
hash, _ := orders.Encode(1) // "pw9vVbv1ko"
hash, _ = m.Encode(1)       // "jR": the default connection, main
```

`DefaultManagerConfig()` is the config vinkla/hashids ships: the default connection is `main`, with no
salt, no minimum length and the default alphabet. A `ManagerConfig` has two fields:

| Field | PHP | Zero value |
| --- | --- | --- |
| `Default` | `'default'` | `"main"` |
| `Connections` | `'connections'` | the connection `main` with a zero `Config` |

`NewManager` builds every connection at once, so a bad setting in any of them is an error now, not on the
first request. The error names the connection. A default connection that isn't configured matches
`ErrUnknownConnection`.

## Use it

| Method | Returns |
| --- | --- |
| `Connection(name)` | A handle on the named connection, a `*Codec`. An empty name is the default connection; an unknown name is `ErrUnknownConnection` |
| `Default()` | A handle on the default connection, a `*Codec`; nil for a manager without one |
| `DefaultName()` | The default connection's name |
| `Names()` | Every connection name, sorted |
| `Config()` | A copy of the settings of every connection |
| `WithDefault(name)` | Another manager whose default is `name` |
| `Encode`, `EncodeUint64`, `EncodeBig`, `Decode`, `DecodeUint64`, `DecodeBig`, `DecodeID`, `EncodeHex`, `DecodeHex` | The default connection's method |

Connection names are taken as they are: `"0"` and `"a.b"` are ordinary names.

## Change the default

A manager never changes. `WithDefault` returns another manager with the same connections and leaves the
first one alone:

```go
orders, err := m.WithDefault("orders")
hash, _ := orders.Encode(1) // "pw9vVbv1ko"
hash, _ = m.Encode(1)       // "jR"
```

A `Manager` is safe for concurrent use. `Connection` and `Default` return a copy of the connection each
time: assigning through the handle, `*codec = other`, changes that handle only, never the manager or a
manager made from it with `WithDefault`.

## Settings of a connection

`m.Config().Connections["orders"]` and `orders.Config()` give the settings a codec uses: the alphabet
without repeated characters, `DefaultAlphabet` for an empty one, and the effective `MaxBytes`.

Changing a connection's salt, alphabet or minimum length changes its hashes, as a rule. Changing the
default connection changes what `m.Encode` and `m.Decode` give. A hash that changes no longer decodes with
that connection; a hash that stays the same still does, as when only the minimum length grows. Nothing is
revoked that way: the ids behind the hashes are the same, and anyone who could decode the old hashes still
can. See [Security](security.md#rotating-the-salt).
