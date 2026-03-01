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
