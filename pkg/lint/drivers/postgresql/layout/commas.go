package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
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
	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	tokens := stream.GetAllTokens()
	for key := range tokens {
		if tokens[key].GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		switch tokens[key].GetTokenType() {
		case
			parser.PostgreSQLLexerCOMMA:
			leftNL := i.hasHiddenNewlineToLeft(tokens, key)
			rightNL := i.hasHiddenNewlineToRight(tokens, key)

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

// Scan hidden tokens leftward until a non-hidden or BOF. Return true if first hidden is NEWLINE.
func (i *Commas) hasHiddenNewlineToLeft(tokens []antlr.Token, idx int) bool {
	for j := idx - 1; j >= 0; j-- {
		if tokens[j].GetChannel() != antlr.TokenHiddenChannel {
			return false // reached non-hidden before newline
		}
		if tokens[j].GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}

// Scan hidden tokens rightward until a non-hidden or EOF. Return true if first hidden is NEWLINE.
func (i *Commas) hasHiddenNewlineToRight(tokens []antlr.Token, idx int) bool {
	for j := idx + 1; j < len(tokens); j++ {
		if tokens[j].GetChannel() != antlr.TokenHiddenChannel {
			return false
		}
		if tokens[j].GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}

func (i *Commas) getLinePosition() string {
	if v, ok := i.opts.settings[linePositionKey].(string); ok {
		return v
	}

	return linePositionTrailing
}
