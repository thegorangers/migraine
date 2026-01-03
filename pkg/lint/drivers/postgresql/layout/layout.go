package layout

import "errors"

const errFormat = "L:\t%d | P:\t%d | C:\t%s | %w"

const (
	// LT01
	alignTypesKey         = "align_types"
	alignDefaultKey       = "align_default"
	alignNullabilitiesKey = "align_nullabilities"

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
	ignoreCommentClausesKey = "ignore_comment_clauses"
	ignoreCommentLinesKey   = "ignore_comment_lines"

	// LT09
	wildcardPolicyKey      = "wildcard_policy"
	wildcardPolicySingle   = "single"
	wildcardPolicyMultiple = "multiple"

	// LT15
	maxEmptyBetweenKey = "maximum_empty_lines_between_statements"
	maxEmptyInsideKey  = "maximum_empty_lines_inside_statements"
)

var (
	ErrTokenNotFound         = errors.New("token not found")
	ErrLongLine              = errors.New("line is too long")
	ErrLeadingOperator       = errors.New("expected only leading near line breaks")
	ErrTrailingOperator      = errors.New("expected only trailing near line breaks")
	ErrTooManySpaces         = errors.New("expected only single space before function name identifier")
	ErrTypesNotAligned       = errors.New("column types are not aligned")
	ErrDefaultNotAligned     = errors.New("DEFAULT clauses are not aligned")
	ErrNullabilityNotAligned = errors.New("nullability constraints are not aligned")
	ErrNeedSpaceAfterUsing   = errors.New("expected single whitespace between 'USING' keyword and start bracket '('")
	ErrTrailingWhitespace    = errors.New("unnecessary trailing whitespace")
	ErrMissingNewline        = errors.New("files must end with a single trailing newline")
	ErrHasSpaceAfterFunction = errors.New("function name not immediately followed by parenthesis")
	ErrExpectedLineBreak     = errors.New("expected line break and no indent before ')'")
	ErrBlankLineAfterCTE     = errors.New("blank line expected but not found after CTE closing bracket")
	ErrSelectTargetsNewline  = errors.New("select targets should be on a new line unless there is only one select target")
	ErrSelectModifierFormat  = errors.New("SELECT modifiers (e.g. DISTINCT) must be on the same line as SELECT")
	ErrSetOperatorFormatting = errors.New("set operators should always have a line break both before and after")
	ErrFileInitial           = errors.New("files must not begin with newlines or whitespace")
	ErrKeywordNewLine        = errors.New("keyword should always start a new line")
	ErrTooManyBlankLines     = errors.New("too many consecutive blank lines")
)
