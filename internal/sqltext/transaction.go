package sqltext

import (
	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// RequiresNoTransaction reports whether sql contains a statement PostgreSQL
// refuses to run inside a transaction block.
//
// Transactionality is a property of the SQL, so it is derived from the SQL
// rather than declared beside it. That matters most on the rollback path: the
// down migration is replayed from the copy stored in the database, at a moment
// when changelog.yml describes an older release and may not mention the
// migration at all. Deriving from the text that is about to run needs nothing
// else in reach.
//
// Detection is token-based: the word CONCURRENTLY inside a string literal, a
// comment or an identifier is not a keyword and must not decide.
//
// The list is deliberately short — these are the statements that actually turn
// up in migrations. An explicit `transactional:` in changelog.yml stays
// available as an override for anything not covered here.
func RequiresNoTransaction(sql string) bool {
	lexer := parser.NewPostgreSQLLexer(antlr.NewInputStream(sql))
	lexer.RemoveErrorListeners()

	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	var prev int

	for _, token := range stream.GetAllTokens() {
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		switch token.GetTokenType() {
		// CREATE/DROP/REINDEX ... CONCURRENTLY rebuilds an index without
		// holding a full lock, which is exactly what a transaction cannot
		// offer.
		case parser.PostgreSQLLexerCONCURRENTLY,
			parser.PostgreSQLLexerVACUUM:
			return true

		// CREATE/DROP DATABASE and TABLESPACE touch state outside the
		// current database; ALTER SYSTEM writes a configuration file.
		case parser.PostgreSQLLexerDATABASE, parser.PostgreSQLLexerTABLESPACE:
			if prev == parser.PostgreSQLLexerCREATE || prev == parser.PostgreSQLLexerDROP {
				return true
			}
		case parser.PostgreSQLLexerSYSTEM_P:
			if prev == parser.PostgreSQLLexerALTER {
				return true
			}
		}

		prev = token.GetTokenType()
	}

	return false
}
