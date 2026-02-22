package domains

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
)

// TxConfig controls whether UP and DOWN migrations run in a transaction.
// When nil on a Migration, both default to true.
type TxConfig struct {
	Up   bool `yaml:"up"`
	Down bool `yaml:"down"`
}

type Migration struct {
	Name          string         `yaml:"name"`
	Transactional *TxConfig      `yaml:"transactional,omitempty"`
	Hash          *MigrationHash `yaml:"hash,omitempty"`
}

// ShouldUseTransactionForUp returns true if UP migration should run in transaction.
func (m *Migration) ShouldUseTransactionForUp() bool {
	if m.Transactional == nil {
		return true // default: both
	}

	return m.Transactional.Up
}

// ShouldUseTransactionForDown returns true if DOWN migration should run in transaction.
func (m *Migration) ShouldUseTransactionForDown() bool {
	if m.Transactional == nil {
		return true // default: both
	}

	return m.Transactional.Down
}

type MigrationHash struct {
	Up   string `yaml:"up"`
	Down string `yaml:"down"`
}

func (m *Migration) Difference(ctx context.Context, second *Migration) *Migration {
	switch {
	case m == nil:
		return second
	case second == nil:
		return m
	}

	if second.String() == m.String() {
		return nil
	}

	slog.Default().InfoContext(ctx, "file has different state", "filename", second.Name)

	return m
}

func (m *Migration) String() string {
	var b bytes.Buffer

	b.WriteString(m.Name)

	if m.Hash != nil {
		b.WriteString(m.Hash.Up)
		b.WriteString(m.Hash.Down)
	}

	sum := sha256.Sum256(b.Bytes())

	return base64.StdEncoding.EncodeToString(sum[:])
}

// IsSame checks if two migrations represent the same migration state.
// It compares Name and Up hash (since database only stores Up hash).
// This is used for detecting real modifications vs. just missing Down hash.
func (m *Migration) IsSame(other *Migration) bool {
	if m == nil || other == nil {
		return m == other
	}

	if m.Name != other.Name {
		return false
	}

	if m.Hash == nil && other.Hash == nil {
		return true
	}

	if m.Hash == nil || other.Hash == nil {
		return false
	}

	return m.Hash.Up == other.Hash.Up
}
