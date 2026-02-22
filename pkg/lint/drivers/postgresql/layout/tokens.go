package layout

import (
	"github.com/antlr4-go/antlr/v4"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// hasHiddenNewlineToLeft scans hidden tokens leftward from the given token index.
// Returns true if a newline is found before any non-hidden token.
func hasHiddenNewlineToLeft(tokens antlr.TokenStream, tokenIndex int) bool {
	for j := tokenIndex - 1; j >= 0; j-- {
		tkn := tokens.Get(j)
		if tkn.GetChannel() != antlr.TokenHiddenChannel {
			return false
		}

		if tkn.GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}

// hasHiddenNewlineToRight scans hidden tokens rightward from the given token index.
// Returns true if a newline is found before any non-hidden token.
func hasHiddenNewlineToRight(tokens antlr.TokenStream, tokenIndex int) bool {
	for j := tokenIndex + 1; j < tokens.Size(); j++ {
		tkn := tokens.Get(j)
		if tkn.GetChannel() != antlr.TokenHiddenChannel {
			return false
		}

		if tkn.GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}
