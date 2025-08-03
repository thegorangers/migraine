package layout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

var ErrLongLine = errors.New("line is too long")

type LongLines struct {
	opts options
}

func NewLongLines(opts ...Option) *LongLines {
	ll := &LongLines{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&ll.opts)
	}

	return ll
}

func (i *LongLines) Lint(ctx context.Context, input string) error {
	const lintCode = "LT05"
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	// TODO
	ignoreCommentLines, _ := i.opts.settings[ignoreCommentLinesKey].(bool)
	ignoreCommentClauses, _ := i.opts.settings[ignoreCommentClausesKey].(bool)

	hasDefault := make(map[int]bool)
	commentLength := make(map[int]int)

	var err error
	var rows = make(map[int]int)
	for _, tok := range stream.GetAllTokens() {
		length := tok.GetStop() - tok.GetStart() + 1
		rows[tok.GetLine()] += length

		if tok.GetChannel() == antlr.TokenDefaultChannel {
			hasDefault[tok.GetLine()] = true
		} else {
			switch tok.GetTokenType() {
			case parser.PostgreSQLLexerNewline, parser.PostgreSQLLexerWhitespace:
			default:
				commentLength[tok.GetLine()] += length
			}
		}
	}

	for line, length := range rows {
		if ignoreCommentLines && !hasDefault[line] {
			continue
		}

		if length > i.getMaxLineLength() {
			if ignoreCommentClauses && hasDefault[line] && length-commentLength[line] <= i.getMaxLineLength() {
				continue
			}

			err = multierr.Append(err, fmt.Errorf(
				errFormat,
				line,
				1,
				lintCode,
				fmt.Errorf("%v (%d > %d)", ErrLongLine, length, i.getMaxLineLength()),
			))
		}
	}

	return err
}

func (i *LongLines) getMaxLineLength() int {
	const maxLineLengthDefault = 80

	if v, ok := i.opts.settings[maxLineLengthKey].(int); ok {
		return v
	}

	return maxLineLengthDefault
}
