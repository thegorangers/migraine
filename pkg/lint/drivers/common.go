package drivers

import "context"

type Linter interface {
	Lint(ctx context.Context, input string) error
}
