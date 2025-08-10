package layout

import (
	"context"
	"fmt"
	"github.com/antlr4-go/antlr/v4"
	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
	"log/slog"
)

type KeywordNewline struct {
	opts options
}

type KeywordNewlineChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
	tokens antlr.TokenStream
}

func NewKeywordNewline(opts ...Option) *KeywordNewline {
	kn := &KeywordNewline{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&kn.opts)
	}

	return kn
}

func (i *KeywordNewline) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &KeywordNewlineChecker{
		tokens: stream,
	}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (c *SetOperatorsChecker) ExitStmt(ctx *parser.StmtContext) {
	const lintCode = "LT14"

	for i := ctx.GetStart().GetTokenIndex(); i <= ctx.GetStop().GetTokenIndex(); i++ {
		token := c.tokens.Get(i)
		switch token.GetTokenType() {
		case
			parser.PostgreSQLParserINSERT,
			parser.PostgreSQLParserUPDATE,
			parser.PostgreSQLParserDELETE_P,
			parser.PostgreSQLParserSELECT,
			parser.PostgreSQLParserFROM,
			parser.PostgreSQLParserWHERE,
			parser.PostgreSQLParserLIMIT,
			parser.PostgreSQLParserOFFSET:
			if token.GetColumn() != 0 {
				c.Add(
					token.GetLine(),
					token.GetColumn()+1,
					lintCode,
					fmt.Errorf("the %s %w", token.GetText(), ErrKeywordNewLine),
				)
			}
		}

	}
}
