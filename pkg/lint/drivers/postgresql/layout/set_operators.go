package layout

import (
	"context"
	"github.com/antlr4-go/antlr/v4"
	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
	"log/slog"
)

type SetOperators struct {
	opts options
}

type SetOperatorsChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
	tokens antlr.TokenStream
}

func NewSetOperators(opts ...Option) *SetOperators {
	so := &SetOperators{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&so.opts)
	}

	return so
}

func (i *SetOperators) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &SetOperatorsChecker{
		tokens: stream,
	}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (c *SetOperatorsChecker) ExitSelect_clause(ctx *parser.Select_clauseContext) {
	const lintCode = "LT11"

	for _, unionCtx := range ctx.AllUNION() {
		unionToken := unionCtx.GetSymbol()
		if !c.hasLeftHiddenToken(unionToken.GetTokenIndex()-1, parser.PostgreSQLLexerNewline) {
			c.Add(
				unionToken.GetLine(),
				unionToken.GetColumn()+1,
				lintCode,
				ErrSetOperatorFormatting,
			)
		}
	}
}

func (c *SetOperatorsChecker) hasLeftHiddenToken(idx int, token int) bool {
	return idx > -1 &&
		c.tokens.Get(idx).GetChannel() == antlr.TokenHiddenChannel &&
		c.tokens.Get(idx).GetTokenType() == token
}
