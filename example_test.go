package hashids_test

import (
	"errors"
	"fmt"
	"log"
	"math/big"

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

func ExampleNew() {
	// The zero Config is PHP's default: no salt, no minimum length, the default alphabet.
	c, err := hashids.New(hashids.Config{})
	if err != nil {
		log.Fatal(err)
	}
	hash, _ := c.Encode(1)
	fmt.Println(hash)

	padded, _ := hashids.New(hashids.Config{MinLength: 10})
	hash, _ = padded.Encode(1)
	fmt.Println(hash)

	lower, _ := hashids.New(hashids.Config{Alphabet: "abcdefghijklmnopqrstuvwxyz"})
	hash, _ = lower.Encode(1, 2, 3)
	fmt.Println(hash)
	// Output:
	// jR
	// VolejRejNm
	// mdfphx
}

func ExampleCodec_Encode() {
	c, _ := hashids.New(hashids.Config{Salt: "My Project"})
	hash, _ := c.Encode(1, 2, 3)
	fmt.Println(hash)
	// Output: Z4UrtW
}

func ExampleCodec_Decode() {
	c, _ := hashids.New(hashids.Config{})
	numbers, _ := c.Decode("o2fXhV")
	fmt.Println(numbers)
	// Output: [1 2 3]
}

func ExampleCodec_DecodeID() {
	c, _ := hashids.New(hashids.Config{})
	id, err := c.DecodeID("jR")
	fmt.Println(id, err)

	// A hash is decoded as it is: whitespace around it makes it invalid.
	_, err = c.DecodeID("  jR  ")
	fmt.Println(errors.Is(err, hashids.ErrInvalidHash))
	// Output:
	// 1 <nil>
	// true
}

func ExampleCodec_EncodeUint64() {
	c, _ := hashids.New(hashids.Config{Salt: "this is my salt"})
	hash, _ := c.EncodeUint64(18446744073709551615)
	fmt.Println(hash)
	// Output: zXVjmzBamYlqX
}

func ExampleCodec_EncodeBig() {
	c, _ := hashids.New(hashids.Config{})
	// PHP encodes such a number from its decimal digits.
	value, _ := new(big.Int).SetString("340282366920938463463374607431768211456", 10)
	hash, _ := c.EncodeBig(value)
	fmt.Println(hash)
	// Output: x6yAV3RXwvrB4x7x4jovKBYyJ
}

func ExampleCodec_EncodeHex() {
	c, _ := hashids.New(hashids.Config{})
	hash, _ := c.EncodeHex("507f1f77bcf86cd799439011")
	fmt.Println(hash)
	hex, _ := c.DecodeHex(hash)
	fmt.Println(hex)
	// Output:
	// y42LW46J9luq3Xq9XMly
	// 507f1f77bcf86cd799439011
}

func ExampleCodec_DecodeHex() {
	c, _ := hashids.New(hashids.Config{})
	hex, err := c.DecodeHex("wpVL4j9g")
	fmt.Println(hex, err)

	// "lY5" is the hash of 47, not a hash EncodeHex made. PHP returns "f".
	_, err = c.DecodeHex("lY5")
	fmt.Println(errors.Is(err, hashids.ErrInvalidHash))
	// Output:
	// deadbeef <nil>
	// true
}

func ExampleNewManager() {
	config := hashids.DefaultManagerConfig()
	config.Connections["orders"] = hashids.Config{Salt: "orders", MinLength: 10}
	m, err := hashids.NewManager(config)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(m.DefaultName())
	orders, _ := m.Connection("orders")
	hash, _ := orders.Encode(1)
	fmt.Println(hash)
	hash, _ = m.Encode(1)
	fmt.Println(hash)
	// Output:
	// main
	// pw9vVbv1ko
	// jR
}

func ExampleManager_WithDefault() {
	config := hashids.DefaultManagerConfig()
	config.Connections["orders"] = hashids.Config{Salt: "orders", MinLength: 10}
	m, _ := hashids.NewManager(config)

	orders, _ := m.WithDefault("orders")
	hash, _ := orders.Encode(1)
	fmt.Println(orders.DefaultName(), hash)
	// The first manager keeps its default.
	hash, _ = m.Encode(1)
	fmt.Println(m.DefaultName(), hash)
	// Output:
	// orders pw9vVbv1ko
	// main jR
}
