package datastruct

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path"

	"github.com/thegorangers/migraine/internal/utils"
)

type ChangeSet struct {
	Tag        string
	Checksum   string
	Done       bool
	Migrations []*Migration
}

type Migration struct {
	Tag      string
	Name     string
	Checksum string
}

type MigraineRevisions []*ChangeSet

func (mr MigraineRevisions) SavePlain(migDir string) error {
	lockFile := path.Join(migDir, ChangeLogFileName)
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
	lockFile := path.Join(migDir, ChangeLogFileName)
	var buf bytes.Buffer

	for _, cs := range mr {
		csHashSource := ""

		if cs == nil {
			continue
		}

		buf.WriteString(ChangeSetStart + "\n")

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

		buf.WriteString(ChangeSetEnd + "\n\n")
	}

	return os.WriteFile(lockFile, buf.Bytes(), 0o644)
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
