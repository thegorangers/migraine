package app

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/afero"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/utils/lock"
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
		return datastruct.ErrEmptyName
	}

	var revisions datastruct.MigraineRevisions
	var basePath string
	var tag string

	switch c.opts.mode {
	case datastruct.ModePlain:
		basePath = c.opts.dir

		revs, err := lock.ParseLockFilePlain(c.opts.dir)
		if err != nil && !errors.Is(err, afero.ErrFileNotFound) {
			return fmt.Errorf("can't parse lockfile : %w", err)
		}
		revisions = revs

		tag = c.name
	case datastruct.ModeChangeSet:
		basePath = filepath.Join(c.opts.dir, c.opts.changeSet)

		revs, err := lock.ParseLockFileChangeSets(c.opts.dir)
		if err != nil && !errors.Is(err, afero.ErrFileNotFound) {
			return fmt.Errorf("can't parse lockfile: %w", err)
		}
		revisions = revs

		tag = c.opts.changeSet
	default:
		return fmt.Errorf("unknown mode: %s", c.opts.mode)
	}

	if c.opts.mode == datastruct.ModeChangeSet && c.ifOldChangeSet(c.opts.changeSet, revisions) {
		return datastruct.ErrOldChangeSet
	}

	if err := c.opts.fs.MkdirAll(basePath, os.ModePerm); err != nil {
		return fmt.Errorf("on FileManager.Create.MkdirAll failed to create dir: %w", err)
	}

	if err := c.createMigrationFile(
		filepath.Join(basePath, c.name+".up.sql"),
		filepath.Join(basePath, c.name+".down.sql"),
	); err != nil {
		return err
	}

	changeSet := &datastruct.ChangeSet{
		Tag: tag,
		Migrations: []*datastruct.Migration{
			{
				Tag:      tag,
				Name:     c.name,
				Checksum: "-",
			},
		},
	}

	existingChangeSet := false
	for idx, cs := range revisions {
		if cs.Tag == tag {
			existingChangeSet = true
			revisions[idx].Migrations = append(revisions[idx].Migrations, changeSet.Migrations...)
		}
	}
	if !existingChangeSet {
		revisions = append(revisions, changeSet)
	}

	return c.writeChangeLog(revisions)
}

func (c *FileManager) createMigrationFile(files ...string) error {
	fs := &afero.Afero{Fs: c.opts.fs}
	for _, path := range files {
		if _, err := fs.Stat(path); err == nil {
			return fmt.Errorf("file '%s' already exists", path)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("stat error for file %s: %w", path, err)
		}

		if err := fs.WriteFile(path, []byte(datastruct.MigrationTemplate), 0o644); err != nil {
			return fmt.Errorf("failed to create file %s: %w", path, err)
		}
	}

	return nil
}

func (c *FileManager) ifOldChangeSet(changeSetInput string, revisions datastruct.MigraineRevisions) bool {
	for _, changeSet := range revisions {
		if strings.ToLower(changeSetInput) == strings.ToLower(changeSet.Tag) && changeSet.Done {
			return true
		}
	}

	return false
}

func (c *FileManager) writeChangeLog(revisions datastruct.MigraineRevisions) error {
	fs := &afero.Afero{Fs: c.opts.fs}

	lock.SaveLockFileRevisions(c.opts.mode, revisions, c.opts.dir)

	if c.opts.mode == datastruct.ModeChangeSet {
		changeLogEntry := fmt.Sprintf("%s\n\n", c.name)

		f, err := fs.OpenFile(filepath.Join(c.opts.dir, c.opts.changeSet, datastruct.ChangeLogFileName), os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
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
		if strings.EqualFold(needle, lineParts[len(lineParts)-1]) {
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
