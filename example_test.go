package hashids_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-hashids"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	fmt.Println(hashids.Version != "")
	// Output: true
}
