package hashids

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math/big"
	"slices"
	"strings"
)

// ManagerConfig is PHP's config/hashids.php: the default connection's name and every connection.
type ManagerConfig struct {
	// Default is the name of the connection that Manager's Encode and Decode methods use. PHP:
	// `default`. An empty Default is "main".
	Default string
	// Connections maps a connection name to its settings. PHP: `connections`. A nil map is the
	// connection "main" with a zero Config.
	Connections map[string]Config
}

// DefaultManagerConfig returns the config vinkla/hashids ships: the default connection is "main",
// with no salt, no minimum length and the default alphabet.
func DefaultManagerConfig() ManagerConfig {
	return ManagerConfig{Default: "main", Connections: map[string]Config{"main": {}}}
}

// String lists the connections by name. Salts are left out.
func (c ManagerConfig) String() string {
	names := slices.Sorted(maps.Keys(c.Connections))
	for i, name := range names {
		names[i] = fmt.Sprintf("%q", name)
	}
	return fmt.Sprintf("ManagerConfig{Default:%q Connections:[%s]}", c.name(), strings.Join(names, " "))
}

// GoString is used by fmt's %#v verb. Salts are left out.
func (c ManagerConfig) GoString() string {
	return "hashids." + c.String()
}

// LogValue logs the config by connection name. Salts are left out.
func (c ManagerConfig) LogValue() slog.Value {
	return slog.StringValue(c.String())
}

// Format writes the same description as String for every verb, so no format string can print a
// salt.
func (c ManagerConfig) Format(f fmt.State, verb rune) {
	describe(f, verb, c.String(), c.GoString())
}

// name is the default connection's name, with an empty one read as "main".
func (c ManagerConfig) name() string {
	if c.Default == "" {
		return "main"
	}
	return c.Default
}

// Manager holds named Codecs and forwards to the default one: PHP's HashidsManager. It is
// immutable after NewManager and safe for concurrent use. Methods on a nil Manager return
// ErrInvalidOption, and Default on a nil Manager returns a nil Codec. Connection and Default
// hand out a handle of the caller's own: overwriting it changes nothing in the Manager.
type Manager struct {
	cfg    ManagerConfig
	codecs map[string]*Codec
}

// NewManager builds every connection in cfg, so a bad connection fails here, at startup, rather
// than on first use. It returns a nil Manager and every problem it found: the default connection
// has to be one of the connections. PHP: `new HashidsManager($config, $factory)`, which builds
// a connection when it's first used.
func NewManager(cfg ManagerConfig) (*Manager, error) {
	if len(cfg.Connections) == 0 {
		cfg.Connections = map[string]Config{"main": {}}
	}
	m := &Manager{
		cfg:    ManagerConfig{Default: cfg.name(), Connections: map[string]Config{}},
		codecs: make(map[string]*Codec, len(cfg.Connections)),
	}
	var problems []error
	for _, name := range slices.Sorted(maps.Keys(cfg.Connections)) {
		if name == "" {
			problems = append(problems, fmt.Errorf("%w: a connection has no name", ErrInvalidOption))
			continue
		}
		codec, err := New(cfg.Connections[name])
		if err != nil {
			problems = append(problems, fmt.Errorf("connection %q: %w", name, err))
			continue
		}
		m.codecs[name] = codec
		m.cfg.Connections[name] = codec.Config()
	}
	if _, ok := m.codecs[m.cfg.Default]; !ok {
		problems = append(problems, fmt.Errorf("%w: the default connection %q is not configured", ErrUnknownConnection, m.cfg.Default))
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return m, nil
}

// Connection returns the named connection, or the default one when name is empty. PHP:
// connection($name). An unknown name returns ErrUnknownConnection, and so does the default
// connection of a zero Manager.
//
// The handle is a copy: assigning through it, `*codec = other`, changes the handle only. The
// Codec's methods work on it as on the manager's own connection.
func (m *Manager) Connection(name string) (*Codec, error) {
	if m == nil {
		return nil, ErrInvalidOption
	}
	if name == "" {
		name = m.cfg.Default
	}
	codec, ok := m.codecs[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownConnection, name)
	}
	return handle(codec), nil
}

// Default returns the default connection: PHP's connection() without a name. It is nil for a nil
// or zero Manager; use Connection when a missing connection must be an error. Like Connection,
// it hands out a copy, so that overwriting the handle leaves the Manager as it is.
func (m *Manager) Default() *Codec {
	if m == nil {
		return nil
	}
	codec := m.codecs[m.cfg.Default]
	if codec == nil {
		return nil
	}
	return handle(codec)
}

// handle is a Codec the caller may overwrite. A pointer to the Manager's own Codec would let
// `*codec = other` change what the Manager, and every Manager it was copied into, encodes with.
// The copy shares the Codec's tables, which nothing mutates.
func handle(codec *Codec) *Codec {
	copy := *codec
	return &copy
}

// DefaultName returns the default connection's name. PHP: getDefaultConnection().
func (m *Manager) DefaultName() string {
	if m == nil {
		return ""
	}
	return m.cfg.Default
}

// WithDefault returns a Manager with the same connections and another default connection: PHP's
// setDefaultConnection($name), which changes the config in place.
func (m *Manager) WithDefault(name string) (*Manager, error) {
	if m == nil {
		return nil, ErrInvalidOption
	}
	if _, ok := m.codecs[name]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownConnection, name)
	}
	other := *m
	other.cfg.Default = name
	return &other, nil
}

// Names returns the connection names in ascending order. PHP: getConnections(), which lists the
// connections used so far.
func (m *Manager) Names() []string {
	if m == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(m.codecs))
}

// Config returns a copy of the config: every connection with the settings its Codec uses. PHP:
// getConfig(), which returns the live config repository.
func (m *Manager) Config() ManagerConfig {
	if m == nil {
		return ManagerConfig{}
	}
	return ManagerConfig{Default: m.cfg.Default, Connections: maps.Clone(m.cfg.Connections)}
}

// String describes the manager. Salts are left out.
func (m Manager) String() string {
	return "hashids.Manager" + m.cfg.String()
}

// GoString is used by fmt's %#v verb. Salts are left out.
func (m Manager) GoString() string {
	return m.String()
}

// LogValue logs the manager. Salts are left out.
func (m Manager) LogValue() slog.Value {
	return slog.StringValue(m.String())
}

// Format writes the same description as String for every verb, so no format string can print a
// salt.
func (m Manager) Format(f fmt.State, verb rune) {
	describe(f, verb, m.String(), m.GoString())
}

// Encode encodes numbers with the default connection. PHP: the manager's encode, which __call
// forwards to the default connection.
func (m *Manager) Encode(numbers ...int64) (string, error) {
	c, err := m.connection()
	if err != nil {
		return "", err
	}
	return c.Encode(numbers...)
}

// EncodeUint64 is Encode with numbers up to math.MaxUint64.
func (m *Manager) EncodeUint64(numbers ...uint64) (string, error) {
	c, err := m.connection()
	if err != nil {
		return "", err
	}
	return c.EncodeUint64(numbers...)
}

// EncodeBig is Encode for numbers of any size. The values are not modified.
func (m *Manager) EncodeBig(numbers ...*big.Int) (string, error) {
	c, err := m.connection()
	if err != nil {
		return "", err
	}
	return c.EncodeBig(numbers...)
}

// Decode decodes a hash with the default connection. PHP: the manager's decode.
func (m *Manager) Decode(hash string) ([]int64, error) {
	c, err := m.connection()
	if err != nil {
		return nil, err
	}
	return c.Decode(hash)
}

// DecodeUint64 is Decode with numbers up to math.MaxUint64.
func (m *Manager) DecodeUint64(hash string) ([]uint64, error) {
	c, err := m.connection()
	if err != nil {
		return nil, err
	}
	return c.DecodeUint64(hash)
}

// DecodeBig is Decode for numbers of any size. The returned values belong to the caller.
func (m *Manager) DecodeBig(hash string) ([]*big.Int, error) {
	c, err := m.connection()
	if err != nil {
		return nil, err
	}
	return c.DecodeBig(hash)
}

// DecodeID decodes a hash of one number with the default connection.
func (m *Manager) DecodeID(hash string) (int64, error) {
	c, err := m.connection()
	if err != nil {
		return 0, err
	}
	return c.DecodeID(hash)
}

// EncodeHex encodes a hexadecimal string with the default connection. PHP: the manager's encodeHex.
func (m *Manager) EncodeHex(hex string) (string, error) {
	c, err := m.connection()
	if err != nil {
		return "", err
	}
	return c.EncodeHex(hex)
}

// DecodeHex decodes a hash from EncodeHex with the default connection. PHP: the manager's decodeHex.
func (m *Manager) DecodeHex(hash string) (string, error) {
	c, err := m.connection()
	if err != nil {
		return "", err
	}
	return c.DecodeHex(hash)
}

// connection is the default connection, or the error for a nil Manager or a missing connection.
func (m *Manager) connection() (*Codec, error) {
	if m == nil {
		return nil, ErrInvalidOption
	}
	return m.Connection("")
}

// describe writes text for verb: the Go syntax for %#v, and the description otherwise. A nil
// pointer is printed by fmt itself, without calling into the value.
func describe(f fmt.State, verb rune, text, goSyntax string) {
	if verb == 'v' && f.Flag('#') {
		text = goSyntax
	}
	_, _ = io.WriteString(f, text)
}
