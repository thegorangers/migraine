package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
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

	if err := checker.Error(); err != nil {
		return err
	}

	return nil
}

func (c *KeywordNewlineChecker) ExitStmt(ctx *parser.StmtContext) {
	const lintCode = "LT14"

	var lastKeywordLine int

	for i := ctx.GetStart().GetTokenIndex(); i <= ctx.GetStop().GetTokenIndex(); i++ {
		token := c.tokens.Get(i)
		if token == nil || token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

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

			if token.GetLine() == lastKeywordLine {
				c.Add(
					token.GetLine(),
					token.GetColumn()+1,
					lintCode,
					fmt.Errorf("the %s %w", token.GetText(), ErrKeywordNewLine),
				)
			}

			lastKeywordLine = token.GetLine()
		}

	}
}
