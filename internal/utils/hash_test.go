package utils_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/utils"
)

// h2 hashes raw bytes: everything inside the file is significant.
func TestCalcH2_DistinguishesWhatH1Conflates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a, b string
	}{
		{
			// h1 strips every whitespace byte, including inside string
			// literals, so these two collide there.
			name: "whitespace inside a string literal",
			a:    "INSERT INTO acl(role) VALUES ('read only');",
			b:    "INSERT INTO acl(role) VALUES ('readonly');",
		},
		{
			// 0xA0 is the second byte of CYRILLIC CAPITAL ER (D0 A0) and
			// satisfies unicode.IsSpace when checked bytewise, so h1
			// mangles UTF-8 and collides.
			name: "utf-8 not broken bytewise",
			a:    "-- Роль\n",
			b:    "-- Р оль\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.NotEqual(t, utils.CalcH2([]byte(tt.a)), utils.CalcH2([]byte(tt.b)),
				"h2 must not conflate distinct file contents")
		})
	}
}

func TestCalcH2_Prefix(t *testing.T) {
	t.Parallel()

	require.Regexp(t, `^h2:`, utils.CalcH2([]byte("SELECT 1;")))
}

// The input slice must survive hashing: callers reuse it.
func TestCalcH1_DoesNotMutateInput(t *testing.T) {
	t.Parallel()

	content := []byte("SELECT 1;\nSELECT 2;\n")
	original := string(content)

	utils.CalcH1(content)

	require.Equal(t, original, string(content), "CalcH1 must not mutate its input")
}

// A hash is verified with the algorithm named by its own prefix. h1 and h2
// of the same file are different representations, not a mismatch.
func TestHashMatches(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "0001_x.up.sql")
	content := []byte("CREATE TABLE t (id int);\n")
	require.NoError(t, os.WriteFile(path, content, 0o600))

	h1 := utils.CalcH1(append([]byte(nil), content...))
	h2 := utils.CalcH2(content)

	t.Run("h1 recorded verifies against disk", func(t *testing.T) {
		t.Parallel()

		ok, err := utils.HashMatchesFile(h1, path)
		require.NoError(t, err)
		require.True(t, ok)
	})

	t.Run("h2 recorded verifies against disk", func(t *testing.T) {
		t.Parallel()

		ok, err := utils.HashMatchesFile(h2, path)
		require.NoError(t, err)
		require.True(t, ok)
	})

	t.Run("changed content fails against h2", func(t *testing.T) {
		t.Parallel()

		other := filepath.Join(dir, "other.up.sql")
		require.NoError(t, os.WriteFile(other, []byte("DROP TABLE t;\n"), 0o600))

		ok, err := utils.HashMatchesFile(h2, other)
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("unknown prefix is an error, not a silent mismatch", func(t *testing.T) {
		t.Parallel()

		_, err := utils.HashMatchesFile("h9:deadbeef", path)
		require.Error(t, err)
	})
}
