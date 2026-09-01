package domains

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"

	"github.com/thegorangers/migraine/internal/sqltext"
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

// ShouldUseTransactionForUpSQL reports whether the given UP statements should
// run inside a transaction.
//
// The answer comes from the SQL itself, so a CREATE INDEX CONCURRENTLY applies
// without the author having to declare anything: PostgreSQL rejects the
// command inside a transaction block, and defaulting to "wrap it" turned every
// such migration into an error the first time it ran. An explicit
// `transactional:` block still wins, so anything the detector does not
// recognise can be declared.
//
// The side is part of the name on purpose: an explicit block carries separate
// settings for up and down, so a function that took SQL without saying which
// side it belonged to would answer an up question with the down setting.
func (m *Migration) ShouldUseTransactionForUpSQL(sql string) bool {
	if m != nil && m.Transactional != nil {
		return m.Transactional.Up
	}

	return !sqltext.RequiresNoTransaction(sql)
}

// ShouldUseTransactionForUp returns true if UP migration should run in transaction.
//
// Deprecated: prefer ShouldUseTransactionForUpSQL, which reads the statements
// instead of an opinion recorded beside them. This form answers "true" whenever
// no `transactional:` block was written, which is how a CONCURRENTLY migration
// ends up wrapped in a transaction PostgreSQL refuses to run it in.
func (m *Migration) ShouldUseTransactionForUp() bool {
	if m.Transactional == nil {
		return true // default: both
	}

	return m.Transactional.Up
}

// ShouldUseTransactionForDown returns true if DOWN migration should run in transaction.
//
// Deprecated: prefer ShouldUseTransactionForSQL, which reads the statements
// instead of an opinion recorded beside them. This form cannot answer at all
// on the rollback path, where the migration is often absent from changelog.yml
// and m is therefore nil — and answering "true" there is how a
// CONCURRENTLY rollback ends up wrapped in a transaction and failing.
func (m *Migration) ShouldUseTransactionForDown() bool {
	if m.Transactional == nil {
		return true // default: both
	}

	return m.Transactional.Down
}

// ShouldUseTransactionForDownSQL reports whether the given DOWN statements
// should run inside a transaction.
//
// The answer comes from the SQL itself, so it is available wherever the SQL
// is — including a rollback replaying a down migration out of the database
// with no changelog.yml describing it. An explicit `transactional:` block
// still wins, so anything the detector does not recognise can be declared.
//
// The side is part of the name on purpose: an explicit `transactional:` block
// carries separate settings for up and down, so a function that took SQL
// without saying which side it belonged to would happily answer an up
// question with the down setting.
//
// A nil receiver is meaningful here: it is the rollback case where no
// changelog entry exists.
func (m *Migration) ShouldUseTransactionForDownSQL(sql string) bool {
	if m != nil && m.Transactional != nil {
		return m.Transactional.Down
	}

	return !sqltext.RequiresNoTransaction(sql)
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
// This is used for detecting real modifications vs. Just missing Down hash.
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
