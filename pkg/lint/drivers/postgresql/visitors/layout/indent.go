package layout

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

type Indent struct {
	settings map[string]any
	logger   *slog.Logger
}

func NewIndent(settings map[string]any, logger *slog.Logger) *Indent {
	return &Indent{
		settings: settings,
		logger:   logger,
	}
}

func (i *Indent) Lint(ctx context.Context, input string) error {
	const indentUnitKey = "indent_unit"
	const tabSpaceSizeKey = "tab_space_size"

	var (
		indentUnit   = "space"
		tabSpaceSize = 4
	)

	if v, ok := i.settings[indentUnitKey].(string); ok {
		indentUnit = v
	}

	if v, ok := i.settings[tabSpaceSizeKey].(int); ok {
		tabSpaceSize = v
	}

	i.logger.DebugContext(ctx, "проверка отступов",
		slog.String("data", input),
		slog.String(indentUnitKey, indentUnit),
		slog.Any(tabSpaceSizeKey, tabSpaceSize),
	)

	lines := strings.Split(input, "\n")

	// Проверяем отступы для каждой строки
	for idx, line := range lines {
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
				i.logger.DebugContext(ctx, "tab indent symbol found",
					slog.Int("line", idx+1),
					slog.String("text", line),
				)

				return fmt.Errorf("expected indent of %d spaces", tabSpaceSize)
			}
			// Проверяем кратность количества пробелов
			if len(indentPart)%int(tabSpaceSize) != 0 {
				i.logger.DebugContext(ctx, "incorrect number of spaces in indentation",
					slog.Int("line", idx+1),
					slog.String("text", line),
					slog.Int("spaces_expect", int(tabSpaceSize)),
					slog.Int("spaces_actual", len(indentPart)),
				)

				return fmt.Errorf("expected indent of %d spaces", tabSpaceSize)
			}
		case "tab":
			// Проверяем наличие пробелов
			for _, ch := range indentPart {
				if ch != '\t' {
					i.logger.DebugContext(ctx, "space indent symbol found",
						slog.Int("line", idx+1),
						slog.String("text", line),
					)

					return fmt.Errorf("expected indent of tab")
				}
			}
		default:
			return fmt.Errorf("indent line %d: invalid indent unit %q", idx, indentUnit)
		}
	}

	return nil
}
