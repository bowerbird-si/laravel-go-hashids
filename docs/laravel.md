# Laravel for Go

The `laravelhashids` package installs hashids connections in a Laravel for Go app, configured from the environment and from code.

## Install the package

```go
import (
	"github.com/bowerbird-si/laravel-go-hashids/laravelhashids"
	"go.laravel.com"
)

laravel.Run(laravel.Options{
	Packages: []laravel.Package{laravelhashids.Package{}},
	// Routes, Views, …
})
```

`laravelhashids.Package{}` installs the connection `main`, configured by the environment.

## The environment

| Variable | Sets | Default |
| --- | --- | --- |
| `HASHIDS_SALT` | The salt of `main` | none |
| `HASHIDS_LENGTH` | The minimum length of `main`, 0 to 1024 | 0 |
| `HASHIDS_ALPHABET` | The alphabet of `main` | `hashids.DefaultAlphabet` |
| `HASHIDS_CONNECTION` | The name of the default connection | `main` |

```sh
HASHIDS_SALT="My Project"
HASHIDS_LENGTH=8
```

The framework trims and unquotes each value, so a salt that starts or ends with a space can't come from the
environment: set it in code.

## Connections in code

Pass functions to `laravelhashids.New` to add connections or change the default one. They run after the
environment is read, so code has the last word:

```go
hashidsPackage := laravelhashids.New(func(cfg *hashids.ManagerConfig, env *config.Env) {
	cfg.Connections["orders"] = hashids.Config{Salt: env.Require("HASHIDS_ORDERS_SALT"), MinLength: 10}
	cfg.Connections["users"] = hashids.Config{Salt: env.Require("HASHIDS_USERS_SALT")}
})

laravel.Run(laravel.Options{
	Packages: []laravel.Package{hashidsPackage},
})
```

`env.Require` reports a missing variable when the application starts.

Every connection is built when the application starts. A bad one, such as an alphabet with a space, an
invalid `HASHIDS_LENGTH` or a default connection that isn't configured, stops the start with an error that
names it. Connections don't change while the application runs.

## Encode and decode

The package functions take the request's context and use the default connection:

```go
hash, err := laravelhashids.Encode(ctx, 1, 2, 3)    // "Z4UrtW" with HASHIDS_SALT="My Project"
numbers, err := laravelhashids.Decode(ctx, hash)    // [1 2 3]
```

| Function | Does |
| --- | --- |
| `Encode(ctx, numbers...)`, `EncodeUint64` | Encode with the default connection |
| `Decode(ctx, hash)`, `DecodeUint64` | Decode with the default connection |
| `DecodeID(ctx, hash)` | Decode a hash of one number |
| `EncodeHex(ctx, hex)`, `DecodeHex(ctx, hash)` | Hexadecimal strings |
| `Connection(ctx, name)` | A named connection's `*hashids.Codec`; an empty name is the default |
| `From(ctx)` | The application's `*hashids.Manager`, for everything else |

A `*web.Request` is a context. Like `laravel.ServicesOf`, these functions panic when the context has no
application or the package isn't installed.

## A route parameter

```go
route.Get("/users/{user}", func(r *web.Request) *web.Response {
	id, err := laravelhashids.DecodeID(r, r.PathValue("user"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	// A hash is an id, not a permission: load the user and authorise the request here.
	return web.Text(fmt.Sprintf("user %d", id))
})
```

With `HASHIDS_SALT="My Project"`, `/users/7lbrDq0` answers `user 4815162342`, and any other parameter is a
404. A hash with whitespace or a changed letter is not a hash of the connection, so it is a 404 too.

Answer every invalid hash the same way, and answer a hash of a record the user may not see the same way
as one that doesn't exist. Decoding tells you which id was asked for, not whether the request may have it.

To decode with another connection:

```go
users, err := laravelhashids.Connection(r, "users")
if err != nil {
	return web.Abort(http.StatusInternalServerError)
}
id, err := users.DecodeID(r.PathValue("user"))
```

## In a link

Encode the id where you build the URL:

```go
hash, err := laravelhashids.Encode(r, user.ID)
if err != nil {
	return web.Fail(err)
}
url := "/users/" + hash
```
