package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type Spacing struct {
	opts options
}

func NewSpacing(opts ...Option) *Spacing {
	s := &Spacing{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&s.opts)
	}

	return s
}

// positionRange represents a range of column positions on a specific line
type positionRange struct {
	line     int
	colStart int
	colEnd   int
}

// positionRangeSet is a collection of position ranges where multi-space is allowed
type positionRangeSet struct {
	ranges []positionRange
}

func (s *positionRangeSet) contains(line, col int) bool {
	for _, r := range s.ranges {
		if r.line == line && col >= r.colStart && col <= r.colEnd {
			return true
		}
	}

	return false
}

func (s *positionRangeSet) add(line, colStart, colEnd int) {
	s.ranges = append(s.ranges, positionRange{line, colStart, colEnd})
}

// columnInfo holds information about a column definition for alignment checking
type columnInfo struct {
	name            string
	nameEndCol      int
	typeStartCol    int
	typeEndCol      int
	defaultStartCol int // -1 if no DEFAULT
	defaultEndCol   int
	nullStartCol    int // -1 if no NOT NULL/NULL
	nullEndCol      int
	line            int
}

// SpacingChecker is an AST walker that checks table column alignment
type SpacingChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener

	tokens             antlr.TokenStream
	alignTypes         bool
	alignDefault       bool
	alignNullabilities bool
	allowedRanges      *positionRangeSet
}

// Lint checks for proper spacing in SQL code.
// Best practice:
// - Unless an indent or preceding a comment, whitespace should be a single space
// - There should be no trailing whitespace at the ends of lines
// - There should be a space after USING so that it's not confused for a function
func (i *Spacing) Lint(ctx context.Context, input string) error {
	const lintCode = "LT01"

	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	stream := newTokenStream(input)

	// Run AST-based alignment check first to build allowed ranges
	allowedRanges := i.checkTableAlignment(ctx, input, stream)

	// Now fill stream for token-based checks
	stream.Fill()

	var err error

	tokens := stream.GetAllTokens()

	for key := range tokens {
		token := tokens[key]

		switch token.GetTokenType() {
		case parser.PostgreSQLLexerWhitespace:
			// Skip whitespace at the beginning of a line (indentation)
			if token.GetColumn() == 0 {
				continue
			}

			// Skip whitespace after a newline (indentation)
			if key > 0 && tokens[key-1].GetTokenType() == parser.PostgreSQLLexerNewline {
				continue
			}

			text := token.GetText()

			// Check for multiple spaces (should be single space unless indentation or allowed alignment)
			if len(text) > 1 {
				// Skip whitespace before comments (inline comments can have alignment spacing)
				if key+1 < len(tokens) && (tokens[key+1].GetTokenType() == parser.PostgreSQLLexerLineComment ||
					tokens[key+1].GetTokenType() == parser.PostgreSQLLexerBlockComment) {
					continue
				}

				// Check if this multi-space is allowed (alignment)
				if !allowedRanges.contains(token.GetLine(), token.GetColumn()) {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						token.GetLine(),
						token.GetColumn()+1,
						lintCode,
						ErrTooManySpaces,
					))
				}
			}

			// Check for trailing whitespace (whitespace before newline)
			if key+1 < len(tokens) && tokens[key+1].GetTokenType() == parser.PostgreSQLLexerNewline {
				err = multierr.Append(err, fmt.Errorf(
					errFormat,
					token.GetLine(),
					token.GetColumn()+1,
					lintCode,
					ErrTrailingWhitespace,
				))
			}

		case parser.PostgreSQLLexerUSING:
			// Check that USING is followed by a space before '('
			// USING (a) is correct, USING(a) is incorrect
			if key+1 < len(tokens) && tokens[key+1].GetTokenType() == parser.PostgreSQLLexerOPEN_PAREN {
				// No whitespace between USING and '(' - this is an error
				err = multierr.Append(err, fmt.Errorf(
					errFormat,
					tokens[key+1].GetLine(),
					tokens[key+1].GetColumn()+1,
					lintCode,
					ErrNeedSpaceAfterUsing,
				))
			}
		}
	}

	return err
}

func (i *Spacing) getAlignTypes() bool {
	if v, ok := i.opts.settings[alignTypesKey].(bool); ok {
		return v
	}

	return false
}

func (i *Spacing) getAlignDefault() bool {
	if v, ok := i.opts.settings[alignDefaultKey].(bool); ok {
		return v
	}

	return false
}

func (i *Spacing) getAlignNullabilities() bool {
	if v, ok := i.opts.settings[alignNullabilitiesKey].(bool); ok {
		return v
	}

	return false
}

// checkTableAlignment parses the SQL as AST and checks for table column alignment
func (i *Spacing) checkTableAlignment(_ context.Context, _ string, stream antlr.TokenStream) *positionRangeSet {
	// Use the same stream for parsing to ensure consistent token positions
	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &SpacingChecker{
		tokens:                       stream,
		alignTypes:                   i.getAlignTypes(),
		alignDefault:                 i.getAlignDefault(),
		alignNullabilities:           i.getAlignNullabilities(),
		allowedRanges:                &positionRangeSet{ranges: nil},
		ErrorChecker:                 ErrorChecker{err: nil},
		BasePostgreSQLParserListener: nil,
	}
	walker.Walk(checker, tree)

	return checker.allowedRanges
}

// ExitCreatestmt is called when the walker exits a CREATE TABLE statement
func (c *SpacingChecker) ExitCreatestmt(ctx *parser.CreatestmtContext) {
	// Extract table element list
	opttablelist := ctx.Opttableelementlist()
	if opttablelist == nil {
		// This is not a table with columns (e.g., CREATE TABLE ... AS SELECT)
		return
	}

	tableElementList := opttablelist.Tableelementlist()
	if tableElementList == nil {
		return
	}

	// Type assertion needed because Tableelementlist() returns interface
	tableElemListCtx, ok := tableElementList.(*parser.TableelementlistContext)
	if !ok {
		return
	}

	columns := c.extractColumnDefs(tableElemListCtx)
	if len(columns) == 0 {
		return // No columns
	}

	// Check alignment and build allowed ranges
	c.checkTypeAlignment(columns)
	c.checkDefaultAlignment(columns)
	c.checkNullabilityAlignment(columns)
}

// ExitAltertablestmt is called when the walker exits an ALTER TABLE statement
func (c *SpacingChecker) ExitAltertablestmt(ctx *parser.AltertablestmtContext) {
	// Extract ALTER TABLE commands
	cmds := ctx.Alter_table_cmds()
	if cmds == nil {
		return
	}

	// Get all ALTER TABLE commands
	cmdList := cmds.AllAlter_table_cmd()
	if len(cmdList) == 0 {
		return
	}

	// Extract column definitions from ADD COLUMN commands
	var columns []columnInfo

	for _, cmd := range cmdList {
		// Check if this is an ADD COLUMN command
		if cmd.ADD_P() == nil || cmd.COLUMN() == nil {
			continue
		}

		// Get column definition
		colDefIface := cmd.ColumnDef()
		if colDefIface == nil {
			continue
		}

		colDef, ok := colDefIface.(*parser.ColumnDefContext)
		if !ok {
			continue
		}

		// Extract column info (same logic as CREATE TABLE)
		colidCtx := colDef.Colid()
		if colidCtx == nil {
			continue
		}

		nameToken := colidCtx.GetStart()
		nameText := colidCtx.GetText()

		typenameCtx := colDef.Typename()
		if typenameCtx == nil {
			continue
		}

		typeStart := typenameCtx.GetStart()
		typeStop := typenameCtx.GetStop()

		col := columnInfo{
			name:            nameText,
			nameEndCol:      nameToken.GetColumn() + len(nameText),
			typeStartCol:    typeStart.GetColumn(),
			typeEndCol:      typeStop.GetColumn() + len(typeStop.GetText()),
			defaultStartCol: -1,
			defaultEndCol:   0,
			nullStartCol:    -1,
			nullEndCol:      0,
			line:            nameToken.GetLine(),
		}

		c.extractConstraintPositions(colDef, &col)
		columns = append(columns, col)
	}

	if len(columns) == 0 {
		return
	}

	// Check alignment for ADD COLUMN statements
	c.checkTypeAlignment(columns)
	c.checkDefaultAlignment(columns)
	c.checkNullabilityAlignment(columns)
}

// extractColumnDefs extracts column information from table element list
func (c *SpacingChecker) extractColumnDefs(list *parser.TableelementlistContext) []columnInfo {
	var columns []columnInfo

	elements := list.AllTableelement()
	for _, elem := range elements {
		// Check if this is a column definition (not a constraint)
		colDefIface := elem.ColumnDef()
		if colDefIface == nil {
			continue
		}

		// Type assertion needed
		colDef, ok := colDefIface.(*parser.ColumnDefContext)
		if !ok {
			continue
		}

		// Extract column name
		colidCtx := colDef.Colid()
		if colidCtx == nil {
			continue
		}

		nameToken := colidCtx.GetStart()
		nameText := colidCtx.GetText()

		// Extract type
		typenameCtx := colDef.Typename()
		if typenameCtx == nil {
			continue
		}

		typeStart := typenameCtx.GetStart()
		typeStop := typenameCtx.GetStop()

		col := columnInfo{
			name:            nameText,
			nameEndCol:      nameToken.GetColumn() + len(nameText),
			typeStartCol:    typeStart.GetColumn(),
			typeEndCol:      typeStop.GetColumn() + len(typeStop.GetText()),
			defaultStartCol: -1,
			defaultEndCol:   0,
			nullStartCol:    -1,
			nullEndCol:      0,
			line:            nameToken.GetLine(),
		}

		// Extract DEFAULT and NOT NULL positions from colquallist
		c.extractConstraintPositions(colDef, &col)

		columns = append(columns, col)
	}

	return columns
}

// extractConstraintPositions extracts DEFAULT and NULL constraint positions
func (c *SpacingChecker) extractConstraintPositions(colDef *parser.ColumnDefContext, col *columnInfo) {
	qualListCtx := colDef.Colquallist()
	if qualListCtx == nil {
		return
	}

	for _, qual := range qualListCtx.AllColconstraint() {
		elem := qual.Colconstraintelem()
		if elem == nil {
			continue
		}

		// Check for DEFAULT
		if elem.DEFAULT() != nil {
			defaultToken := elem.DEFAULT().GetSymbol()

			col.defaultStartCol = defaultToken.GetColumn()
			if elem.GetStop() != nil {
				col.defaultEndCol = elem.GetStop().GetColumn() + len(elem.GetStop().GetText())
			}
		}

		// Check for NOT NULL or NULL
		if elem.NOT() != nil {
			notToken := elem.NOT().GetSymbol()

			col.nullStartCol = notToken.GetColumn()
			if elem.GetStop() != nil {
				col.nullEndCol = elem.GetStop().GetColumn() + len(elem.GetStop().GetText())
			}
		} else if elem.NULL_P() != nil {
			nullToken := elem.NULL_P().GetSymbol()

			col.nullStartCol = nullToken.GetColumn()
			if elem.GetStop() != nil {
				col.nullEndCol = elem.GetStop().GetColumn() + len(elem.GetStop().GetText())
			}
		}
	}
}

// checkTypeAlignment checks if column types are aligned
func (c *SpacingChecker) checkTypeAlignment(columns []columnInfo) {
	if !c.alignTypes {
		// If alignment is disabled, allow any spacing
		for _, col := range columns {
			c.allowedRanges.add(col.line, col.nameEndCol, col.typeStartCol)
		}

		return
	}

	// Find all unique type start positions
	positions := make(map[int]int) // position -> count
	for _, col := range columns {
		positions[col.typeStartCol]++
	}

	if len(positions) == 1 {
		// All aligned! Allow these spaces
		for _, col := range columns {
			c.allowedRanges.add(col.line, col.nameEndCol, col.typeStartCol)
		}

		return
	}

	// Not aligned - report error
	var expectedCol int

	maxCount := 0
	for pos, count := range positions {
		if count > maxCount {
			expectedCol = pos
			maxCount = count
		}
	}

	// Report error for columns that don't match
	for _, col := range columns {
		if col.typeStartCol != expectedCol {
			c.Add(
				col.line,
				1,
				"LT01",
				fmt.Errorf("column '%s' type not aligned (expected column %d, found %d): %w",
					col.name, expectedCol, col.typeStartCol, ErrTypesNotAligned),
			)
		}
	}
}

// checkDefaultAlignment checks if DEFAULT clauses are aligned
func (c *SpacingChecker) checkDefaultAlignment(columns []columnInfo) {
	// Filter to columns with DEFAULT
	var withDefault []columnInfo

	for _, col := range columns {
		if col.defaultStartCol >= 0 {
			withDefault = append(withDefault, col)
		}
	}

	if len(withDefault) == 0 {
		return // No defaults to check
	}

	if !c.alignDefault {
		// If alignment is disabled, allow any spacing
		for _, col := range withDefault {
			c.allowedRanges.add(col.line, col.typeEndCol, col.defaultStartCol)
		}

		return
	}

	// Check alignment
	positions := make(map[int]int)
	for _, col := range withDefault {
		positions[col.defaultStartCol]++
	}

	if len(positions) == 1 {
		// All aligned!
		for _, col := range withDefault {
			c.allowedRanges.add(col.line, col.typeEndCol, col.defaultStartCol)
		}

		return
	}

	// Not aligned - report error
	var expectedCol int

	maxCount := 0
	for pos, count := range positions {
		if count > maxCount {
			expectedCol = pos
			maxCount = count
		}
	}

	for _, col := range withDefault {
		if col.defaultStartCol != expectedCol {
			c.Add(
				col.line,
				1,
				"LT01",
				fmt.Errorf("column '%s' DEFAULT not aligned (expected column %d, found %d): %w",
					col.name, expectedCol, col.defaultStartCol, ErrDefaultNotAligned),
			)
		}
	}
}

// checkNullabilityAlignment checks if NOT NULL/NULL keywords are aligned
func (c *SpacingChecker) checkNullabilityAlignment(columns []columnInfo) {
	// Filter to columns with NOT NULL or NULL
	var withNull []columnInfo

	for _, col := range columns {
		if col.nullStartCol >= 0 {
			withNull = append(withNull, col)
		}
	}

	if len(withNull) == 0 {
		return
	}

	if !c.alignNullabilities {
		// If alignment is disabled, allow any spacing
		for _, col := range withNull {
			// Determine where spacing starts (after type, or after default if it comes before null)
			spacingStart := col.typeEndCol
			if col.defaultEndCol > 0 && col.defaultStartCol < col.nullStartCol {
				// DEFAULT comes before NOT NULL
				spacingStart = col.defaultEndCol
			}

			c.allowedRanges.add(col.line, spacingStart, col.nullStartCol)
		}

		return
	}

	// Check alignment
	positions := make(map[int]int)
	for _, col := range withNull {
		positions[col.nullStartCol]++
	}

	if len(positions) == 1 {
		// All aligned!
		for _, col := range withNull {
			spacingStart := col.typeEndCol
			if col.defaultEndCol > 0 && col.defaultStartCol < col.nullStartCol {
				// DEFAULT comes before NOT NULL
				spacingStart = col.defaultEndCol
			}

			c.allowedRanges.add(col.line, spacingStart, col.nullStartCol)
		}

		return
	}

	// Not aligned - report error
	var expectedCol int

	maxCount := 0
	for pos, count := range positions {
		if count > maxCount {
			expectedCol = pos
			maxCount = count
		}
	}

	for _, col := range withNull {
		if col.nullStartCol != expectedCol {
			c.Add(
				col.line,
				1,
				"LT01",
				fmt.Errorf("column '%s' nullability not aligned (expected column %d, found %d): %w",
					col.name, expectedCol, col.nullStartCol, ErrNullabilityNotAligned),
			)
		}
	}
}
