package fmt

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile is a tiny helper that fails the test on write errors.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupTempMigrations builds a `migrations/v0.0.1/<name>.up.sql` + `.down.sql`
// pair and a changelog.yml inside a fresh temp dir. The changelog
// content is parameterised so each test can plant the exact starting
// state it wants.
func setupTempMigrations(t *testing.T, changelogYAML string) string {
	t.Helper()
	dir := t.TempDir()
	migrationsDir := filepath.Join(dir, "migrations")
	v := filepath.Join(migrationsDir, "v0.0.1")
	writeFile(t, filepath.Join(v, "0001_create.up.sql"), "CREATE TABLE x (id int);\n")
	writeFile(t, filepath.Join(v, "0001_create.down.sql"), "DROP TABLE x;\n")
	writeFile(t, filepath.Join(migrationsDir, "changelog.yml"), changelogYAML)
	return migrationsDir
}

func TestFormat_EmptyHashes_Updated(t *testing.T) {
	dir := setupTempMigrations(t, `revisions:
  - name: 0001_create
    hash:
      up: ""
      down: ""
`)

	res, err := Format(context.Background(), dir, false, nil)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if len(res.Updated) != 1 || res.Updated[0] != "0001_create" {
		t.Errorf("expected Updated=[0001_create], got %v", res.Updated)
	}
	if len(res.Missing) != 0 {
		t.Errorf("expected no Missing, got %v", res.Missing)
	}

	out, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "h1:") {
		t.Errorf("expected changelog to have h1: hashes filled, got:\n%s", out)
	}
}

func TestFormat_CheckMode_DoesNotWrite(t *testing.T) {
	original := `revisions:
  - name: 0001_create
    hash:
      up: ""
      down: ""
`
	dir := setupTempMigrations(t, original)

	res, err := Format(context.Background(), dir, true, nil)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if len(res.Updated) != 1 {
		t.Errorf("expected Updated=1 in check mode, got %v", res.Updated)
	}

	out, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != original {
		t.Errorf("check mode mutated the file; got:\n%s", out)
	}
}

func TestFormat_Idempotent(t *testing.T) {
	dir := setupTempMigrations(t, `revisions:
  - name: 0001_create
    hash:
      up: ""
      down: ""
`)

	// First pass: should update.
	res1, err := Format(context.Background(), dir, false, nil)
	if err != nil {
		t.Fatalf("first Format: %v", err)
	}
	if len(res1.Updated) != 1 {
		t.Fatalf("first pass expected 1 update, got %v", res1.Updated)
	}

	// Snapshot the rewritten file.
	first, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	if err != nil {
		t.Fatal(err)
	}

	// Second pass: must be no-op.
	res2, err := Format(context.Background(), dir, false, nil)
	if err != nil {
		t.Fatalf("second Format: %v", err)
	}
	if len(res2.Updated) != 0 {
		t.Errorf("second pass expected no updates, got %v", res2.Updated)
	}

	second, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("second pass mutated the file:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestFormat_MissingOnDisk(t *testing.T) {
	dir := setupTempMigrations(t, `revisions:
  - name: 0001_create
    hash:
      up: ""
      down: ""
  - name: 0099_ghost
    hash:
      up: ""
      down: ""
`)

	res, err := Format(context.Background(), dir, false, nil)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if len(res.Missing) != 1 || res.Missing[0] != "0099_ghost" {
		t.Errorf("expected Missing=[0099_ghost], got %v", res.Missing)
	}
	// 0001 still gets updated even when another revision is missing.
	if len(res.Updated) != 1 || res.Updated[0] != "0001_create" {
		t.Errorf("expected Updated=[0001_create], got %v", res.Updated)
	}
}

func TestFormat_EmptyRevisions_NoOp(t *testing.T) {
	dir := setupTempMigrations(t, "revisions: []\n")

	res, err := Format(context.Background(), dir, false, nil)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if len(res.Updated) != 0 || len(res.Missing) != 0 {
		t.Errorf("expected fully empty result, got %+v", res)
	}
}

func TestFormat_StaleHash_Updated(t *testing.T) {
	dir := setupTempMigrations(t, `revisions:
  - name: 0001_create
    hash:
      up: h1:wronghashvalue00000000000000000000000000000000=
      down: h1:wronghashvalue00000000000000000000000000000000=
`)

	res, err := Format(context.Background(), dir, false, nil)
	if err != nil {
		t.Fatalf("Format: %v", err)
	}
	if len(res.Updated) != 1 {
		t.Errorf("expected stale hash to be flagged Updated, got %v", res.Updated)
	}
	out, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "wronghashvalue") {
		t.Errorf("expected stale hash to be replaced, got:\n%s", out)
	}
}
