package prompt

import (
	"io"
	"log/slog"
	"os"
)

type Option[T any] interface {
	apply(o *options[T])
}

type optionFunc[T any] func(*options[T])

// apply satisfies Option[T]. `unused` cannot see that through the generic
// interface and reports it as dead; removing it breaks every With* option.
//
//nolint:unused
func (f optionFunc[T]) apply(o *options[T]) {
	f(o)
}

type challengeFunc[T any] func(string) T

type options[T any] struct {
	defaultValue  T
	message       string
	autoReadStdin bool
	challenge     func(string) T
	reader        io.Reader
	logger        *slog.Logger
}

func defaultOptions[T any]() options[T] {
	var zero T

	return options[T]{
		defaultValue:  zero,
		message:       "",
		autoReadStdin: false,
		challenge: func(_ string) T {
			var t T

			return t
		},
		reader: os.Stdin,
		logger: slog.Default(),
	}
}

func WithMessage[T any](message string) Option[T] {
	return optionFunc[T](func(o *options[T]) {
		o.message = message
	})
}

// WithLogger sets the logger.
func WithLogger[T any](logger *slog.Logger) Option[T] {
	return optionFunc[T](func(o *options[T]) {
		o.logger = logger
	})
}

func WithAutoReadStdin[T any]() Option[T] {
	return optionFunc[T](func(o *options[T]) {
		o.autoReadStdin = true
	})
}

func WithDefaultValue[T any](defaultValue T) Option[T] {
	return optionFunc[T](func(o *options[T]) {
		o.defaultValue = defaultValue
	})
}

func WithChallenge[T any](fn challengeFunc[T]) Option[T] {
	return optionFunc[T](func(o *options[T]) {
		o.challenge = fn
	})
}

func WithReader[T any](reader io.Reader) Option[T] {
	return optionFunc[T](func(o *options[T]) {
		o.reader = reader
	})
}
