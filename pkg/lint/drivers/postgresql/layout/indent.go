package layout

import (
	"context"
	"fmt"
	"log/slog"

	"go.uber.org/multierr"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type Indent struct {
	opts options
}
type IndentChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
	tokens       antlr.TokenStream
	indentUnit   string
	tabSpaceSize int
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
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &IndentChecker{
		tokens:       stream,
		indentUnit:   i.getUnitKey(),
		tabSpaceSize: i.getTabSpaceSize(),
	}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (c *IndentChecker) ExitTableelementlist(ctx *parser.TableelementlistContext) {

	list := ctx.AllTableelement()
	if len(list) == 0 {
		return
	}

	for _, el := range list {
		c.err = multierr.Append(c.err, c.processingElement(el, 1))
	}
}

func (c *IndentChecker) ExitTarget_list(ctx *parser.Target_listContext) {
	list := ctx.AllTarget_el()
	if len(list) == 0 {
		return
	}

	var level = 1

	for _, el := range list {
		if len(list) > 1 {
			level = c.getLevel(el.GetStart().GetTokenIndex())
		}
		c.err = multierr.Append(c.err, c.processingElement(el, level))
	}
}

func (c *IndentChecker) processingElement(el antlr.ParserRuleContext, startLevel int) error {
	const lintCode = "LT02"
	const errPattern = "expected indent of %d %s, actual %d %s"

	var (
		err         error
		indentLevel = startLevel
		indentUnit  = "spaces"
		indentWidth = c.tabSpaceSize
	)

	if c.indentUnit == identUnitTab {
		indentUnit = "tabs"
		indentWidth = 1
	}

	firstToken := c.getFirstToken(el.GetStart().GetTokenIndex())
	for i := firstToken.GetTokenIndex(); i <= el.GetStop().GetTokenIndex(); i++ {
		tok := c.tokens.Get(i)

		switch tok.GetTokenType() {
		case parser.PostgreSQLParserWhitespace:
			if tok.GetColumn() != 0 {
				continue
			}

			lvl := indentLevel

			if t := c.firstNonWsSameLine(i); t != nil && t.GetTokenType() == parser.PostgreSQLParserCLOSE_PAREN {
				lvl--
			}
			if t := c.nextNonHiddenToken(i); t != nil &&
				t.GetTokenType() == parser.PostgreSQLParserCONSTRAINT &&
				firstToken.GetLine() != t.GetLine() {
				lvl++
			}
			if lvl < 0 {
				lvl = 0
			}

			expected := indentWidth * lvl
			actual := len(tok.GetText())
			if expected != actual {
				err = multierr.Append(err, fmt.Errorf(
					errFormat,
					tok.GetLine(),
					tok.GetColumn()+1,
					lintCode,
					fmt.Errorf(errPattern, expected, indentUnit, actual, indentUnit),
				))
			}
		case parser.PostgreSQLParserCLOSE_PAREN:
			if tok.GetColumn() == 0 {
				expected := indentWidth * (indentLevel - 1)
				if expected < 0 {
					expected = 0
				}
				if expected != 0 {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						tok.GetLine(),
						tok.GetColumn()+1,
						lintCode,
						fmt.Errorf(errPattern, expected, indentUnit, 0, indentUnit),
					))
				}
			}
			if indentLevel > 0 {
				indentLevel--
			}
		case parser.PostgreSQLParserOPEN_PAREN:
			indentLevel++
		}
	}

	return err
}

func (c *IndentChecker) firstNonWsSameLine(idx int) antlr.Token {
	for j := idx + 1; j < c.tokens.Size(); j++ {
		t := c.tokens.Get(j)
		if t.GetLine() != c.tokens.Get(idx).GetLine() {
			break
		}
		if t.GetTokenType() != parser.PostgreSQLParserWhitespace {
			return t
		}
	}
	return nil
}

func (c *IndentChecker) nextNonHiddenToken(idx int) antlr.Token {
	for j := idx + 1; j < c.tokens.Size(); j++ {
		t := c.tokens.Get(j)
		if t.GetChannel() == antlr.TokenDefaultChannel {
			return t
		}
	}
	return nil
}

func (i *Indent) getTabSpaceSize() int {
	const defaultTabSpaceSize = 4

	if v, ok := i.opts.settings[tabSpaceSizeKey].(int); ok {
		return v
	}

	return defaultTabSpaceSize
}

func (i *Indent) getUnitKey() string {
	if v, ok := i.opts.settings[indentUnitKey].(string); ok {
		return v
	}

	return identUnitSpace
}

func (c *IndentChecker) getFirstToken(idx int) antlr.Token {
	line := c.tokens.Get(idx).GetLine()
	for j := idx - 1; j >= 0; j-- {
		t := c.tokens.Get(j)
		if t != nil && t.GetColumn() == 0 && line == t.GetLine() {
			return t
		}
	}

	return nil
}

func (c *IndentChecker) getLevel(idx int) int {
	const baseLevel = 1
	var level int

	for i := idx - 1; i >= 0; i-- {
		t := c.tokens.Get(i)
		switch t.GetTokenType() {
		case parser.PostgreSQLParserOPEN_PAREN:
			level++
		case parser.PostgreSQLParserCLOSE_PAREN:
			level--
		}
	}

	return baseLevel + level
}
