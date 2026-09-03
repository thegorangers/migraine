package policy

import (
	"context"
	"errors"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

const RuleCodeNoStoredRoutines = "PG03"

var ErrStoredRoutineForbidden = errors.New(
	"CREATE FUNCTION / PROCEDURE forbidden — business logic lives in Go usecases, not in the database",
)

type NoStoredRoutines struct {
	opts options
}

func NewNoStoredRoutines(opts ...Option) *NoStoredRoutines {
	n := &NoStoredRoutines{opts: defaultOptions()}
	for _, o := range opts {
		o.apply(&n.opts)
	}

	return n
}

type noStoredRoutinesChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
}

// EnterCreatefunctionstmt covers CREATE FUNCTION (any return type, any
// language) and CREATE PROCEDURE — the PG grammar groups both under a
// single production. This intentionally also catches functions returning
// `trigger`, closing the loophole where a CREATE FUNCTION's $$..$$ body
// is opaque to the no_dml AST walker.
func (c *noStoredRoutinesChecker) EnterCreatefunctionstmt(ctx *parser.CreatefunctionstmtContext) {
	c.Add(ctx.GetStart().GetLine(), ctx.GetStart().GetColumn(), RuleCodeNoStoredRoutines, ErrStoredRoutineForbidden)
}

func (n *NoStoredRoutines) Lint(_ context.Context, input string) error {
	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	p := parser.NewPostgreSQLParser(stream)
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &noStoredRoutinesChecker{
		ErrorChecker:                 ErrorChecker{err: nil},
		BasePostgreSQLParserListener: nil,
	}
	walker.Walk(checker, tree)

	return checker.Error()
}
