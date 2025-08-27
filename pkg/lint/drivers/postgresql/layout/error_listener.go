package layout

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
)

type ErrorListener struct {
	*antlr.DefaultErrorListener
	logger *slog.Logger
}

func NewErrorListener(logger *slog.Logger) *ErrorListener {
	return &ErrorListener{logger: logger}
}

func (e *ErrorListener) SyntaxError(
	_ antlr.Recognizer, _ interface{}, line, column int, msg string, _ antlr.RecognitionException,
) {
	const lintCode = "CMN"
	e.logger.Error(fmt.Errorf(
		errFormat,
		line,
		column+1,
		lintCode,
		errors.New(msg),
	).Error())
}
