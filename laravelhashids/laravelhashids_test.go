package laravelhashids_test

import (
	"context"
	"errors"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-hashids"
	"github.com/bowerbird-si/laravel-go-hashids/laravelhashids"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

var installed = laravelhashids.Package{}

// start builds an application with the package installed and returns its scoped context.
func start(t *testing.T, env map[string]string, options ...func(*laravel.Options)) (*laravel.App, context.Context) {
	t.Helper()
	opts := laravel.Options{Config: laraveltest.Config(), Env: config.NewEnv(env), Packages: []laravel.Package{installed}}
	for _, option := range options {
		option(&opts)
	}
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	return app, app.Context(context.Background())
}

// The zero package installs what vinkla/hashids ships: the connection `main` with PHP's values.
func TestDefaultInstall(t *testing.T) {
	_, ctx := start(t, nil)
	m := laravelhashids.From(ctx)
	if m == nil || m.DefaultName() != "main" || !slices.Equal(m.Names(), []string{"main"}) {
		t.Fatalf("installed %v with connections %v", m.DefaultName(), m.Names())
	}
	if got, err := laravelhashids.Encode(ctx, 1, 2, 3); err != nil || got != "o2fXhV" {
		t.Errorf("Encode(1, 2, 3) = %q, %v", got, err)
	}
	if numbers, err := laravelhashids.Decode(ctx, "o2fXhV"); err != nil || !slices.Equal(numbers, []int64{1, 2, 3}) {
		t.Errorf("Decode = %v, %v", numbers, err)
	}
	if id, err := laravelhashids.DecodeID(ctx, "jR"); err != nil || id != 1 {
		t.Errorf("DecodeID = %d, %v", id, err)
	}
	if hash, err := laravelhashids.EncodeUint64(ctx, math.MaxUint64); err != nil || hash != "AOo9Ql5nQR1VO" {
		t.Errorf("EncodeUint64 = %q, %v", hash, err)
	}
	if numbers, err := laravelhashids.DecodeUint64(ctx, "AOo9Ql5nQR1VO"); err != nil || !slices.Equal(numbers, []uint64{math.MaxUint64}) {
		t.Errorf("DecodeUint64 = %v, %v", numbers, err)
	}
	if hash, err := laravelhashids.EncodeHex(ctx, "deadbeef"); err != nil || hash != "wpVL4j9g" {
		t.Errorf("EncodeHex = %q, %v", hash, err)
	}
	if got, err := laravelhashids.DecodeHex(ctx, "wpVL4j9g"); err != nil || got != "deadbeef" {
		t.Errorf("DecodeHex = %q, %v", got, err)
	}
	// Each handle is a copy, so they are compared as connections.
	main, err := laravelhashids.Connection(ctx, "")
	if err != nil || main == nil || main.Config() != m.Default().Config() {
		t.Errorf(`Connection("") = %v, %v; want the default connection`, main, err)
	}
	if named, err := laravelhashids.Connection(ctx, "main"); err != nil || named == nil || named.Config() != main.Config() {
		t.Errorf(`Connection("main") = %v, %v; want the same connection`, named, err)
	}
	if _, err := laravelhashids.Connection(ctx, "nope"); !errors.Is(err, hashids.ErrUnknownConnection) {
		t.Errorf(`Connection("nope") = %v`, err)
	}
}

// The environment configures the shipped connection. The hashes are PHP's.
func TestEnvironment(t *testing.T) {
	for _, tt := range []struct {
		env     map[string]string
		numbers []int64
		want    string
	}{
		{map[string]string{"HASHIDS_SALT": "My Project"}, []int64{1, 2, 3}, "Z4UrtW"},
		{map[string]string{"HASHIDS_LENGTH": "10"}, []int64{1}, "VolejRejNm"},
		{map[string]string{"HASHIDS_ALPHABET": "abcdefghijklmnopqrstuvwxyz"}, []int64{1, 2, 3}, "mdfphx"},
	} {
		_, ctx := start(t, tt.env)
		if got, err := laravelhashids.Encode(ctx, tt.numbers...); err != nil || got != tt.want {
			t.Errorf("Encode(%v) with %v = %q, %v; want %q", tt.numbers, tt.env, got, err, tt.want)
		}
	}
	_, ctx := start(t, map[string]string{"HASHIDS_CONNECTION": "main", "HASHIDS_SALT": "My Project"})
	if m := laravelhashids.From(ctx); m.DefaultName() != "main" {
		t.Errorf("HASHIDS_CONNECTION: default is %q", m.DefaultName())
	}
}

func TestEnvironmentErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"length is not a number", map[string]string{"HASHIDS_LENGTH": "abc"}, []string{`HASHIDS_LENGTH is set to "abc", which isn't a length from 0 to 1024`}},
		{"length is negative", map[string]string{"HASHIDS_LENGTH": "-1"}, []string{`HASHIDS_LENGTH is set to "-1"`}},
		{"length is too long", map[string]string{"HASHIDS_LENGTH": "1025"}, []string{`HASHIDS_LENGTH is set to "1025"`}},
		{"alphabet has a space", map[string]string{"HASHIDS_ALPHABET": "a cdefghijklmnopq"}, []string{`laravelhashids: connection "main"`, "Alphabet contains a space"}},
		{"alphabet is too short", map[string]string{"HASHIDS_ALPHABET": "abc"}, []string{`laravelhashids: connection "main"`, "fewer than 16"}},
		{"unknown default connection", map[string]string{"HASHIDS_CONNECTION": "orders"}, []string{"laravelhashids:", `the default connection "orders" is not configured`}},
	} {
		app, err := laravel.New(laravel.Options{Config: laraveltest.Config(), Env: config.NewEnv(tt.env), Packages: []laravel.Package{installed}})
		if err == nil {
			_ = app.Close()
			t.Errorf("%s: the application started", tt.name)
			continue
		}
		for _, want := range tt.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q is not in the error: %v", tt.name, want, err)
			}
		}
	}
}

// Code adds connections and decides over the environment.
func TestCodeConfiguration(t *testing.T) {
	configured := laravelhashids.New(func(cfg *hashids.ManagerConfig, env *config.Env) {
		cfg.Connections["orders"] = hashids.Config{Salt: env.Require("HASHIDS_ORDERS_SALT"), MinLength: 10}
		cfg.Connections["main"] = hashids.Config{Salt: "My Project"}
		cfg.Default = "orders"
	})
	_, ctx := start(t, map[string]string{"HASHIDS_SALT": "environment", "HASHIDS_CONNECTION": "main", "HASHIDS_ORDERS_SALT": "orders"},
		func(o *laravel.Options) { o.Packages = []laravel.Package{configured} })
	m := laravelhashids.From(ctx)
	if m.DefaultName() != "orders" || !slices.Equal(m.Names(), []string{"main", "orders"}) {
		t.Fatalf("default %q, connections %v", m.DefaultName(), m.Names())
	}
	if got, err := laravelhashids.Encode(ctx, 1); err != nil || got != "pw9vVbv1ko" {
		t.Errorf("Encode(1) on the default connection = %q, %v; want the orders hash", got, err)
	}
	main, err := laravelhashids.Connection(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := main.Encode(1, 2, 3); got != "Z4UrtW" {
		t.Errorf("the environment's salt won over the code's: main gives %q", got)
	}
	// A nil function is ignored.
	if _, ctx := start(t, nil, func(o *laravel.Options) { o.Packages = []laravel.Package{laravelhashids.New(nil)} }); ctx == nil {
		t.Fatal("no context")
	}
}

// One Package value serves several applications, each with its own environment.
func TestPackageServesTwoApplications(t *testing.T) {
	pkg := laravelhashids.New()
	_, first := start(t, map[string]string{"HASHIDS_SALT": "first"}, func(o *laravel.Options) { o.Packages = []laravel.Package{pkg} })
	_, second := start(t, map[string]string{"HASHIDS_SALT": "second"}, func(o *laravel.Options) { o.Packages = []laravel.Package{pkg} })
	a, _ := laravelhashids.Encode(first, 1)
	b, _ := laravelhashids.Encode(second, 1)
	if a == b {
		t.Errorf("both applications give %q: they share state", a)
	}
	if maps.Equal(laravelhashids.From(first).Config().Connections, laravelhashids.From(second).Config().Connections) {
		t.Error("Config compares equal across applications")
	}
}

func TestInstallingTwiceFails(t *testing.T) {
	app, err := laravel.New(laravel.Options{Config: laraveltest.Config(), Env: config.NewEnv(nil), Packages: []laravel.Package{installed, laravelhashids.Package{}}})
	if err == nil {
		_ = app.Close()
		t.Fatal("two installs of the package in one application started")
	}
	if !strings.Contains(err.Error(), "laravelhashids.Package") || !strings.Contains(err.Error(), "services") {
		t.Errorf("the error doesn't name the package and the problem: %v", err)
	}
}

var userRoutes = func(o *laravel.Options) {
	o.Routes = laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
		route.Get("/users/{user}", func(r *web.Request) *web.Response {
			id, err := laravelhashids.DecodeID(r, r.PathValue("user"))
			if err != nil {
				return web.Abort(http.StatusNotFound)
			}
			// A hash is an id, not a permission: the handler would load and authorise the user here.
			return web.Text("user " + strconv.FormatInt(id, 10))
		})
	}}
}

// One real flow: a route decodes its parameter with the default connection.
func TestRouteDecodesParameter(t *testing.T) {
	app, ctx := start(t, map[string]string{"HASHIDS_SALT": "My Project"}, userRoutes)
	hash, err := laravelhashids.Encode(ctx, 4815162342)
	if err != nil || hash != "7lbrDq0" {
		t.Fatalf("Encode(4815162342) = %q, %v", hash, err)
	}
	for path, want := range map[string]int{
		"/users/" + hash:                  http.StatusOK,
		"/users/jR":                       http.StatusNotFound,
		"/users/" + hash + "%20":          http.StatusNotFound,
		"/users/" + strings.ToLower(hash): http.StatusNotFound,
	} {
		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != want {
			t.Errorf("%s: status %d, want %d: %s", path, response.Code, want, response.Body)
		}
		if want == http.StatusOK && response.Body.String() != "user 4815162342" {
			t.Errorf("%s: body %q", path, response.Body)
		}
	}
}

func TestFromOutsideAnApplicationPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("From did not panic outside an application")
		}
	}()
	laravelhashids.From(context.Background())
}

// From returns a copy of the application's manager. Assigning through it changes the copy only,
// so the package functions keep using the application's connections.
func TestFromHandsOutACopy(t *testing.T) {
	_, ctx := start(t, map[string]string{"HASHIDS_SALT": "My Project"})
	salted, err := laravelhashids.Encode(ctx, 1)
	if err != nil || salted != "EV" {
		t.Fatalf("Encode(1) = %q, %v; want EV", salted, err)
	}
	unsalted, err := hashids.NewManager(hashids.DefaultManagerConfig())
	if err != nil {
		t.Fatal(err)
	}
	*laravelhashids.From(ctx) = *unsalted
	if got, err := laravelhashids.Encode(ctx, 1); err != nil || got != salted {
		t.Errorf("after overwriting the manager From gave, Encode(1) = %q, %v; want %q", got, err, salted)
	}
	if got, err := laravelhashids.DecodeID(ctx, "EV"); err != nil || got != 1 {
		t.Errorf("after overwriting it, DecodeID(%q) = %d, %v", "EV", got, err)
	}
	if m := laravelhashids.From(ctx); m.DefaultName() != "main" || m.Config().Connections["main"].Salt != "My Project" {
		t.Errorf("From gives a manager configured as %v", m.Config())
	}
}

// From gives a copy of the installed manager, not a manager rebuilt from its settings: every
// copy shares the installed connections, where a rebuilt manager has its own.
func TestFromCopiesTheInstalledManager(t *testing.T) {
	_, ctx := start(t, nil)
	codecs := func(m *hashids.Manager) uintptr {
		return reflect.ValueOf(m).Elem().FieldByName("codecs").Pointer()
	}
	first, second := laravelhashids.From(ctx), laravelhashids.From(ctx)
	if codecs(first) == 0 || codecs(first) != codecs(second) {
		t.Error("two calls of From don't share the installed connections")
	}
	if first == second {
		t.Error("From hands out the installed manager itself")
	}
	rebuilt, err := hashids.NewManager(first.Config())
	if err != nil {
		t.Fatal(err)
	}
	if codecs(first) == codecs(rebuilt) {
		t.Error("a manager rebuilt from the settings shares the connections, so the test can't tell a copy from a rebuild")
	}
}
