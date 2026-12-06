package hashids

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestManager(t *testing.T) {
	cfg := DefaultManagerConfig()
	cfg.Connections["orders"] = Config{Salt: "orders", MinLength: 8}
	m, err := NewManager(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if m.DefaultName() != "main" {
		t.Errorf("DefaultName() = %q", m.DefaultName())
	}
	if got := m.Names(); !slices.Equal(got, []string{"main", "orders"}) {
		t.Errorf("Names() = %v", got)
	}
	main, err := m.Connection("")
	if err != nil || main != m.Default() {
		t.Errorf(`Connection("") = %v, %v; want the default connection`, main, err)
	}
	orders, err := m.Connection("orders")
	if err != nil || orders == nil || orders == m.Default() {
		t.Errorf(`Connection("orders") = %v, %v; want a connection of its own`, orders, err)
	}
	if _, err := m.Connection("unknown"); !errors.Is(err, ErrUnknownConnection) {
		t.Errorf("Connection(\"unknown\"): %v", err)
	}

	// PHP's setDefaultConnection changes the config; WithDefault returns another manager.
	other, err := m.WithDefault("orders")
	if err != nil {
		t.Fatal(err)
	}
	if other.DefaultName() != "orders" || other.Default() != orders || m.DefaultName() != "main" {
		t.Errorf("WithDefault: %q against %q", other.DefaultName(), m.DefaultName())
	}
	if _, err := m.WithDefault("unknown"); !errors.Is(err, ErrUnknownConnection) {
		t.Errorf("WithDefault(\"unknown\"): %v", err)
	}

	// PHP's getConfig returns the live repository; Config returns a copy.
	got := m.Config()
	if got.Default != "main" || got.Connections["orders"].Salt != "orders" || got.Connections["orders"].MinLength != 8 {
		t.Errorf("Config() = %v", got)
	}
	got.Connections["orders"] = Config{}
	if again := m.Config(); again.Connections["orders"].Salt != "orders" {
		t.Error("Config() returned the manager's own map")
	}

	// PHP's __call forwards to the default connection.
	hash, err := m.Encode(1, 2, 3)
	if err != nil || hash != "o2fXhV" {
		t.Errorf("Encode(1, 2, 3) = %q, %v", hash, err)
	}
	if numbers, err := m.Decode(hash); err != nil || !slices.Equal(numbers, []int64{1, 2, 3}) {
		t.Errorf("Decode(%q) = %v, %v", hash, numbers, err)
	}
	if id, err := m.DecodeID("jR"); err != nil || id != 1 {
		t.Errorf("DecodeID(%q) = %d, %v", "jR", id, err)
	}
	if got, err := m.EncodeUint64(1, 2, 3); err != nil || got != hash {
		t.Errorf("EncodeUint64 = %q, %v", got, err)
	}
	if numbers, err := m.DecodeUint64(hash); err != nil || !slices.Equal(numbers, []uint64{1, 2, 3}) {
		t.Errorf("DecodeUint64(%q) = %v, %v", hash, numbers, err)
	}
	if got, err := m.EncodeHex("deadbeef"); err != nil || got != "wpVL4j9g" {
		t.Errorf("EncodeHex = %q, %v", got, err)
	}
	if got, err := m.DecodeHex("wpVL4j9g"); err != nil || got != "deadbeef" {
		t.Errorf("DecodeHex = %q, %v", got, err)
	}
}

func TestManagerConfig(t *testing.T) {
	// PHP ships `default => main` and one connection `main` with empty salt and length 0.
	got := DefaultManagerConfig()
	if got.Default != "main" || len(got.Connections) != 1 || got.Connections["main"] != (Config{}) {
		t.Errorf("DefaultManagerConfig() = %v", got)
	}

	m, err := NewManager(ManagerConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if m.DefaultName() != "main" || !slices.Equal(m.Names(), []string{"main"}) {
		t.Errorf("a zero ManagerConfig gives %q %v", m.DefaultName(), m.Names())
	}
	if hash, err := m.Encode(1); err != nil || hash != "jR" {
		t.Errorf("Encode(1) = %q, %v", hash, err)
	}

	for name, cfg := range map[string]ManagerConfig{
		"default not configured":       {Default: "orders", Connections: map[string]Config{"main": {}}},
		"connection without name":      {Connections: map[string]Config{"": {}}},
		"connection with a bad config": {Connections: map[string]Config{"main": {}, "orders": {Alphabet: "abc"}}},
	} {
		m, err := NewManager(cfg)
		if err == nil || m != nil {
			t.Errorf("%s: NewManager() = %v, %v", name, m, err)
		}
	}
	_, err = NewManager(ManagerConfig{Default: "orders"})
	if !errors.Is(err, ErrUnknownConnection) {
		t.Errorf("a default connection that isn't configured: %v", err)
	}
	_, err = NewManager(ManagerConfig{Connections: map[string]Config{"orders": {Alphabet: "abc"}}})
	if !errors.Is(err, ErrInvalidOption) {
		t.Errorf("a connection with a bad config: %v", err)
	}
}

func TestNilManager(t *testing.T) {
	var nilManager *Manager
	for name, m := range map[string]*Manager{"nil": nilManager, "zero": {}} {
		want := ErrInvalidOption
		if m != nil {
			want = ErrUnknownConnection // a zero Manager has no connections
		}
		for _, connection := range []string{"", "main"} {
			if codec, err := m.Connection(connection); codec != nil || !errors.Is(err, want) {
				t.Errorf("Connection(%q) on a %s Manager = %v, %v; want %v", connection, name, codec, err, want)
			}
		}
		// The forwarded calls refuse too: a nil or zero Manager never falls back to an unsalted default.
		checks := map[string]func() error{
			"Encode":       func() error { _, err := m.Encode(1); return err },
			"EncodeUint64": func() error { _, err := m.EncodeUint64(1); return err },
			"Decode":       func() error { _, err := m.Decode("jR"); return err },
			"DecodeUint64": func() error { _, err := m.DecodeUint64("jR"); return err },
			"DecodeID":     func() error { _, err := m.DecodeID("jR"); return err },
			"EncodeHex":    func() error { _, err := m.EncodeHex("ff"); return err },
			"DecodeHex":    func() error { _, err := m.DecodeHex("jR"); return err },
		}
		for op, check := range checks {
			if err := check(); !errors.Is(err, want) {
				t.Errorf("%s on a %s Manager: %v; want %v", op, name, err, want)
			}
		}
	}
	config := nilManager.Config()
	if nilManager.Default() != nil || nilManager.DefaultName() != "" || nilManager.Names() != nil || config.Default != "" || config.Connections != nil {
		t.Error("a nil Manager is not empty")
	}
	if other, err := nilManager.WithDefault("main"); other != nil || !errors.Is(err, ErrInvalidOption) {
		t.Errorf("WithDefault on a nil Manager = %v, %v", other, err)
	}
}

func TestManagerFormattingKeepsSaltsOut(t *testing.T) {
	cfg := DefaultManagerConfig()
	cfg.Connections["orders"] = Config{Salt: "a secret salt"}
	m, err := NewManager(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		cfg.String(), cfg.GoString(), cfg.LogValue().String(),
		m.String(), m.GoString(), m.LogValue().String(),
		(&ManagerConfig{}).String(), fmt.Sprint((*Manager)(nil), *m, &cfg),
	} {
		if !strings.Contains(text, "ManagerConfig{") && !strings.Contains(text, "Manager(") && !strings.Contains(text, "<nil>") {
			t.Errorf("%q is not a description", text)
		}
		if strings.Contains(text, "a secret") {
			t.Errorf("%q names the salt", text)
		}
	}
}
