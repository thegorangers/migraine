package layout

import (
	"context"
	"log/slog"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type SelectTargets struct {
	opts options
}

type SelectTargetsChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
	tokens         antlr.TokenStream
	wildcardPolicy string
}

func NewSelectTargets(opts ...Option) *SelectTargets {
	st := &SelectTargets{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&st.opts)
	}

	return st
}

func (i *SelectTargets) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &SelectTargetsChecker{
		tokens:         stream,
		wildcardPolicy: i.getWildcardPolicy(),
	}
	walker.Walk(checker, tree)

	return checker.Error()
}

func (i *SelectTargets) getWildcardPolicy() string {
	if v, ok := i.opts.settings[wildcardPolicyKey].(string); ok {
		return v
	}

	return wildcardPolicySingle
}

func (c *SelectTargetsChecker) ExitSimple_select_pramary(ctx *parser.Simple_select_pramaryContext) {
	list := extractTargetList(ctx)
	if list == nil {
		return
	}

	targets := list.AllTarget_el()
	switch len(targets) {
	case 0:
		return
	case 1:
		c.checkSingleTarget(ctx, targets[0])
	default:
		c.checkMultiTargets(ctx, targets)
	}
}

func extractTargetList(ctx *parser.Simple_select_pramaryContext) parser.ITarget_listContext {
	switch {
	case ctx.Target_list() != nil:
		return ctx.Target_list()
	case ctx.Target_list_() != nil && ctx.Target_list_().Target_list() != nil:
		return ctx.Target_list_().Target_list()
	}

	return nil
}

func (c *SelectTargetsChecker) checkSingleTarget(
	ctx *parser.Simple_select_pramaryContext,
	el parser.ITarget_elContext,
) {
	selectTok := ctx.SELECT().GetSymbol()
	start, stop := el.GetStart(), el.GetStop()

	switch {
	case isWildcard(el):
		if c.wildcardPolicy == wildcardPolicySingle && selectTok.GetLine() != start.GetLine() {
			c.report(ctx)
		}
		if c.wildcardPolicy == wildcardPolicyMultiple && selectTok.GetLine() == start.GetLine() {
			c.report(ctx)
		}
	case !isSingleLine(el):
		if selectTok.GetLine() == start.GetLine() {
			c.report(ctx)
		}
	default:
		if selectTok.GetLine() != start.GetLine() || selectTok.GetLine() != stop.GetLine() {
			c.report(ctx)
		}
	}
}

func (c *SelectTargetsChecker) checkMultiTargets(
	ctx *parser.Simple_select_pramaryContext,
	targets []parser.ITarget_elContext,
) {
	for _, tgt := range targets {
		start := tgt.GetStart()
		prev := c.prevDefaultToken(start.GetTokenIndex())
		if prev != nil && prev.GetLine() == start.GetLine() {
			c.report(ctx)
		}
	}
}

func (c *SelectTargetsChecker) prevDefaultToken(startIdx int) antlr.Token {
	for i := startIdx - 1; i >= 0; i-- {
		if tok := c.tokens.Get(i); tok.GetChannel() == antlr.TokenDefaultChannel {
			return tok
		}
	}

	return nil
}

func (c *SelectTargetsChecker) report(ctx antlr.ParserRuleContext) {
	const lintCode = "LT09"
	c.ErrorChecker.Add(ctx.GetStop().GetLine(), ctx.GetStop().GetColumn()+1, lintCode, ErrSelectTargetsNewline)
}

func isWildcard(tgt parser.ITarget_elContext) bool {
	return strings.TrimSpace(tgt.GetText()) == "*"
}

func isSingleLine(tgt parser.ITarget_elContext) bool {
	return tgt.GetStart().GetLine() == tgt.GetStop().GetLine()
}
