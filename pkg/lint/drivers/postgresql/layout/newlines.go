package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type Newlines struct {
	opts options
}

type NewlinesChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
	tokens     antlr.TokenStream
	maxBetween int
	maxInside  int
}

func NewNewlines(opts ...Option) *Newlines {
	n := &Newlines{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&n.opts)
	}

	return n
}

func (i *Newlines) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &NewlinesChecker{
		tokens:     stream,
		maxBetween: i.getMaxEmptyBetweenStmt(),
		maxInside:  i.getMaxEmptyInsideStmt(),
	}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (c *NewlinesChecker) ExitStmtmulti(ctx *parser.StmtmultiContext) {
	const lintCode = "LT15"

	var start, stop, prevStop int
	for i := range ctx.AllStmt() {
		stmt := ctx.Stmt(i)
		start, stop = stmt.GetStart().GetLine(), stmt.GetStop().GetLine()

		if semi := ctx.SEMI(i); semi != nil {
			stop = semi.GetSymbol().GetLine()
		}

		if prevStop-start-1 > c.maxBetween {
			c.Add(
				prevStop,
				0,
				lintCode,
				fmt.Errorf("%s: [%d:%d]", ErrTooManyBlankLines, prevStop, start),
			)
		}

		prevStop = stop
	}
}

func (c *NewlinesChecker) ExitStmt(ctx *parser.StmtContext) {
	const lintCode = "LT15"

	var newLines []antlr.Token

	for i := ctx.GetStart().GetTokenIndex(); i <= ctx.GetStop().GetTokenIndex(); i++ {
		token := c.tokens.Get(i)
		switch token.GetTokenType() {
		case
			parser.PostgreSQLParserNewline:
			newLines = append(newLines, token)
		default:
			if len(newLines)-1 > c.maxInside {
				c.Add(
					token.GetLine(),
					token.GetColumn()+1,
					lintCode,
					fmt.Errorf("%s: [%d:%d]", ErrTooManyBlankLines, newLines[0].GetLine(), newLines[len(newLines)-1].GetLine()),
				)
			}

			newLines = nil
		}
	}
}

func (i *Newlines) getMaxEmptyBetweenStmt() int {
	const defaultEmptyBetween = 2

	if v, ok := i.opts.settings[maxEmptyBetweenKey].(int); ok {
		return v
	}

	return defaultEmptyBetween
}

func (i *Newlines) getMaxEmptyInsideStmt() int {
	const defaultEmptyInside = 1

	if v, ok := i.opts.settings[maxEmptyInsideKey].(int); ok {
		return v
	}

	return defaultEmptyInside
}
