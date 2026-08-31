package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type Operators struct {
	opts options
}

type OperatorsChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener

	tokens       antlr.TokenStream
	linePosition string
}

func NewOperators(opts ...Option) *Operators {
	op := &Operators{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&op.opts)
	}

	return op
}

func (i *Operators) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	stream, tree := parseSQL(input, i.opts.logger)

	walker := antlr.NewParseTreeWalker()
	checker := &OperatorsChecker{
		tokens:                       stream,
		linePosition:                 i.getLinePosition(),
		ErrorChecker:                 ErrorChecker{err: nil},
		BasePostgreSQLParserListener: nil,
	}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (c *OperatorsChecker) ExitTarget_list(ctx *parser.Target_listContext) {
	list := ctx.AllTarget_el()
	if len(list) == 0 {
		return
	}

	for _, el := range list {
		c.err = multierr.Append(c.err, c.processingElement(el))
	}
}

func (c *OperatorsChecker) processingElement(el parser.ITarget_elContext) error {
	const lintCode = "LT03"

	var err error

	startIdx := el.GetStart().GetTokenIndex()
	stopIdx := el.GetStop().GetTokenIndex()

	for i := startIdx; i <= stopIdx; i++ {
		token := c.tokens.Get(i)

		if token.GetTokenType() == parser.PostgreSQLLexerSTAR && c.isWildcard(token) {
			continue
		}

		switch token.GetTokenType() {
		case
			parser.PostgreSQLLexerPLUS,
			parser.PostgreSQLLexerMINUS,
			parser.PostgreSQLLexerSTAR,
			parser.PostgreSQLLexerSLASH,
			parser.PostgreSQLLexerPERCENT,
			parser.PostgreSQLLexerCARET,
			parser.PostgreSQLLexerLT,
			parser.PostgreSQLLexerGT,
			parser.PostgreSQLLexerEQUAL,
			parser.PostgreSQLLexerLESS_EQUALS,
			parser.PostgreSQLLexerGREATER_EQUALS,
			parser.PostgreSQLLexerNOT_EQUALS:
			leftNL := hasHiddenNewlineToLeft(c.tokens, token.GetTokenIndex())
			rightNL := hasHiddenNewlineToRight(c.tokens, token.GetTokenIndex())

			switch c.linePosition {
			case linePositionLeading:
				if rightNL && !leftNL {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						token.GetLine(),
						token.GetColumn()+1,
						lintCode,
						ErrLeadingOperator,
					))
				}
			case linePositionTrailing:
				if leftNL && !rightNL {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						token.GetLine(),
						token.GetColumn()+1,
						lintCode,
						ErrTrailingOperator,
					))
				}
			}
		}
	}

	return err
}

func (i *Operators) getLinePosition() string {
	if v, ok := i.opts.settings[linePositionKey].(string); ok {
		return v
	}

	return linePositionLeading
}

func (c *OperatorsChecker) isWildcard(token antlr.Token) bool {
	if token == nil || token.GetTokenType() != parser.PostgreSQLLexerSTAR {
		return false
	}

	left := c.prevDefault(token.GetTokenIndex())
	right := c.nextDefault(token.GetTokenIndex())

	switch {
	case left == nil || right == nil,
		isSelectListLeftBoundary(left),
		isSelectListRightBoundary(right):
		return true
	}

	return false
}

func isSelectListLeftBoundary(t antlr.Token) bool {
	switch t.GetTokenType() {
	case
		parser.PostgreSQLLexerDOT,
		parser.PostgreSQLLexerSELECT,
		parser.PostgreSQLLexerDISTINCT,
		parser.PostgreSQLLexerCOMMA,
		parser.PostgreSQLLexerOPEN_PAREN:
		return true
	default:
		return false
	}
}

func isSelectListRightBoundary(t antlr.Token) bool {
	switch t.GetTokenType() {
	case parser.PostgreSQLLexerFROM,
		parser.PostgreSQLLexerCOMMA,
		parser.PostgreSQLLexerCLOSE_PAREN,
		parser.PostgreSQLLexerAS:
		return true
	default:
		return false
	}
}

func (c *OperatorsChecker) prevDefault(idx int) antlr.Token {
	for j := idx - 1; j >= 0; j-- {
		t := c.tokens.Get(j)
		if t.GetChannel() == antlr.TokenDefaultChannel {
			return t
		}
	}

	return nil
}

func (c *OperatorsChecker) nextDefault(idx int) antlr.Token {
	for j := idx + 1; j < c.tokens.Size(); j++ {
		t := c.tokens.Get(j)
		if t.GetChannel() == antlr.TokenDefaultChannel {
			return t
		}
	}

	return nil
}
