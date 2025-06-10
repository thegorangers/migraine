package datastruct

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
)

type ChangeSet struct {
	Tag        string
	Migrations []*Migration
}

type Migration struct {
	Tag      string
	Name     string
	Checksum string
	Content  []byte
}

type MigraineRevisions []*ChangeSet

func (mr MigraineRevisions) SavePlain() error {
	var buf bytes.Buffer

	for _, row := range mr {
		if row == nil {
			continue
		}
		for _, mig := range row.Migrations {
			buf.WriteString(fmt.Sprintf("%s %s %s\n", mig.Tag, mig.Name, mig.Checksum))
		}
	}

	return os.WriteFile(LockFile, buf.Bytes(), 0o644)
}

func (mr MigraineRevisions) SaveChangeSets() error {
	var buf bytes.Buffer

	for _, cs := range mr {
		if cs == nil {
			continue
		}

		buf.WriteString(ChangeSetStart + "\n")

		for _, mig := range cs.Migrations {
			buf.WriteString(fmt.Sprintf("%s %s %s\n", mig.Tag, mig.Name, mig.Checksum))
		}

		buf.WriteString(ChangeSetEnd + "\n\n")
	}

	return os.WriteFile(LockFile, buf.Bytes(), 0o644)
}

func (mr MigraineRevisions) List() {
	for _, cs := range mr {
		slog.Info("change set start", slog.String("tag", cs.Tag))

		for _, mig := range cs.Migrations {
			slog.Info("migration", slog.Any("", fmt.Sprintf("%+v", mig)))
		}

		slog.Info("change set end", slog.String("tag", cs.Tag))
	}
}

type LfRevisionsMap map[string]bool

func (lfrm LfRevisionsMap) IsComplete() bool {
	for _, val := range lfrm {
		if !val {
			return false
		}
	}

	return true
}

var NonTxPatterns = []string{
	`CREATE\s+DATABASE`,
	`DROP\s+DATABASE`,
	`VACUUM`, // кроме VACUUM FULL, но лучше исключать весь
	`REINDEX\s+DATABASE`,
	`REINDEX\s+SYSTEM`,
	`CLUSTER(\s+\w+)?(\s+USING\s+\w+)?`,
	`DISCARD\s+ALL`,
	`UNLISTEN`,
	`LOAD\s+'[^']+'`,
	`ALTER\s+SYSTEM`,
	`COPY\s+\w+\s+FROM\s+PROGRAM`,
	`ALTER\s+TYPE\s+\w+\s+ADD\s+VALUE`, // именно это нельзя в транзакции
}
