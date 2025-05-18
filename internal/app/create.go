package app

import (
	"bufio"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/afero"

	"github.com/thegorangers/migraine/internal/datastruct"
)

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

func defaultOptions() *options {
	return &options{
		mode:   datastruct.ModeChangeSet,
		dir:    datastruct.DefaultMigrationDir,
		fs:     afero.NewOsFs(),
		logger: slog.Default(),
	}
}

type FileManager struct {
	name string

	opts *options
}

func NewFileManager(name string, opts ...Option) *FileManager {
	fm := &FileManager{
		name: name,
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(fm.opts)
	}

	return fm
}

func (c *FileManager) Create() error {
	if c.name == "" {
		return datastruct.ErrEmptyName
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

	if err := c.opts.fs.MkdirAll(basePath, os.ModePerm); err != nil {
		return fmt.Errorf("on FileManager.Create.MkdirAll failed to create dir: %w", err)
	}

	if err := c.createMigrationFile(
		filepath.Join(basePath, fmt.Sprintf("%s.up.sql", c.name)),
		filepath.Join(basePath, fmt.Sprintf("%s.down.sql", c.name)),
	); err != nil {
		return err
	}

	return c.writeChangeLog()
}

func (c *FileManager) createMigrationFile(files ...string) error {
	fs := &afero.Afero{Fs: c.opts.fs}
	for _, path := range files {
		if _, err := fs.Stat(path); err == nil {
			return fmt.Errorf("file '%s' already exists", path)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("stat error for file %s: %w", path, err)
		}

		if err := fs.WriteFile(path, []byte(datastruct.MigrationTemplate), 0644); err != nil {
			return fmt.Errorf("failed to create file %s: %w", path, err)
		}
	}

	return nil
}

func (c *FileManager) writeChangeLog() error {
	fs := &afero.Afero{Fs: c.opts.fs}

	changeLogEntity := c.name
	if c.opts.mode == datastruct.ModeChangeSet {
		changeLogEntity = c.opts.changeSet
	}

	changeLogEntry := fmt.Sprintf("%s %s\n\n", time.Now().UTC().String(), changeLogEntity)

	f, err := fs.OpenFile(filepath.Join(c.opts.dir, datastruct.ChangeLogFileName), os.O_APPEND|os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return fmt.Errorf("on writeChangeLog failed to write changelog: %w", err)
	}
	defer f.Close()

	if noDoubles(f, changeLogEntity) {
		if _, err = f.WriteString(changeLogEntry); err != nil {
			return fmt.Errorf("on writeChangeLog failed to write changelog: %w", err)
		}
	}

	if c.opts.mode == datastruct.ModeChangeSet {
		changeLogEntry = fmt.Sprintf("%s %s\n\n", time.Now().UTC().String(), c.name)

		f, err := fs.OpenFile(filepath.Join(c.opts.dir, c.opts.changeSet, datastruct.ChangeLogFileName), os.O_APPEND|os.O_CREATE|os.O_RDWR, 0644)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()

		if noDoubles(f, c.name) {
			if _, err = f.WriteString(changeLogEntry); err != nil {
				return fmt.Errorf("on writeChangeLog failed to write changelog: %w", err)
			}
		}
	}

	return nil
}

func noDoubles(f afero.File, needle string) bool {
	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		line := scanner.Text()
		lineParts := strings.Split(line, " ")
		if strings.ToLower(needle) == strings.ToLower(lineParts[len(lineParts)-1]) {
			return false
		}
	}

	return true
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
