// Package policy implements workspace-policy linters for migration files.
//
// Unlike layout/* (SQLFluff-style style/whitespace rules), policy rules
// enforce semantic invariants: where business logic may live, what kinds
// of SQL statements migrations may contain. Rules are opt-in via the
// linters: config or via the --strict flag.
package policy

import (
	"context"
	"errors"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

const RuleCodeNoDML = "PG01"

var (
	ErrInsertForbidden   = errors.New("INSERT forbidden — migrations must be DDL-only")
	ErrUpdateForbidden   = errors.New("UPDATE forbidden — migrations must be DDL-only")
	ErrDeleteForbidden   = errors.New("DELETE forbidden — migrations must be DDL-only")
	ErrMergeForbidden    = errors.New("MERGE forbidden — migrations must be DDL-only")
	ErrCopyFromForbidden = errors.New("COPY FROM forbidden — bulk data ingest belongs in a seed CLI")
)

type NoDML struct {
	opts options
}

func NewNoDML(opts ...Option) *NoDML {
	n := &NoDML{opts: defaultOptions()}
	for _, o := range opts {
		o.apply(&n.opts)
	}

	return n
}

type noDMLChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
}

func (c *noDMLChecker) EnterInsertstmt(ctx *parser.InsertstmtContext) {
	c.Add(ctx.GetStart().GetLine(), ctx.GetStart().GetColumn(), RuleCodeNoDML, ErrInsertForbidden)
}

func (c *noDMLChecker) EnterUpdatestmt(ctx *parser.UpdatestmtContext) {
	c.Add(ctx.GetStart().GetLine(), ctx.GetStart().GetColumn(), RuleCodeNoDML, ErrUpdateForbidden)
}

func (c *noDMLChecker) EnterDeletestmt(ctx *parser.DeletestmtContext) {
	c.Add(ctx.GetStart().GetLine(), ctx.GetStart().GetColumn(), RuleCodeNoDML, ErrDeleteForbidden)
}

func (c *noDMLChecker) EnterMergestmt(ctx *parser.MergestmtContext) {
	c.Add(ctx.GetStart().GetLine(), ctx.GetStart().GetColumn(), RuleCodeNoDML, ErrMergeForbidden)
}

// EnterCopystmt distinguishes COPY FROM (bulk ingest, forbidden) from
// COPY TO (read-only, allowed). The PG grammar exposes the direction via
// the copy_from sub-rule: ctx.Copy_from() returns nil for COPY TO at the
// top level; when non-nil, the sub-rule's FROM() vs TO() tokens
// discriminate the direction inside.
func (c *noDMLChecker) EnterCopystmt(ctx *parser.CopystmtContext) {
	cf := ctx.Copy_from()
	if cf == nil {
		return
	}

	if cf.FROM() != nil {
		c.Add(ctx.GetStart().GetLine(), ctx.GetStart().GetColumn(), RuleCodeNoDML, ErrCopyFromForbidden)
	}
}

func (n *NoDML) Lint(_ context.Context, input string) error {
	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	p := parser.NewPostgreSQLParser(stream)
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &noDMLChecker{
		ErrorChecker:                 ErrorChecker{err: nil},
		BasePostgreSQLParserListener: nil,
	}
	walker.Walk(checker, tree)

	return checker.Error()
}
