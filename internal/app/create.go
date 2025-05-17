package app

import (
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/spf13/afero"

	"github.com/thegorangers/migraine/internal/datastruct"
)

var ErrEmptyName = errors.New("filename cannot be empty")

const _template = `-- +migrane
-- SQL in section is executed when this migration is applied.
`

type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	mode      string
	dir       string
	changeSet string
	fs        afero.Fs
	logger    *slog.Logger
}

func defaultOptions() options {
	return options{
		mode:   datastruct.ModeChangeSet,
		dir:    datastruct.DefaultMigrationDir,
		fs:     afero.NewOsFs(),
		logger: slog.Default(),
	}
}

type FileManager struct {
	name string

	opts options
}

func NewFileManager(name string, opts ...Option) *FileManager {
	fm := &FileManager{
		name: name,
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&fm.opts)
	}

	return fm
}

func (c *FileManager) Create() error {
	if c.name == "" {
		return ErrEmptyName
	}

	var basePath string
	switch c.opts.mode {
	case datastruct.ModePlain:
		basePath = c.opts.dir
	case datastruct.ModeChangeSet:
		basePath = filepath.Join(c.opts.dir, c.opts.changeSet)
	default:
		return fmt.Errorf("unknown mode: %s", c.opts.mode)
	}

	err := c.opts.fs.MkdirAll(basePath, os.ModePerm)
	if err != nil {
		log.Fatalf("failed to create dir: %v", err)
	}

	return c.createMigrationFile(
		filepath.Join(basePath, fmt.Sprintf("%s.up.sql", c.name)),
		filepath.Join(basePath, fmt.Sprintf("%s.down.sql", c.name)),
	)
}

func (c *FileManager) createMigrationFile(files ...string) error {
	fs := &afero.Afero{Fs: c.opts.fs}
	for _, path := range files {
		if _, err := fs.Stat(path); err == nil {
			return fmt.Errorf("file '%s' already exists", path)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("stat error for file %s: %w", path, err)
		}

		if err := fs.WriteFile(path, []byte(_template), 0644); err != nil {
			return fmt.Errorf("failed to create file %s: %w", path, err)
		}
	}

	return nil

}

func WithDirectory(dir string) Option {
	return optionFunc(func(o *options) {
		o.dir = dir
	})
}

func WithMode(mode string) Option {
	return optionFunc(func(o *options) {
		o.mode = mode
	})
}

func WithChangeSet(changeSet string) Option {
	return optionFunc(func(o *options) {
		o.changeSet = changeSet
	})
}

func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

func WithFileSystem(fs afero.Fs) Option {
	return optionFunc(func(o *options) {
		o.fs = fs
	})
}
