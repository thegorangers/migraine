package changelog

import (
	"context"
	"path/filepath"

	"github.com/thegorangers/migraine/internal/domains"
)

// StateProvider provides state from changelog.yml file
type StateProvider struct {
	opts options
}

// NewStateProvider creates provider for changelog.yml
func NewStateProvider(opts ...Option) *StateProvider {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &StateProvider{opts: o}
}

// GetState reads and parses changelog.yml
func (p *StateProvider) GetState(_ context.Context) (*domains.Changelog, error) {
	var changelog domains.Changelog

	return changelog.ReadFrom(filepath.Join(p.opts.migrationDir, p.opts.changelogFile))
}

// WriteState writes changelog to YAML file
func (p *StateProvider) WriteState(_ context.Context, changelog *domains.Changelog) error {
	return changelog.WriteTo(filepath.Join(p.opts.migrationDir, p.opts.changelogFile))
}
