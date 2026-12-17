//nolint:testpackage // Exercises the unexported migrateFromGoose entry point.
package goose

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/integrity"
	gooserepo "github.com/thegorangers/migraine/internal/repositories/goose"
	"github.com/thegorangers/migraine/internal/utils"
)

type recordedMigration struct {
	tag      string
	name     string
	checksum string
	downSQL  string
}

type fakeMigraineRepo struct {
	ensured   bool
	recordErr error
	recorded  []recordedMigration
}

func (r *fakeMigraineRepo) CreateMigraineRevisionsTable(context.Context) error {
	r.ensured = true

	return nil
}

func (r *fakeMigraineRepo) RecordMigration(_ context.Context, tag, name, checksum, downSQL string) error {
	if r.recordErr != nil {
		return r.recordErr
	}

	r.recorded = append(r.recorded, recordedMigration{
		tag:      tag,
		name:     name,
		checksum: checksum,
		downSQL:  downSQL,
	})

	return nil
}

type fakeGooseRepo struct {
	revisions []*gooserepo.Revision
}

func (r *fakeGooseRepo) GetGooseRevisions(context.Context) ([]*gooserepo.Revision, error) {
	return r.revisions, nil
}

func copyFixture(t *testing.T, fixture, dstDir string) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", fixture))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dstDir, fixture), data, 0o600)) //nolint:gosec // Static fixture names.
}

func TestMigrateGooseProducesReadableChangelogAndRollbackSnapshot(t *testing.T) {
	t.Parallel()

	migDir := t.TempDir()
	copyFixture(t, "00001_create_users.sql", migDir)
	copyFixture(t, "00002_add_users_email_index.sql", migDir)

	v := viper.New()
	v.Set(consts.DefaultMigrationDir, migDir)

	migraineRepo := &fakeMigraineRepo{}
	gooseRepo := &fakeGooseRepo{revisions: []*gooserepo.Revision{
		{VersionID: 1, IsApplied: true},
		{VersionID: 2, IsApplied: false},
	}}

	require.NoError(t, migrateFromGoose(context.Background(), v, migraineRepo, gooseRepo))
	require.True(t, migraineRepo.ensured)

	changelog, err := new(domains.Changelog).ReadFrom(filepath.Join(migDir, consts.ChangeLogFileName))
	require.NoError(t, err)
	require.Len(t, changelog.Revisions, 2)

	applied := changelog.Revisions[0]
	require.Equal(t, "0_create_users", applied.Name)
	require.NotNil(t, applied.Hash)
	require.Regexp(t, `^h2:`, applied.Hash.Up)
	require.Regexp(t, `^h2:`, applied.Hash.Down)

	upSQL, err := os.ReadFile(filepath.Join(migDir, "0_create_users.up.sql"))
	require.NoError(t, err)
	upHash, err := utils.CalcH2ByPath(filepath.Join(migDir, "0_create_users.up.sql"))
	require.NoError(t, err)
	require.Equal(t, upHash, applied.Hash.Up)
	assert.True(t, applied.ShouldUseTransactionForUpSQL(string(upSQL)))

	downHash, err := utils.CalcH2ByPath(filepath.Join(migDir, "0_create_users.down.sql"))
	require.NoError(t, err)
	require.Equal(t, downHash, applied.Hash.Down)

	pending := changelog.Revisions[1]
	require.Equal(t, "1_add_users_email_index", pending.Name)
	require.NotNil(t, pending.Hash)
	require.Regexp(t, `^h2:`, pending.Hash.Up)
	require.Regexp(t, `^h2:`, pending.Hash.Down)
	require.NotNil(t, pending.Transactional)
	assert.False(t, pending.Transactional.Up)
	assert.False(t, pending.Transactional.Down)

	require.Len(t, migraineRepo.recorded, 1)
	snapshot := migraineRepo.recorded[0]
	assert.Equal(t, "0_create_users", snapshot.name)
	assert.Equal(t, applied.Hash.Up, snapshot.checksum)
	assert.Equal(t, "-- +tx\nDROP TABLE users;\n", snapshot.downSQL)

	// Originals are archived inside the migration directory after outputs succeed.
	_, err = os.Stat(filepath.Join(migDir, "00001_create_users.sql"))
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(migDir, gooserepo.GooseMovedDirName, "00001_create_users.sql"))
	require.NoError(t, err)

	report, err := integrity.Inspect(migDir, filepath.Join(migDir, consts.ChangeLogFileName))
	require.NoError(t, err)
	require.Empty(t, report.Findings)
}

func TestMigrateGooseKeepsSourcesWhenRecordingFails(t *testing.T) {
	t.Parallel()

	migDir := t.TempDir()
	copyFixture(t, "00001_create_users.sql", migDir)

	v := viper.New()
	v.Set(consts.DefaultMigrationDir, migDir)

	migraineRepo := &fakeMigraineRepo{recordErr: errors.New("insert failed")}
	gooseRepo := &fakeGooseRepo{revisions: []*gooserepo.Revision{
		{VersionID: 1, IsApplied: true},
	}}

	err := migrateFromGoose(context.Background(), v, migraineRepo, gooseRepo)
	require.Error(t, err)

	_, statErr := os.Stat(filepath.Join(migDir, "00001_create_users.sql"))
	require.NoError(t, statErr, "source file must stay in place when recording fails")
}
