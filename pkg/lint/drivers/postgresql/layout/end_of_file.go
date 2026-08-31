package layout

import (
	"context"
	"fmt"
	"log/slog"

	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// minTokensForEOFCheck is the shortest token stream that can carry both
// content and the EOF token this rule inspects.
const minTokensForEOFCheck = 2

type EndOfFile struct {
	opts options
}

func NewEndOfFile(opts ...Option) *EndOfFile {
	eof := &EndOfFile{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&eof.opts)
	}

	return eof
}

func (i *EndOfFile) Lint(ctx context.Context, input string) error {
	const lintCode = "LT12"

	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	stream := newTokenStream(input)
	stream.Fill()

	var err error

	tokens := stream.GetAllTokens()
	if len(tokens) < minTokensForEOFCheck {
		return nil
	}

	if last := tokens[len(tokens)-2]; last.GetTokenType() != parser.PostgreSQLLexerNewline {
		err = multierr.Append(err, fmt.Errorf(
			errFormat,
			last.GetLine(),
			last.GetColumn()+1,
			lintCode,
			ErrMissingNewline,
		))
	}

	return err
}
