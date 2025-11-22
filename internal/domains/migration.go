package domains

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
)

const MigrationTypeSQL MigrationType = "sql"

type MigrationType string

func (m MigrationType) String() string {
	return string(m)
}

type Migration struct {
	Type MigrationType `yaml:"type"`
	Name string        `yaml:"name"`
	//Transactional *Transactional `yaml:"transactional,omitempty"`
	Hash *MigrationHash `yaml:"hash,omitempty"`
}

type MigrationHash struct {
	Up   string `yaml:"up"`
	Down string `yaml:"down"`
}

func (m *Migration) Difference(second *Migration) *Migration {
	switch {
	case m == nil:
		return second
	case second == nil:
		return m
	}

	if second.String() == m.String() {
		return nil
	}

	slog.Default().Info("file has different state", "filename", second.Name, "type", second.Type)

	return m
}

func (m *Migration) String() string {
	var b bytes.Buffer

	b.WriteString(m.Name)
	b.WriteString(m.Type.String())

	if m.Hash != nil {
		b.WriteString(m.Hash.Up)
		b.WriteString(m.Hash.Down)
	}

	sum := sha256.Sum256(b.Bytes())

	return base64.StdEncoding.EncodeToString(sum[:])
}
