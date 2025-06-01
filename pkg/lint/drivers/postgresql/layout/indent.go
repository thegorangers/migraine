package layout

import (
	"context"
	"fmt"
	"log/slog"
	"unicode"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type Indent struct {
	opts options
}

func NewIndent(opts ...Option) *Indent {
	indent := &Indent{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&indent.opts)
	}

	return indent
}

func (i *Indent) Lint(ctx context.Context, input string) error {
	const lintCode = "LT02"
	var (
		indentUnit   = i.getUnitKey()
		tabSpaceSize = i.getTabSpaceSize()
	)

	i.opts.logger.DebugContext(ctx,
		"input data",
		slog.String("input", input),
		slog.String(indentUnitKey, indentUnit),
		slog.Any(tabSpaceSizeKey, tabSpaceSize),
		slog.String("code", lintCode),
	)

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	var err error

	tokens := stream.GetAllTokens()
	if len(tokens) > 0 {
		switch tokens[0].GetTokenType() {
		case
			parser.PostgreSQLParserNewline,
			parser.PostgreSQLParserWhitespace:
			return fmt.Errorf("%d %v", tokens[0].GetLine()+1, ErrLineHasIndented)
		}
	}

	var getPrevDefatultToken = func(idx int) int {
		for j := idx - 1; j >= 0; j-- {
			if tokens[j].GetChannel() == antlr.TokenDefaultChannel {
				return j
			}
		}

		return -1
	}

	var getPrevHiddenToken = func(idx int) int {
		for j := idx - 1; j >= 0; j-- {
			if tokens[j].GetChannel() == antlr.TokenHiddenChannel {
				return j
			}
		}

		return -1
	}

	var openParenIdx int
	var stack []int

	for key := range tokens {
		switch tokens[key].GetTokenType() {
		case parser.PostgreSQLParserOPEN_PAREN:
			stack = append(stack, key)
		case parser.PostgreSQLParserCLOSE_PAREN:
			if len(stack) == 0 {
				return ErrBracketsBalanceIsOff
			}

			openParenIdx, stack = stack[len(stack)-1], stack[:len(stack)-1]
			if tokens[openParenIdx].GetLine() == tokens[key].GetLine() {
				continue
			}

			prevDlt := getPrevDefatultToken(openParenIdx)
			if prevDlt == -1 && tokens[prevDlt].GetTokenType() != parser.PostgreSQLParserAS {
				continue
			}

			prevHdn := getPrevHiddenToken(key)
			stackLen := len(stack)
			if len(stack) == 0 && tokens[key].GetColumn() != 0 {
				err = multierr.Append(err, fmt.Errorf(
					errFormat,
					tokens[key].GetLine(),
					tokens[key].GetColumn()+1,
					lintCode,
					ErrLineHasIndented,
				))
			} else if tokens[prevHdn].GetTokenType() == parser.PostgreSQLParserWhitespace && len(tokens[prevHdn].GetText())%stackLen != 0 {
				err = multierr.Append(err, fmt.Errorf(
					errFormat,
					tokens[key].GetLine(),
					tokens[key].GetColumn()+1,
					lintCode,
					ErrBrokenIndents,
				))
			}
		case parser.PostgreSQLParserWhitespace:
			if tokens[key].GetColumn() == 0 {
				indent := tokens[key].GetText()[0]

				switch indentUnit {
				case identUnitSpace:
					if !unicode.Is(unicode.Zs, rune(indent)) || len(tokens[key].GetText()) != tabSpaceSize {
						err = multierr.Append(err, fmt.Errorf(
							errFormat,
							tokens[key].GetLine(),
							tokens[key].GetColumn()+1,
							lintCode,
							fmt.Errorf("expected indent of %d spaces", tabSpaceSize),
						))
					}
				case identUnitTab:
					if !unicode.Is(unicode.Cc, rune(indent)) {
						return ErrExpectedTabIndent
					}
				}
			}
		}
	}

	return err
}

func (i *Indent) getTabSpaceSize() int {
	if v, ok := i.opts.settings[tabSpaceSizeKey].(int); ok {
		return v
	}

	return 4
}

func (i *Indent) getUnitKey() string {
	if v, ok := i.opts.settings[indentUnitKey].(string); ok {
		return v
	}

	return identUnitSpace
}
