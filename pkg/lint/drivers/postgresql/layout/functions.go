package layout

import (
	"context"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type Functions struct {
	opts options
	*parser.BasePostgreSQLParserVisitor
}

func NewFunctions(opts ...Option) *Functions {
	f := &Functions{
		opts:                        defaultOptions(),
		BasePostgreSQLParserVisitor: &parser.BasePostgreSQLParserVisitor{},
	}

	for _, opt := range opts {
		opt.apply(&f.opts)
	}

	return f
}

func (i *Functions) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	tree := parser.NewPostgreSQLParser(stream).Root()
	result := i.Visit(tree)

	if err, ok := result.(error); ok {
		return err
	}

	return nil
}

func (i *Functions) Visit(tree antlr.ParseTree) any {
	return tree.Accept(i)
}

func (i *Functions) VisitRoot(ctx *parser.RootContext) any {
	const lintCode = "LT05"
	var err error

	if ctx.GetParser() != nil {
		//if tokenStream, ok := ctx.GetParser().GetTokenStream().(*antlr.CommonTokenStream); ok {
		//tokens := tokenStream.GetAllTokens()
		//for key := range tokens {
		// TODO implement me
		//}
		//}
	}

	return err
}
