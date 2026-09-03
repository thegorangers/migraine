package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type SelectModifiers struct {
	opts options
}

type SelectModifiersChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener

	tokens antlr.TokenStream
}

func NewSelectModifiers(opts ...Option) *SelectModifiers {
	sm := &SelectModifiers{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&sm.opts)
	}

	return sm
}

func (i *SelectModifiers) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	stream, tree := parseSQL(input, i.opts.logger)

	walker := antlr.NewParseTreeWalker()
	checker := &SelectModifiersChecker{
		tokens:                       stream,
		ErrorChecker:                 ErrorChecker{err: nil},
		BasePostgreSQLParserListener: nil,
	}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (c *SelectModifiersChecker) ExitDistinct_clause(ctx *parser.Distinct_clauseContext) {
	const lintCode = "LT10"

	distinctToken := ctx.DISTINCT().GetSymbol()

	selectToken := c.getSelectToken(distinctToken.GetTokenIndex())
	if selectToken == nil {
		c.Add(
			distinctToken.GetLine(),
			distinctToken.GetColumn()+1,
			lintCode,
			fmt.Errorf("%s %w", "SELECT", ErrTokenNotFound),
		)

		return
	}

	if selectToken.GetLine() != distinctToken.GetLine() {
		c.Add(
			distinctToken.GetLine(),
			distinctToken.GetColumn()+1,
			lintCode,
			ErrSelectModifierFormat,
		)
	}
}

func (c *SelectModifiersChecker) getSelectToken(idx int) antlr.Token {
	for i := idx - 1; i >= 0; i-- {
		tok := c.tokens.Get(i)
		if tok.GetChannel() == antlr.TokenDefaultChannel && tok.GetTokenType() == parser.PostgreSQLParserSELECT {
			return tok
		}
	}

	return nil
}
