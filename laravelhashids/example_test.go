package laravelhashids_test

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"

	"github.com/bowerbird-si/laravel-go-hashids"
	"github.com/bowerbird-si/laravel-go-hashids/laravelhashids"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// The quick start of the Laravel guide: the README shows this example, and CI runs it.
func Example() {
	app, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"HASHIDS_SALT": "My Project"}),
		Packages: []laravel.Package{laravelhashids.Package{}},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	ctx := app.Context(context.Background())

	hash, _ := laravelhashids.Encode(ctx, 1, 2, 3)
	fmt.Println(hash)
	numbers, _ := laravelhashids.Decode(ctx, hash)
	fmt.Println(numbers)
	// Output:
	// Z4UrtW
	// [1 2 3]
}

func ExampleDecodeID() {
	app, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"HASHIDS_SALT": "My Project"}),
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
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()

	for _, path := range []string{"/users/7lbrDq0", "/users/jR"} {
		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code == http.StatusOK {
			fmt.Println(path, response.Body)
		} else {
			fmt.Println(path, response.Code)
		}
	}
	// Output:
	// /users/7lbrDq0 user 4815162342
	// /users/jR 404
}

func ExampleNew() {
	pkg := laravelhashids.New(func(cfg *hashids.ManagerConfig, env *config.Env) {
		cfg.Connections["orders"] = hashids.Config{Salt: env.Require("HASHIDS_ORDERS_SALT"), MinLength: 10}
	})
	_ = pkg
}

func ExampleConnection() {
	// A route parameter is a hash of one number. The hash is an id, not a permission.
	laravel.Run(laravel.Options{
		Packages: []laravel.Package{laravelhashids.New(func(cfg *hashids.ManagerConfig, _ *config.Env) {
			cfg.Connections["users"] = hashids.Config{Salt: "users"}
		})},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/users/{user}", func(r *web.Request) *web.Response {
				encoder, err := laravelhashids.Connection(r, "users")
				if err != nil {
					return web.Abort(http.StatusInternalServerError)
				}
				id, err := encoder.DecodeID(r.PathValue("user"))
				if err != nil {
					return web.Abort(http.StatusNotFound)
				}
				return web.Text(fmt.Sprintf("user %d", id))
			})
		}},
	})
}
