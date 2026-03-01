package layout

import (
	"log/slog"

	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// newTokenStream creates a new ANTLR token stream from SQL input.
// Used by all linters as the base for either token-level or tree-based analysis.
func newTokenStream(input string) *antlr.CommonTokenStream {
	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)

	return antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
}

// parseSQL creates a token stream, parses the SQL input, and returns both the stream and parse tree.
// Used by tree-walking linters that need AST traversal.
func parseSQL(input string, logger *slog.Logger) (*antlr.CommonTokenStream, antlr.ParseTree) {
	stream := newTokenStream(input)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(logger))

	return stream, p.Root()
}
