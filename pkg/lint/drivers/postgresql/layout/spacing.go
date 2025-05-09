package layout

import (
	"context"
	"errors"
	"log/slog"
	"strings"
)

var ErrTooManySpaces = errors.New("expected only single space before function name identifier")
var ErrNeedSpaceAfterUsing = errors.New("expected single whitespace between 'USING' keyword and start bracket '('")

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

// Lint ...
// Best practice
//
// Unless an indent or preceding a comment, whitespace should be a single space.
// There should also be no trailing whitespace at the ends of lines.
// There should be a space after USING so that it’s not confused for a function.
func (i *Spacing) Lint(ctx context.Context, input string) (err error) {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	lines := strings.Split(input, "\n")
	for idx, line := range lines {
		//line := strings.TrimLeftFunc(lines[idx], unicode.IsSpace)
		if spaceCount := maxConsecutiveSpaces(line); spaceCount > 1 {
			i.opts.logger.ErrorContext(ctx,
				ErrTooManySpaces.Error(),
				slog.String("line", line),
				slog.Int("line_number", idx+1),
				slog.Int("spaces", spaceCount),
			)
			if !errors.Is(err, ErrTooManySpaces) {
				err = errors.Join(err, ErrTooManySpaces)
			}
		}
		if strings.Contains(strings.ToLower(line), "using(") {
			i.opts.logger.ErrorContext(ctx,
				ErrNeedSpaceAfterUsing.Error(),
				slog.String("line", line),
				slog.Int("line_number", idx+1),
			)
			if !errors.Is(err, ErrNeedSpaceAfterUsing) {
				err = errors.Join(err, ErrNeedSpaceAfterUsing)
			}
		}
	}

	return err
}

func maxConsecutiveSpaces(s string) int {
	var maxCount int
	var count int

	for _, v := range s {
		switch v {
		case ' ':
			count++
			if count > maxCount {
				maxCount = count
			}
		default:
			count = 0
		}
	}

	return maxCount
}
