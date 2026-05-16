package policy

import (
	"fmt"

	"go.uber.org/multierr"
)

const errFormat = "line %d, col %d, %s: %s"

type ErrorChecker struct {
	err error
}

func (c *ErrorChecker) Error() error { return c.err }

func (c *ErrorChecker) Add(line, col int, ruleCode string, msg error) {
	c.err = multierr.Append(c.err, fmt.Errorf(errFormat, line, col, ruleCode, msg))
}
