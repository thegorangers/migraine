package layout

import (
	"context"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type CTEBracket struct {
	opts options
}

type CTEBracketChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener

	tokens antlr.TokenStream
}

func NewCTEBracket(opts ...Option) *CTEBracket {
	cte := &CTEBracket{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&cte.opts)
	}

	return cte
}

// Lint ...
func (i *CTEBracket) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &CTEBracketChecker{tokens: stream, ErrorChecker: ErrorChecker{err: nil}, BasePostgreSQLParserListener: nil}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (c *CTEBracketChecker) ExitWith_clause(ctx *parser.With_clauseContext) {
	const lintCode = "LT07"

	for _, el := range ctx.Cte_list().AllCommon_table_expr() {
		if el.OPEN_PAREN().GetSymbol().GetLine() == el.CLOSE_PAREN().GetSymbol().GetLine() {
			continue
		}

		if el.Preparablestmt().GetStop().GetLine() == el.CLOSE_PAREN().GetSymbol().GetLine() {
			c.Add(
				el.CLOSE_PAREN().GetSymbol().GetLine(),
				el.CLOSE_PAREN().GetSymbol().GetColumn()+1,
				lintCode,
				ErrExpectedLineBreak,
			)
		}
	}
}
