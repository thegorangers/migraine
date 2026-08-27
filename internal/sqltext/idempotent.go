package sqltext

import (
	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// UnguardedStatements returns the CREATE and DROP keywords in sql that carry
// no IF EXISTS / IF NOT EXISTS guard, in order of appearance.
//
// It exists for down migrations that cannot run inside a transaction. Those
// cannot commit together with their bookkeeping, so a failure between the two
// leaves the statement applied and the revision still recorded. The only thing
// that keeps such a rollback recoverable is being safe to replay, and an
// existence guard is what provides that.
//
// The scan is token-based and statement-scoped: a guard belonging to an
// earlier statement does not excuse a later one.
func UnguardedStatements(sql string) []string {
	lexer := parser.NewPostgreSQLLexer(antlr.NewInputStream(sql))
	lexer.RemoveErrorListeners()

	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	var (
		unguarded []string
		keyword   string // CREATE or DROP seen in the current statement
		guarded   bool
	)

	flush := func() {
		if keyword != "" && !guarded {
			unguarded = append(unguarded, keyword)
		}

		keyword, guarded = "", false
	}

	for _, token := range stream.GetAllTokens() {
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		switch token.GetTokenType() {
		case parser.PostgreSQLLexerSEMI:
			flush()
		case parser.PostgreSQLLexerCREATE:
			flush()

			keyword = "CREATE"
		case parser.PostgreSQLLexerDROP:
			flush()

			keyword = "DROP"
		case parser.PostgreSQLLexerEXISTS:
			// Reached as IF EXISTS or IF NOT EXISTS; either form is a guard.
			guarded = true
		}
	}

	flush()

	return unguarded
}
