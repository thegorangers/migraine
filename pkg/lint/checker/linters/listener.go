package linters

import (
	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type PostgreSQLListener struct {
	*parser.BasePostgreSQLParserListener
	UsedIfNotExists bool
}

// EnterCreate_table_stmt вызывается при входе в правило create_table_stmt
func (l *PostgreSQLListener) EnterCreatestmt(ctx *parser.CreatestmtContext) {
	if ctx.IF_P() != nil && ctx.NOT() != nil && ctx.EXISTS() != nil {
		l.UsedIfNotExists = true
	}
}
