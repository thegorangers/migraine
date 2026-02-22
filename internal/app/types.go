package app

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/utils"
)

// ChangeSet represents a group of migrations with a shared tag.
// Used by the goose migration flow.
type ChangeSet struct {
	Tag        string
	Checksum   string
	Done       bool
	Migrations []*Migration
}

// Migration represents a single migration entry.
// Used by the goose migration flow.
type Migration struct {
	Tag      string
	Name     string
	Checksum string
}

// MigraineRevisions is a collection of change sets.
// Used by the goose migration flow.
type MigraineRevisions []*ChangeSet

func (mr MigraineRevisions) SavePlain(migDir string) error {
	lockFile := path.Join(migDir, consts.ChangeLogFileName)
	var buf bytes.Buffer

	for _, row := range mr {
		if row == nil {
			continue
		}

		for _, mig := range row.Migrations {
			done := "-"
			if row.Done {
				done = "+"
			}
			buf.WriteString(fmt.Sprintf("%s %s %s %s\n", done, mig.Tag, mig.Name, mig.Checksum))
		}
	}

	return os.WriteFile(lockFile, buf.Bytes(), 0o644)
}

func (mr MigraineRevisions) SaveChangeSets(migDir string) error {
	lockFile := path.Join(migDir, consts.ChangeLogFileName)
	var buf bytes.Buffer

	for _, cs := range mr {
		csHashSource := ""

		if cs == nil {
			continue
		}

		buf.WriteString("// start change set\n")

		for _, mig := range cs.Migrations {
			buf.WriteString(fmt.Sprintf("%s %s %s\n", mig.Tag, mig.Name, mig.Checksum))
			csHashSource += mig.Name
		}

		buf.WriteString(fmt.Sprintf("%s %s\n", cs.Tag, utils.CalcH1([]byte(csHashSource))))

		switch cs.Done {
		case true:
			buf.WriteString(fmt.Sprintf("%s\n", "+"))
		case false:
			buf.WriteString(fmt.Sprintf("%s\n", "-"))
		}

		buf.WriteString("// end change set\n\n")
	}

	return os.WriteFile(lockFile, buf.Bytes(), 0o644)
}

func (mr MigraineRevisions) List(ctx context.Context) {
	for _, cs := range mr {
		slog.InfoContext(ctx, "change set start", slog.String("tag", cs.Tag))

		for _, mig := range cs.Migrations {
			slog.InfoContext(ctx, "migration", slog.Any("", fmt.Sprintf("%+v", mig)))
		}

		slog.InfoContext(ctx, "change set end", slog.String("tag", cs.Tag))
	}
}
