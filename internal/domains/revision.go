package domains

import (
	"context"

	"github.com/samber/lo"
)

type Revisions []*Revision

type Revision struct {
	Tag        string       `yaml:"tag"`
	Migrations []*Migration `yaml:"migrations"`
}

func (r *Revisions) Add(changeSet string, mig *Migration) Revisions {
	if r == nil {
		return nil
	}

	if found, ok := lo.Find(*r, func(item *Revision) bool { return item.Tag == changeSet }); ok {
		found.Migrations = append(found.Migrations, mig)
	} else {
		*r = append(*r, &Revision{
			Tag:        changeSet,
			Migrations: []*Migration{mig},
		})
	}

	return *r
}

func (r *Revision) Difference(ctx context.Context, second *Revision) *Revision {
	switch {
	case r == nil:
		return second
	case second == nil:
		return r
	}

	var (
		result = &Revision{Tag: second.Tag}
		seen   = map[string]*Migration{}
	)

	for i := range r.Migrations {
		seen[r.Migrations[i].Name] = r.Migrations[i]
	}

	for i := range second.Migrations {
		if v, ok := seen[second.Migrations[i].Name]; ok {
			if revision := second.Migrations[i].Difference(ctx, v); revision != nil {
				result.Migrations = append(result.Migrations, revision)
			}
		} else {
			result.Migrations = append(result.Migrations, second.Migrations[i])
		}
	}

	if result.Migrations == nil {
		return nil
	}

	return result
}
