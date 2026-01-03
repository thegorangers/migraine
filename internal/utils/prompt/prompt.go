package prompt

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/thegorangers/migraine/internal/datastruct"
)

type Prompt[T comparable] struct {
	opts options[T]
}

func New[T comparable](opts ...Option[T]) *Prompt[T] {
	o := defaultOptions[T]()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &Prompt[T]{
		opts: o,
	}
}

func (p *Prompt[T]) Get(ctx context.Context) T {
	var empty T
	if p.opts.defaultValue != empty {
		return p.opts.defaultValue
	}

	return p.Prompt(ctx)
}

func (p *Prompt[T]) Prompt(ctx context.Context) T {
	reader := bufio.NewReader(p.opts.reader)
	writer := os.Stdout

	if !p.opts.autoReadStdin {
		if fileInfo, err := os.Stdin.Stat(); err != nil || (fileInfo.Mode()&os.ModeCharDevice) != 0 {
			_, _ = fmt.Fprintf(writer, "%s (%v): ", p.opts.message, p.opts.defaultValue)
		}
	}

	type result struct {
		response string
		err      error
	}

	resultCh := make(chan result, 1)
	defer close(resultCh)

	go func() {
		response, err := reader.ReadString('\n')
		resultCh <- result{response: strings.TrimSpace(response), err: err}
	}()

	select {
	case <-ctx.Done():
		_, _ = fmt.Fprintln(writer)

		os.Exit(datastruct.CodeScriptTerminated)

		return p.opts.defaultValue
	case res := <-resultCh:
		if res.err != nil || res.response == datastruct.EmptyString {
			return p.opts.defaultValue
		}

		return p.opts.challenge(res.response)
	}
}
