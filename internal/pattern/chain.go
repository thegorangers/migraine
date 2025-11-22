package pattern

import (
	"context"

	"github.com/thegorangers/migraine/internal/domains"
)

type Chain interface {
	Execute(ctx context.Context, cl *domains.Changelog) error
	SetNext(ch Chain) Chain
}
