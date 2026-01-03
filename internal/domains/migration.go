package domains

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
)

const MigrationTypeSQL MigrationType = "sql"

type MigrationType string

func (m MigrationType) String() string {
	return string(m)
}

// TransactionalStrategy defines when to use transactions for migrations.
type TransactionalStrategy string

const (
	// TransactionalBoth uses transactions for both UP and DOWN migrations (default).
	TransactionalBoth TransactionalStrategy = "both"
	// TransactionalUp uses transaction only for UP migration.
	TransactionalUp TransactionalStrategy = "up"
	// TransactionalDown uses transaction only for DOWN migration.
	TransactionalDown TransactionalStrategy = "down"
	// TransactionalNone doesn't use transactions.
	TransactionalNone TransactionalStrategy = "none"
)

type Migration struct {
	Type          MigrationType          `yaml:"type"`
	Name          string                 `yaml:"name"`
	Transactional *TransactionalStrategy `yaml:"transactional,omitempty"`
	Hash          *MigrationHash         `yaml:"hash,omitempty"`
}

// ShouldUseTransactionForUp returns true if UP migration should run in transaction.
func (m *Migration) ShouldUseTransactionForUp() bool {
	if m.Transactional == nil {
		return true // default: both
	}

	switch *m.Transactional {
	case TransactionalBoth, TransactionalUp:
		return true
	case TransactionalDown, TransactionalNone:
		return false
	default:
		return true // default: both
	}
}

// ShouldUseTransactionForDown returns true if DOWN migration should run in transaction.
func (m *Migration) ShouldUseTransactionForDown() bool {
	if m.Transactional == nil {
		return true // default: both
	}

	switch *m.Transactional {
	case TransactionalBoth, TransactionalDown:
		return true
	case TransactionalUp, TransactionalNone:
		return false
	default:
		return true // default: both
	}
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

	slog.Default().InfoContext(ctx, "file has different state", "filename", second.Name, "type", second.Type)

	return m
}

func (m *Migration) String() string {
	var b bytes.Buffer

	b.WriteString(m.Name)
	b.WriteString(m.Type.String())

	if m.Hash != nil {
		b.WriteString(m.Hash.Up)
		b.WriteString(m.Hash.Down)
	}

	sum := sha256.Sum256(b.Bytes())

	return base64.StdEncoding.EncodeToString(sum[:])
}

// IsSame checks if two migrations represent the same migration state.
// It compares Name, Type, and Up hash (since database only stores Up hash).
// This is used for detecting real modifications vs. just missing Down hash.
func (m *Migration) IsSame(other *Migration) bool {
	if m == nil || other == nil {
		return m == other
	}

	if m.Name != other.Name || m.Type != other.Type {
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
