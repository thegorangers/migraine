package config

import (
	"io"
	"log/slog"
	"os"

	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
)

// Option configures the config writer.
type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	logger       *slog.Logger
	outputWriter io.Writer
	viper        *viper.Viper
	filename     string
}

func defaultOptions() options {
	return options{
		logger:       slog.Default(),
		outputWriter: os.Stdout,
		viper:        viper.New(),
		filename:     datastruct.MigraineConfigFileName,
	}
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

// WithOutputWriter sets the output writer.
func WithOutputWriter(w io.Writer) Option {
	return optionFunc(func(o *options) {
		o.outputWriter = w
	})
}

// WithViper sets the viper instance for reading configuration.
func WithViper(v *viper.Viper) Option {
	return optionFunc(func(o *options) {
		o.viper = v
	})
}

// WithFileName sets the output filename for the config.
func WithFileName(filename string) Option {
	return optionFunc(func(o *options) {
		o.filename = filename
	})
}
