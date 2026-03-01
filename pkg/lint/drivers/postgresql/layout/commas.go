package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type Commas struct {
	opts options
}

func NewCommas(opts ...Option) *Commas {
	c := &Commas{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&c.opts)
	}

	return c
}

func (i *Commas) Lint(ctx context.Context, input string) error {
	const lintCode = "LT04"
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	var err error
	stream := newTokenStream(input)
	stream.Fill()

	tokens := stream.GetAllTokens()
	for key := range tokens {
		if tokens[key].GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		switch tokens[key].GetTokenType() {
		case
			parser.PostgreSQLLexerCOMMA:
			leftNL := hasHiddenNewlineToLeft(stream, tokens[key].GetTokenIndex())
			rightNL := hasHiddenNewlineToRight(stream, tokens[key].GetTokenIndex())

			switch i.getLinePosition() {
			case linePositionTrailing:
				if leftNL && !rightNL {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						tokens[key].GetLine(),
						tokens[key].GetColumn()+1,
						lintCode,
						ErrTrailingOperator,
					))
				}
			case linePositionLeading:
				if rightNL && !leftNL {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						tokens[key].GetLine(),
						tokens[key].GetColumn()+1,
						lintCode,
						ErrLeadingOperator,
					))
				}
			}
		}
	}

	return err
}

func (i *Commas) getLinePosition() string {
	if v, ok := i.opts.settings[linePositionKey].(string); ok {
		return v
	}

	return linePositionTrailing
}
