# Migrating from PHP

This page lists each vinkla/hashids and hashids/hashids call and its Go equivalent, for code moving from PHP.

The same salt, minimum length and alphabet give the same hashes in PHP and in Go, so hashes already in
your URLs and database keep working, as long as each hash is at most `Config.MaxBytes` bytes (4096 by
default, 16384 at most). PHP has no such limit: a longer hash is `ErrTooLong` here.

```php
$hashids = new Hashids('my project', 8);
$hash = $hashids->encode(4815162342); // "K00dnOxR"
$ids = $hashids->decode($hash);       // [4815162342]
```

```go
c, err := hashids.New(hashids.Config{Salt: "my project", MinLength: 8})
hash, err := c.Encode(4815162342) // "K00dnOxR"
id, err := c.DecodeID(hash)       // 4815162342
```

## The Hashids library

| PHP (`Hashids\Hashids`) | Go (`hashids`) |
| --- | --- |
| `new Hashids()` | `hashids.New(hashids.Config{})` |
| `new Hashids($salt, $minHashLength, $alphabet)` | `hashids.New(hashids.Config{Salt: salt, MinLength: n, Alphabet: alphabet})` |
| `$hashids->encode(1, 2, 3)` or `encode([1, 2, 3])` | `c.Encode(1, 2, 3)`, or `c.Encode(ids...)` |
| `encode('18446744073709551615')` | `c.EncodeUint64(math.MaxUint64)` |
| `encode('340282366920938463463374607431768211456')` | `n, _ := new(big.Int).SetString(s, 10)`, then `c.EncodeBig(n)` |
| `$hashids->decode($hash)` | `c.Decode(hash)` (`[]int64`), `c.DecodeUint64`, `c.DecodeBig` |
| `$hashids->decode($hash)[0]` | `c.DecodeID(hash)` |
| `$hashids->encodeHex($hex)` | `c.EncodeHex(hex)` |
| `$hashids->decodeHex($hash)` | `c.DecodeHex(hash)` |
| The constructor's default alphabet | `hashids.DefaultAlphabet`, or an empty `Alphabet` |
| `InvalidArgumentException` from the constructor | an error from `New` matching `hashids.ErrInvalidOption` |
| `HashidsInterface` | `*hashids.Codec` |
| `MathInterface`, `Gmp`, `BCMath`, the `gmp` or `bcmath` extension | nothing: Go uses integers and `math/big` |
| `GUARD_DIV`, `SEP_DIV`, `shuffle()`, `hash()`, `unhash()`, `multiByteSplit()` | nothing: steps inside `Encode` and `Decode` |

## What a call returns

PHP signals a problem with an empty value; Go returns an error.

| Input | PHP | Go |
| --- | --- | --- |
| `encode()` with no numbers | `''` | `ErrNoNumbers` |
| `encode(-1)` | `''` | `ErrInvalidNumber` |
| `encode(1.5)`, `encode(true)` | cast to a string | doesn't compile |
| `encodeHex('0x1f')` | `''` | `ErrInvalidHex` |
| `decode('invalid')` | `[]` | `ErrInvalidHash` |
| `decode('  jR  ')` | `[1]`: PHP trims whitespace | `ErrInvalidHash` |
| `decode($hash)` of a number above `PHP_INT_MAX` | a decimal string in the array | `ErrOutOfRange` from `Decode`; the number from `DecodeUint64` or `DecodeBig` |
| `decodeHex('lY5')`, the hash of 47 | `'f'` | `ErrInvalidHash`: only a string that `EncodeHex` gives back decodes |
| a hash longer than 4096 bytes | decoded, slowly | `ErrTooLong`; raise `Config.MaxBytes` up to 16384 if you need longer hashes |

Where PHP code checks for an empty result, check the error:

```php
$ids = Hashids::decode($hash);
if ($ids === []) {
    abort(404);
}
```

```go
id, err := laravelhashids.DecodeID(r, hash)
if err != nil {
	return web.Abort(http.StatusNotFound)
}
```

PHP uses an array's keys as positions; Go takes a list, so positions are the indices. A digit string in PHP
is read as a decimal with BCMath and, with a leading zero, as an octal number with GMP. Go reads what you
give `big.Int.SetString`: base 10 above.

## Settings PHP accepts and Go rejects

`New` returns an error for settings PHP accepts but can't use safely:

- a minimum length above 1024, or a negative one (PHP pads nothing);
- an alphabet with more than 256 unique characters;
- an alphabet with whitespace or a control character (PHP rejects only a space);
- a salt or an alphabet that isn't valid UTF-8;
- a salt with a line feed.

If one of your PHP connections uses such a setting, its hashes can't be reproduced in Go. Keep a
connection with valid settings for new hashes.

## The Laravel bridge

| PHP (vinkla/hashids) | Go (`laravelhashids`) |
| --- | --- |
| `composer require vinkla/hashids`, auto-discovered `HashidsServiceProvider` | `go get github.com/bowerbird-si/laravel-go-hashids`, then `laravelhashids.Package{}` in `laravel.Options.Packages` |
| `php artisan vendor:publish --provider="Vinkla\Hashids\HashidsServiceProvider"` | nothing to publish: Laravel for Go has no config files |
| `config/hashids.php` | the `HASHIDS_*` environment variables and `laravelhashids.New(func(cfg *hashids.ManagerConfig, env *config.Env) {…})` |
| `'default' => 'main'` | `cfg.Default = "main"`, or `HASHIDS_CONNECTION=main` |
| `'connections' => ['main' => ['salt' => …, 'length' => …, 'alphabet' => …]]` | `HASHIDS_SALT`, `HASHIDS_LENGTH`, `HASHIDS_ALPHABET`, or `cfg.Connections["main"] = hashids.Config{Salt: …, MinLength: …, Alphabet: …}` |
| `'connections' => ['alternative' => […]]` | `cfg.Connections["alternative"] = hashids.Config{…}` |
| `Hashids::encode($id)` | `laravelhashids.Encode(ctx, id)` |
| `Hashids::decode($hash)` | `laravelhashids.Decode(ctx, hash)`, or `DecodeID` for one id |
| `Hashids::encodeHex($hex)`, `Hashids::decodeHex($hash)` | `laravelhashids.EncodeHex(ctx, hex)`, `laravelhashids.DecodeHex(ctx, hash)` |
| `Hashids::connection('alternative')->encode($id)` | `c, err := laravelhashids.Connection(ctx, "alternative")`, then `c.Encode(id)` |
| `app('hashids')`, `HashidsManager` injected | `laravelhashids.From(ctx)`, a copy of the application's `*hashids.Manager`; Go has no container aliases |
| `app('hashids.connection')` | `laravelhashids.Connection(ctx, "")`; the class alias `Hashids\Hashids` has no counterpart |
| `app('hashids.factory')`, `HashidsFactory::make($config)` | `hashids.New(config)` |

`ctx` is the request's context: a `*web.Request` is one. See [Laravel for Go](laravel.md).

PHP's shipped config has no environment variables: you edit the published file. In Go, the `HASHIDS_*`
variables set the connection `main`, and code sets the rest. Laravel for Go trims each environment value
and strips its quotes; whitespace inside the quotes stays, so `HASHIDS_SALT=" My Project "` sets a salt
that starts and ends with a space.

PHP ships a second connection, `alternative`, with placeholder values; its length throws `TypeError` when
used. Go ships only `main`. An empty `Alphabet` in Go selects the default alphabet, where PHP's constructor
throws for an empty one.

## The manager

| PHP (`HashidsManager`) | Go (`*hashids.Manager`) |
| --- | --- |
| `new HashidsManager($config, $factory)` | `hashids.NewManager(hashids.ManagerConfig{…})`; `hashids.DefaultManagerConfig()` is the shipped config |
| `connection()` | `Default()`, or `Connection("")` |
| `connection('name')` | `Connection("name")`, a copy of the connection, which returns `ErrUnknownConnection` where PHP throws `InvalidArgumentException` |
| `getDefaultConnection()` | `DefaultName()` |
| `setDefaultConnection('name')` | `WithDefault("name")`, which returns another manager |
| `getConnections()` | `Names()`: every configured connection, not only the ones used so far |
| `getConnectionConfig('name')` | `Connection("name")`, then `.Config()`: the settings the codec uses, without repeated alphabet characters and without the name PHP adds |
| `getConfig()` | `Config()`, a copy of the settings |
| `getFactory()` | `hashids.New` |
| `encode`, `decode`, `encodeHex`, `decodeHex` through `__call` | `Encode`, `Decode`, `EncodeHex`, `DecodeHex` (and `EncodeUint64`, `DecodeUint64`, `EncodeBig`, `DecodeBig`, `DecodeID`) |
| `reconnect()`, `disconnect()` | nothing: connections are built once and never change |
| `extend('name', $resolver)`, the `driver` key | nothing: configure the connection in code before the app starts |

Connection names are literal in Go. PHP reads `'0'` as the default connection and a name with a dot as a path
into nested config; Go treats both as ordinary names.

## Differences in short

- Errors instead of empty results, and integers instead of mixed values.
- `Decode` doesn't trim, and checks the length of a hash first.
- `DecodeHex` decodes only a string that `EncodeHex` would give back for the hex it returns.
- Settings are checked when the program starts, and never change after.

The [README](https://github.com/bowerbird-si/laravel-go-hashids#differences-from-php) lists every
difference with its reason.
