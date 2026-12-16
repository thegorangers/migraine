package domains

import (
	"context"
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Changelog struct {
	Version   string       `yaml:"version,omitempty"`
	Revisions []*Migration `yaml:"revisions"`
}

func (c *Changelog) Add(name string) {
	if c == nil {
		return
	}

	//nolint:exhaustruct // Hash computed at runtime, Transactional defaults to nil
	c.Revisions = append(c.Revisions, &Migration{Name: name})
}

func (c *Changelog) Difference(ctx context.Context, second *Changelog) *Changelog {
	switch {
	case c == nil:
		return second
	case second == nil:
		return c
	}

	var (
		result Changelog
		seen   = map[string]*Migration{}
	)

	for _, mig := range c.Revisions {
		if mig != nil {
			seen[mig.Name] = mig
		}
	}

	for _, mig := range second.Revisions {
		if mig == nil {
			continue
		}

		if v, ok := seen[mig.Name]; ok {
			if diff := mig.Difference(ctx, v); diff != nil {
				result.Revisions = append(result.Revisions, diff)
			}
		} else {
			result.Revisions = append(result.Revisions, mig)
		}
	}

	return &result
}

func (c *Changelog) ReadFrom(path string) (_ *Changelog, err error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}

		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	dec := yaml.NewDecoder(file)
	dec.KnownFields(true)

	_err := dec.Decode(c)
	if _err != nil {
		return nil, fmt.Errorf("failed to decode changelog %s: %w", path, _err)
	}

	for i, rev := range c.Revisions {
		if rev == nil || rev.Name == "" {
			return nil, fmt.Errorf(
				"changelog %s: revision[%d] has empty name — does the file use the legacy `id`/`h1` schema? "+
					"current schema is `name:` + `hash: {up, down}` (see internal/domains/migration.go)",
				path, i,
			)
		}
	}

	return c, nil
}

func (c *Changelog) WriteTo(path string) (err error) {
	const yamlIndent = 2

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create changelog file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	encoder := yaml.NewEncoder(file)
	encoder.SetIndent(yamlIndent)

	_err := encoder.Encode(c)
	if _err != nil {
		return fmt.Errorf("failed to encode changelog: %w", _err)
	}

	return nil
}
