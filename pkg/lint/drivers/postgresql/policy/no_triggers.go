package policy

import (
	"context"
	"errors"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

const RuleCodeNoTriggers = "PG02"

var ErrTriggerForbidden = errors.New(
	"CREATE TRIGGER forbidden — invariants live in usecase Go code, not in DB triggers",
)

type NoTriggers struct {
	opts options
}

func NewNoTriggers(opts ...Option) *NoTriggers {
	n := &NoTriggers{opts: defaultOptions()}
	for _, o := range opts {
		o.apply(&n.opts)
	}

	return n
}

type noTriggersChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
}

// EnterCreatetrigstmt catches both CREATE TRIGGER and CREATE CONSTRAINT
// TRIGGER — the PG grammar shares one production for both forms.
// CREATE EVENT TRIGGER has its own grammar rule (Createeventtrigstmt)
// but is out of scope for v0.4.0 (event triggers are rare in practice;
// add the listener method when there's a concrete need).
func (c *noTriggersChecker) EnterCreatetrigstmt(ctx *parser.CreatetrigstmtContext) {
	c.Add(ctx.GetStart().GetLine(), ctx.GetStart().GetColumn(), RuleCodeNoTriggers, ErrTriggerForbidden)
}

func (n *NoTriggers) Lint(_ context.Context, input string) error {
	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	p := parser.NewPostgreSQLParser(stream)
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &noTriggersChecker{
		ErrorChecker:                 ErrorChecker{err: nil},
		BasePostgreSQLParserListener: nil,
	}
	walker.Walk(checker, tree)

	return checker.Error()
}
