package changelogtodb_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
)

// --- mock ---

type execCall struct {
	sql  string
	inTx bool
}

type recordCall struct {
	tag      string
	name     string
	checksum string
	downSQL  string
}

type deleteCall struct {
	tag  string
	name string
}

type mockSQLExecutor struct {
	execCalls   []execCall
	recordCalls []recordCall
	deleteCalls []deleteCall
	execErr     error
	recordErr   error
	deleteErr   error
	downSQL     map[string]string // key: "tag/name" → down_sql content
	getDownErr  error
}

func (m *mockSQLExecutor) ExecSQL(_ context.Context, sql string, inTransaction bool) error {
	m.execCalls = append(m.execCalls, execCall{sql: sql, inTx: inTransaction})

	return m.execErr
}

func (m *mockSQLExecutor) RecordMigration(_ context.Context, tag, name, checksum, downSQL string) error {
	m.recordCalls = append(m.recordCalls, recordCall{tag: tag, name: name, checksum: checksum, downSQL: downSQL})

	return m.recordErr
}

func (m *mockSQLExecutor) DeleteMigration(_ context.Context, tag, name string) error {
	m.deleteCalls = append(m.deleteCalls, deleteCall{tag: tag, name: name})

	return m.deleteErr
}

func (m *mockSQLExecutor) GetDownSQL(_ context.Context, tag, name string) (string, error) {
	if m.getDownErr != nil {
		return "", m.getDownErr
	}

	if m.downSQL != nil {
		key := tag + "/" + name

		return m.downSQL[key], nil
	}

	return "", nil
}

// --- helpers ---

// writeFile creates a file with the given content under dir, creating any
// intermediate directories as needed.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
}

// --- ApplyMigration tests ---

func TestApplyMigration_ReadsFileAndExecutesWithTransaction(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "create_users.up.sql", "CREATE TABLE users (id int);")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "create_users",
		Hash: &domains.MigrationHash{Up: "h1:abc123"},
	}

	err := executor.ApplyMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	// ExecSQL called with file content and inTransaction=true (default)
	require.Len(t, mock.execCalls, 1)
	assert.Equal(t, "CREATE TABLE users (id int);", mock.execCalls[0].sql)
	assert.True(t, mock.execCalls[0].inTx)

	// RecordMigration called with tag, name, checksum
	require.Len(t, mock.recordCalls, 1)
	assert.Equal(t, "v1.0.0", mock.recordCalls[0].tag)
	assert.Equal(t, "create_users", mock.recordCalls[0].name)
	assert.Equal(t, "h1:abc123", mock.recordCalls[0].checksum)
}

func TestApplyMigration_TxConfigUpFalse(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "add_index.up.sql", "CREATE INDEX CONCURRENTLY idx ON users(id);")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name:          "add_index",
		Transactional: &domains.TxConfig{Up: false, Down: true},
		Hash:          &domains.MigrationHash{Up: "h1:idx"},
	}

	err := executor.ApplyMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.False(t, mock.execCalls[0].inTx)
}

func TestApplyMigration_HashProvided(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "m1.up.sql", "SELECT 1;")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "m1",
		Hash: &domains.MigrationHash{Up: "h1:provided_hash", Down: "h1:down_hash"},
	}

	err := executor.ApplyMigration(t.Context(), "tag1", migration)
	require.NoError(t, err)

	require.Len(t, mock.recordCalls, 1)
	assert.Equal(t, "h1:provided_hash", mock.recordCalls[0].checksum)
}

func TestApplyMigration_HashNil(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "m2.up.sql", "SELECT 1;")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "m2",
		Hash: nil,
	}

	err := executor.ApplyMigration(t.Context(), "tag1", migration)
	require.NoError(t, err)

	require.Len(t, mock.recordCalls, 1)
	assert.Empty(t, mock.recordCalls[0].checksum)
}

func TestApplyMigration_TagPassedThrough(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "m3.up.sql", "SELECT 1;")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "m3",
		Hash: &domains.MigrationHash{Up: "h1:x"},
	}

	err := executor.ApplyMigration(t.Context(), "deploy-42", migration)
	require.NoError(t, err)

	require.Len(t, mock.recordCalls, 1)
	assert.Equal(t, "deploy-42", mock.recordCalls[0].tag)
	assert.Equal(t, "m3", mock.recordCalls[0].name)
}

func TestApplyMigration_FileNotFound(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// No files created.

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "nonexistent",
	}

	err := executor.ApplyMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nonexistent.up.sql")
	assert.Empty(t, mock.execCalls)
	assert.Empty(t, mock.recordCalls)
}

func TestApplyMigration_ExecSQLError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "bad.up.sql", "INVALID SQL;")

	execErr := errors.New("syntax error")
	mock := &mockSQLExecutor{execErr: execErr}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "bad",
		Hash: &domains.MigrationHash{Up: "h1:bad"},
	}

	err := executor.ApplyMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	require.ErrorIs(t, err, execErr)
	// RecordMigration should NOT have been called
	assert.Empty(t, mock.recordCalls)
}

func TestApplyMigration_RecordMigrationError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "ok.up.sql", "CREATE TABLE ok();")

	recordErr := errors.New("db connection lost")
	mock := &mockSQLExecutor{recordErr: recordErr}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "ok",
		Hash: &domains.MigrationHash{Up: "h1:ok"},
	}

	err := executor.ApplyMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	require.ErrorIs(t, err, recordErr)
	// ExecSQL was called successfully
	require.Len(t, mock.execCalls, 1)
}

func TestApplyMigration_FileInSubdirectory(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	subDir := filepath.Join(dir, "v1.0.0", "users")
	writeFile(t, subDir, "nested_migration.up.sql", "ALTER TABLE users ADD COLUMN email text;")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "nested_migration",
		Hash: &domains.MigrationHash{Up: "h1:nested"},
	}

	err := executor.ApplyMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.Equal(t, "ALTER TABLE users ADD COLUMN email text;", mock.execCalls[0].sql)
	assert.True(t, mock.execCalls[0].inTx)

	require.Len(t, mock.recordCalls, 1)
	assert.Equal(t, "nested_migration", mock.recordCalls[0].name)
}

// --- RollbackMigration tests ---

func TestRollbackMigration_ReadsDownSQLFromDBAndExecutes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{
		downSQL: map[string]string{
			"v1.0.0/create_users": "DROP TABLE users;",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "create_users",
	}

	err := executor.RollbackMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	// ExecSQL called with DB-stored down_sql content and inTransaction=true (default)
	require.Len(t, mock.execCalls, 1)
	assert.Equal(t, "DROP TABLE users;", mock.execCalls[0].sql)
	assert.True(t, mock.execCalls[0].inTx)

	// DeleteMigration called with tag and name
	require.Len(t, mock.deleteCalls, 1)
	assert.Equal(t, "v1.0.0", mock.deleteCalls[0].tag)
	assert.Equal(t, "create_users", mock.deleteCalls[0].name)
}

func TestRollbackMigration_TxConfigDownFalse(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{
		downSQL: map[string]string{
			"v1/drop_index": "CREATE INDEX CONCURRENTLY idx ON users(id);",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name:          "drop_index",
		Transactional: &domains.TxConfig{Up: true, Down: false},
	}

	err := executor.RollbackMigration(t.Context(), "v1", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.False(t, mock.execCalls[0].inTx)
}

func TestRollbackMigration_DeleteMigrationCalledWithTagAndName(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{
		downSQL: map[string]string{
			"deploy-99/some_migration": "SELECT 1;",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "some_migration",
	}

	err := executor.RollbackMigration(t.Context(), "deploy-99", migration)
	require.NoError(t, err)

	require.Len(t, mock.deleteCalls, 1)
	assert.Equal(t, "deploy-99", mock.deleteCalls[0].tag)
	assert.Equal(t, "some_migration", mock.deleteCalls[0].name)
}

func TestRollbackMigration_NoDownSQLInDB(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{} // no downSQL stored
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "missing",
	}

	err := executor.RollbackMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no down_sql stored for migration missing")
	assert.Empty(t, mock.execCalls)
	assert.Empty(t, mock.deleteCalls)
}

func TestRollbackMigration_ExecSQLError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	execErr := errors.New("permission denied")
	mock := &mockSQLExecutor{
		execErr: execErr,
		downSQL: map[string]string{
			"v1/fail": "DROP TABLE fail;",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "fail",
	}

	err := executor.RollbackMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	require.ErrorIs(t, err, execErr)
	// DeleteMigration should NOT have been called
	assert.Empty(t, mock.deleteCalls)
}

func TestRollbackMigration_DeleteMigrationError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	deleteErr := errors.New("delete failed")
	mock := &mockSQLExecutor{
		deleteErr: deleteErr,
		downSQL: map[string]string{
			"v1/del_fail": "DROP TABLE del_fail;",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "del_fail",
	}

	err := executor.RollbackMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	require.ErrorIs(t, err, deleteErr)
	// ExecSQL was called successfully
	require.Len(t, mock.execCalls, 1)
}

// --- findFile tests (exercised through ApplyMigration/RollbackMigration) ---

func TestFindFile_InRoot(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "root_migration.up.sql", "SELECT 'root';")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "root_migration",
	}

	err := executor.ApplyMigration(t.Context(), "v1", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.Equal(t, "SELECT 'root';", mock.execCalls[0].sql)
}

func TestFindFile_InNestedDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b", "c")
	writeFile(t, nested, "deeply_nested.up.sql", "SELECT 'deep';")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "deeply_nested",
	}

	err := executor.ApplyMigration(t.Context(), "v1", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.Equal(t, "SELECT 'deep';", mock.execCalls[0].sql)
}

func TestFindFile_NotFound(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// Write an unrelated file to make sure it's not accidentally matched.
	writeFile(t, dir, "other_file.up.sql", "SELECT 1;")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "does_not_exist",
	}

	err := executor.ApplyMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does_not_exist.up.sql")
	assert.Contains(t, err.Error(), "not found")
}

func TestFindFile_EmptyDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// Directory exists but is completely empty.

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "anything",
	}

	err := executor.ApplyMigration(t.Context(), "v1", migration)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "anything.up.sql")
}

// --- down_sql storage tests ---

func TestApplyMigration_StoresDownSQL(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "create_users.up.sql", "CREATE TABLE users (id int);")
	writeFile(t, dir, "create_users.down.sql", "DROP TABLE users;")

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "create_users",
		Hash: &domains.MigrationHash{Up: "h1:abc123"},
	}

	err := executor.ApplyMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	// RecordMigration called with down_sql content
	require.Len(t, mock.recordCalls, 1)
	assert.Equal(t, "DROP TABLE users;", mock.recordCalls[0].downSQL)
}

func TestApplyMigration_NoDownFile_StoresEmpty(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, dir, "create_users.up.sql", "CREATE TABLE users (id int);")
	// No .down.sql file

	mock := &mockSQLExecutor{}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "create_users",
		Hash: &domains.MigrationHash{Up: "h1:abc123"},
	}

	err := executor.ApplyMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	// RecordMigration called with empty down_sql
	require.Len(t, mock.recordCalls, 1)
	assert.Empty(t, mock.recordCalls[0].downSQL)
}

func TestRollbackMigration_ReadsDownSQLFromDB(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// No .down.sql file on disk — rollback should work from DB content

	mock := &mockSQLExecutor{
		downSQL: map[string]string{
			"v1.0.0/create_users": "DROP TABLE users;",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "create_users",
	}

	err := executor.RollbackMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.Equal(t, "DROP TABLE users;", mock.execCalls[0].sql)
	assert.True(t, mock.execCalls[0].inTx)

	require.Len(t, mock.deleteCalls, 1)
	assert.Equal(t, "v1.0.0", mock.deleteCalls[0].tag)
	assert.Equal(t, "create_users", mock.deleteCalls[0].name)
}

func TestRollbackMigration_NoDownSQL_ReturnsError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{} // no downSQL stored
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "create_users",
	}

	err := executor.RollbackMigration(t.Context(), "v1.0.0", migration)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no down_sql stored for migration create_users, rollback not possible")
	assert.Empty(t, mock.execCalls)
	assert.Empty(t, mock.deleteCalls)
}

func TestRollbackMigration_GetDownSQLError_ReturnsError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{
		getDownErr: errors.New("db connection lost"),
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name: "create_users",
	}

	err := executor.RollbackMigration(t.Context(), "v1.0.0", migration)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to get down_sql for migration create_users")
	assert.Contains(t, err.Error(), "db connection lost")
	assert.Empty(t, mock.execCalls)
	assert.Empty(t, mock.deleteCalls)
}

// A rollback replaying CONCURRENTLY statements must not be wrapped in a
// transaction — PostgreSQL rejects CREATE/DROP INDEX CONCURRENTLY inside one.
// The decision has to come from the SQL being executed: on the rollback path
// the down_sql is read out of the database, and the changelog entry describing
// it is often gone, so an opinion recorded beside the migration cannot answer.
func TestRollbackMigration_ConcurrentlyRunsOutsideTransaction(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{
		downSQL: map[string]string{
			"v1.0.0/add_index": "DROP INDEX CONCURRENTLY idx_users_email;",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	// No Transactional block — exactly the case where the old form answered
	// "true" and wrapped the statement in a transaction that cannot run it.
	migration := &domains.Migration{Name: "add_index"}

	err := executor.RollbackMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.False(t, mock.execCalls[0].inTx,
		"CONCURRENTLY rollback must run outside a transaction")
}

// An explicit transactional block still wins over what the SQL looks like:
// declaring the setting is how anything the detector does not recognise gets
// handled.
func TestRollbackMigration_ExplicitTransactionalBeatsSQLDetection(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	mock := &mockSQLExecutor{
		downSQL: map[string]string{
			"v1.0.0/add_index": "DROP INDEX CONCURRENTLY idx_users_email;",
		},
	}
	executor := changelogtodb.NewFileMigrationExecutor(dir, mock, nil)

	migration := &domains.Migration{
		Name:          "add_index",
		Transactional: &domains.TxConfig{Up: true, Down: true},
	}

	err := executor.RollbackMigration(t.Context(), "v1.0.0", migration)
	require.NoError(t, err)

	require.Len(t, mock.execCalls, 1)
	assert.True(t, mock.execCalls[0].inTx,
		"an explicit transactional.down must be honoured over SQL detection")
}
