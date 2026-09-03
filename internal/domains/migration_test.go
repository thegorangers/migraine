package domains_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/internal/domains"
)

func TestShouldUseTransactionForUp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		transactional *domains.TxConfig
		expected      bool
	}{
		{
			name:          "nil Transactional defaults to true",
			transactional: nil,
			expected:      true,
		},
		{
			name:          "Up true, Down false",
			transactional: &domains.TxConfig{Up: true, Down: false},
			expected:      true,
		},
		{
			name:          "Up false, Down true",
			transactional: &domains.TxConfig{Up: false, Down: true},
			expected:      false,
		},
		{
			name:          "both false",
			transactional: &domains.TxConfig{Up: false, Down: false},
			expected:      false,
		},
		{
			name:          "both true",
			transactional: &domains.TxConfig{Up: true, Down: true},
			expected:      true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := &domains.Migration{
				Name:          "test_migration",
				Transactional: tc.transactional,
			}

			assert.Equal(t, tc.expected, m.ShouldUseTransactionForUp())
		})
	}
}

func TestShouldUseTransactionForDown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		transactional *domains.TxConfig
		expected      bool
	}{
		{
			name:          "nil Transactional defaults to true",
			transactional: nil,
			expected:      true,
		},
		{
			name:          "Up true, Down false",
			transactional: &domains.TxConfig{Up: true, Down: false},
			expected:      false,
		},
		{
			name:          "Up false, Down true",
			transactional: &domains.TxConfig{Up: false, Down: true},
			expected:      true,
		},
		{
			name:          "both false",
			transactional: &domains.TxConfig{Up: false, Down: false},
			expected:      false,
		},
		{
			name:          "both true",
			transactional: &domains.TxConfig{Up: true, Down: true},
			expected:      true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := &domains.Migration{
				Name:          "test_migration",
				Transactional: tc.transactional,
			}

			assert.Equal(t, tc.expected, m.ShouldUseTransactionForDown())
		})
	}
}

// A CREATE INDEX CONCURRENTLY up migration must run outside a transaction
// without the author having to say so: the statements are right there, and
// PostgreSQL rejects the command inside a transaction block.
func TestShouldUseTransactionForUpSQL_ConcurrentlyRunsOutside(t *testing.T) {
	t.Parallel()

	m := &domains.Migration{Name: "0001_add_index"}

	assert.False(t, m.ShouldUseTransactionForUpSQL(
		"CREATE INDEX CONCURRENTLY idx_users_name ON users (name);"))
}

// Ordinary DDL still runs in a transaction, so a failure halfway leaves
// nothing behind.
func TestShouldUseTransactionForUpSQL_PlainDDLStaysWrapped(t *testing.T) {
	t.Parallel()

	m := &domains.Migration{Name: "0001_create_users"}

	assert.True(t, m.ShouldUseTransactionForUpSQL(
		"CREATE TABLE users (id bigserial PRIMARY KEY);"))
}

// An explicit declaration wins over detection: it is how anything the detector
// does not recognise gets handled.
func TestShouldUseTransactionForUpSQL_ExplicitDeclarationWins(t *testing.T) {
	t.Parallel()

	m := &domains.Migration{
		Name:          "0001_odd",
		Transactional: &domains.TxConfig{Up: false, Down: true},
	}

	assert.False(t, m.ShouldUseTransactionForUpSQL(
		"CREATE TABLE users (id bigserial PRIMARY KEY);"))
}
