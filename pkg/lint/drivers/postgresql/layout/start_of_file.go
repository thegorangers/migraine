package layout

import (
	"context"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type StartOfFile struct {
	opts options
}

type StartOfFileChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
	tokens antlr.TokenStream
}

func NewStartOfFile(opts ...Option) *StartOfFile {
	sof := &StartOfFile{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&sof.opts)
	}

	return sof
}

func (i *StartOfFile) Lint(ctx context.Context, input string) error {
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

func (c *StartOfFileChecker) ExitRoot(ctx *parser.RootContext) {
	const lintCode = "LT13"

	stmtBlockIndex := ctx.Stmtblock().GetStart().GetTokenIndex()
LOOP:
	for i := 0; i <= stmtBlockIndex; i++ {
		token := c.tokens.Get(i)
		switch token.GetTokenType() {
		case parser.PostgreSQLParserLineComment, parser.PostgreSQLParserBlockComment:
			break LOOP
		case parser.PostgreSQLParserNewline, parser.PostgreSQLParserWhitespace:
			c.Add(
				token.GetLine(),
				token.GetColumn()+1,
				lintCode,
				ErrFileInitial,
			)
			break LOOP
		}
	}
}
