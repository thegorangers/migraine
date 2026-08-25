// Package sqltext answers questions about the text of a migration without
// executing it.
package sqltext

import (
	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// HasStatements reports whether sql contains anything a database would
// actually run — that is, at least one token that is not a comment and not
// whitespace.
//
// It is used to tell "this rollback was never written" from "this rollback is
// ready". The distinction matters because a down migration consisting of a
// placeholder comment executes without error and deletes the revision record,
// so a rollback that changed nothing reports success.
//
// The question is answered with the grammar's own lexer rather than by cutting
// out comment markers. Comment markers appear inside string literals and
// dollar-quoted bodies, and PostgreSQL block comments nest, so text-level
// stripping gets those wrong in both directions.
func HasStatements(sql string) bool {
	lexer := parser.NewPostgreSQLLexer(antlr.NewInputStream(sql))
	// Errors are irrelevant here: unparseable text still tokenises, and an
	// unparseable migration is not our business to diagnose at this point.
	lexer.RemoveErrorListeners()

	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	for _, token := range stream.GetAllTokens() {
		switch token.GetTokenType() {
		case antlr.TokenEOF,
			parser.PostgreSQLLexerLineComment,
			parser.PostgreSQLLexerBlockComment:
			continue
		}

		// Comments and whitespace sit on the hidden channel; anything left on
		// the default channel is something the server would execute.
		if token.GetChannel() == antlr.TokenDefaultChannel {
			return true
		}
	}

	return false
}
