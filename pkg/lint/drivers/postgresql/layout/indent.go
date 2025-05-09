package layout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode"
)

type Indent struct {
	opts options
}

func NewIndent(opts ...Option) *Indent {
	indent := &Indent{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&indent.opts)
	}

	return indent
}

func (i *Indent) Lint(ctx context.Context, input string) error {
	const indentUnitKey = "indent_unit"

	const tabSpaceSizeKey = "tab_space_size"

	var (
		indentUnit   = "space"
		tabSpaceSize = 4
	)

	if v, ok := i.opts.settings[indentUnitKey].(string); ok {
		indentUnit = v
	}

	if v, ok := i.opts.settings[tabSpaceSizeKey].(int); ok {
		tabSpaceSize = v
	}

	i.opts.logger.DebugContext(ctx, "check indents",
		slog.String("data", input),
		slog.String(indentUnitKey, indentUnit),
		slog.Any(tabSpaceSizeKey, tabSpaceSize),
	)

	lines := strings.Split(input, "\n")

	// Проверяем отступы для каждой строки
	for idx, line := range lines {
		if idx == 0 && strings.IndexFunc(line, unicode.IsSpace) == 0 {
			return fmt.Errorf("first line should not be indented")
		}

		// Пропускаем пустые строки
		if strings.TrimSpace(line) == "" {
			continue
		}

		// Получаем отступ
		indentPart := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		if indentPart == "" {
			continue // Нет отступа
		}

		switch indentUnit {
		case "space":
			// Проверяем наличие табуляции
			if strings.Contains(indentPart, "\t") {
				i.opts.logger.DebugContext(ctx, "tab indent symbol found",
					slog.Int("line", idx+1),
					slog.String("text", line),
				)

				return fmt.Errorf("expected indent of %d spaces", tabSpaceSize)
			}
			// Проверяем кратность количества пробелов
			if tabSpaceSize != len(indentPart) {
				i.opts.logger.DebugContext(ctx, "incorrect number of spaces in indentation",
					slog.Int("line", idx+1),
					slog.String("text", line),
					slog.Int("spaces_expect", tabSpaceSize),
					slog.Int("spaces_actual", len(indentPart)),
				)

				return fmt.Errorf("expected indent of %d spaces", tabSpaceSize)
			}
		case "tab":
			// Проверяем наличие пробелов
			for _, ch := range indentPart {
				if ch != '\t' {
					i.opts.logger.DebugContext(ctx, "space indent symbol found",
						slog.Int("line", idx+1),
						slog.String("text", line),
					)

					return errors.New("expected indent of tab")
				}
			}
		default:
			return fmt.Errorf("indent line %d: invalid indent unit %q", idx, indentUnit)
		}
	}

	return nil
}
