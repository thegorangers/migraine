package linters

import (
	"context"
	"fmt"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type Walker interface {
	Walk(listener antlr.ParseTreeListener, t antlr.Tree)
}

type LayoutIndent struct {
	walker   Walker
	settings map[string]any
}

func NewLayoutIndent(walker Walker, settings map[string]any) *LayoutIndent {
	return &LayoutIndent{walker: walker, settings: settings}
}

func (l *LayoutIndent) Lint(ctx context.Context, input string) error {
	// TODO PostgreSQL specific
	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	p := parser.NewPostgreSQLParser(stream)

	var listener PostgreSQLListener
	l.walker.Walk(&listener, p.Root())

	if !listener.UsedIfNotExists {
		return fmt.Errorf("IF NOT EXISTS не используется")
	}

	fmt.Println("Обнаружено IF NOT EXISTS!")

	return nil
}
