package layout

import "errors"

const errFormat = "L:\t%d | P:\t%d | C:\t%s | %w"

const (
	// LT02
	indentUnitKey   = "indent_unit"
	tabSpaceSizeKey = "tab_space_size"
	identUnitSpace  = "space"
	identUnitTab    = "tab"

	// LT03|LT04
	linePositionKey      = "line_position"
	linePositionLeading  = "leading"
	linePositionTrailing = "trailing"

	// LT05
	maxLineLengthKey        = "max_line_length"
	maxLineLengthDefault    = 80
	ignoreCommentClausesKey = "ignore_comment_clauses"
	ignoreCommentLinesKey   = "ignore_comment_lines"
)

var (
	ErrTooManySpaces         = errors.New("expected only single space before function name identifier")
	ErrNeedSpaceAfterUsing   = errors.New("expected single whitespace between 'USING' keyword and start bracket '('")
	ErrTrailingWhitespace    = errors.New("unnecessary trailing whitespace")
	ErrMissingNewline        = errors.New("files must end with a single trailing newline")
	ErrHasSpaceAfterFunction = errors.New("function name not immediately followed by parenthesis")
	ErrExpectedLineBreak     = errors.New("expected line break and no indent before ')'")
	ErrBracketsBalanceIsOff  = errors.New("the balance of brackets is off")
	ErrLineHasIndented       = errors.New("line should not be indented")
	ErrExpectedTabIndent     = errors.New("expected indent of tab")
	ErrBrokenIndents         = errors.New("indents of nested elements are broken")
	ErrBlankLineAfterCTE     = errors.New("blank line expected but not found after CTE closing bracket")
)
