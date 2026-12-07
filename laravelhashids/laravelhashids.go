// Package laravelhashids installs hashids connections in a Laravel for Go application: PHP's
// HashidsServiceProvider and Hashids facade of vinkla/hashids.
//
// Hashids is obfuscation, not encryption. A decoded hash is never a permission check: look the
// record up and authorise it as with any other id. A hash that comes from a URL is untrusted
// input: an invalid one gives an error that matches hashids.ErrInvalidHash, and no decode error
// repeats the hash.
package laravelhashids

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/bowerbird-si/laravel-go-hashids"
	"go.laravel.com"
	"go.laravel.com/config"
)

// Package registers the connections. Its zero value installs the config vinkla/hashids ships:
// the default connection "main", with no salt, no minimum length and the default alphabet.
//
// The environment configures it: HASHIDS_CONNECTION names the default connection, and
// HASHIDS_SALT, HASHIDS_LENGTH and HASHIDS_ALPHABET set the connection "main". To add
// connections, pass a function to New.
type Package struct {
	configure []func(cfg *hashids.ManagerConfig, env *config.Env)
}

// New returns the package. Each function runs after the environment is read, so code decides:
// it can add connections and change the default one.
//
//	laravelhashids.New(func(cfg *hashids.ManagerConfig, env *config.Env) {
//		cfg.Connections["orders"] = hashids.Config{Salt: env.Require("HASHIDS_ORDERS_SALT"), MinLength: 10}
//	})
func New(configure ...func(cfg *hashids.ManagerConfig, env *config.Env)) Package {
	return Package{configure: slices.Clone(configure)}
}

// services is what Register installs. The type belongs to this package, so the application finds
// it with From and no other package can register it.
type services struct {
	manager *hashids.Manager
}

// Register builds every connection and installs the manager. A bad connection stops the
// application here, before it serves. Laravel may call Register more than once for one Package,
// so it keeps nothing on the package: one Package value serves several applications.
func (p Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := hashids.DefaultManagerConfig()
	if name := env.String("HASHIDS_CONNECTION", ""); name != "" {
		cfg.Default = name
	}
	main := cfg.Connections["main"]
	main.Salt = env.String("HASHIDS_SALT", main.Salt)
	main.MinLength = env.Value("HASHIDS_LENGTH", main.MinLength, parseLength)
	if alphabet := env.String("HASHIDS_ALPHABET", ""); alphabet != "" {
		main.Alphabet = alphabet
	}
	cfg.Connections["main"] = main
	for _, configure := range p.configure {
		if configure != nil {
			configure(&cfg, env)
		}
	}
	manager, err := hashids.NewManager(cfg)
	if err != nil {
		return fmt.Errorf("laravelhashids: %w", err)
	}
	app.Services(&services{manager: manager})
	return nil
}

// parseLength reads HASHIDS_LENGTH. An invalid value is reported at startup by the framework,
// with the value, so it holds no secret.
func parseLength(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 || n > hashids.MaxMinLength {
		return 0, fmt.Errorf("isn't a length from 0 to %d", hashids.MaxMinLength)
	}
	return n, nil
}

// From returns the application's connections: PHP's container binding `hashids`. Like
// laravel.ServicesOf, it panics when ctx has no application scope or the package isn't installed.
//
// The Manager is a copy of the application's, made for each call: assigning through the pointer
// changes that copy only, so the connections never change while the application runs.
func From(ctx context.Context) *hashids.Manager {
	stored := laravel.ServicesOf[*services](ctx).manager
	manager := *stored
	return &manager
}

// Connection returns a named connection, or the default one when name is empty. PHP:
// Hashids::connection($name).
func Connection(ctx context.Context, name string) (*hashids.Codec, error) {
	return From(ctx).Connection(name)
}

// Encode encodes numbers with the default connection. PHP: Hashids::encode(...$numbers).
func Encode(ctx context.Context, numbers ...int64) (string, error) {
	return From(ctx).Encode(numbers...)
}

// EncodeUint64 is Encode for numbers up to math.MaxUint64.
func EncodeUint64(ctx context.Context, numbers ...uint64) (string, error) {
	return From(ctx).EncodeUint64(numbers...)
}

// Decode decodes a hash with the default connection. PHP: Hashids::decode($hash).
//
// A hash decodes only when the connection would encode its numbers to exactly that string; any
// other gives an error that matches hashids.ErrInvalidHash. That says nothing about the number: a
// hash of another connection can decode, to another number. See hashids.Codec.Decode.
func Decode(ctx context.Context, hash string) ([]int64, error) {
	return From(ctx).Decode(hash)
}

// DecodeUint64 is Decode for numbers up to math.MaxUint64.
func DecodeUint64(ctx context.Context, hash string) ([]uint64, error) {
	return From(ctx).DecodeUint64(hash)
}

// DecodeID decodes a hash of one number with the default connection, such as a route parameter.
// A hash that isn't what the connection would encode for exactly one number gives an error that
// matches hashids.ErrInvalidHash.
func DecodeID(ctx context.Context, hash string) (int64, error) {
	return From(ctx).DecodeID(hash)
}

// EncodeHex encodes a hexadecimal string with the default connection. PHP:
// Hashids::encodeHex($str).
func EncodeHex(ctx context.Context, hex string) (string, error) {
	return From(ctx).EncodeHex(hex)
}

// DecodeHex decodes a hash from EncodeHex with the default connection. PHP:
// Hashids::decodeHex($hash).
//
// A hash that isn't what the connection's EncodeHex would write gives an error that matches
// hashids.ErrInvalidHash.
func DecodeHex(ctx context.Context, hash string) (string, error) {
	return From(ctx).DecodeHex(hash)
}
