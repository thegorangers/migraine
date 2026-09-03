package config

import (
	"context"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql"
)

// configFlag and helpFlag name flags that never belong in the generated file:
// one names the file being generated, the other is cobra's own.
const (
	configFlag = "config"
	helpFlag   = "help"
	nameFlag   = "name"
)

const (
	defaultIndent        = 4
	defaultMaxLineLength = 80
	defaultFileMode      = 0o644
	indentForLinters     = 8
)

// Builder builds Config from various sources using functional options
type Builder struct {
	opts options
}

// NewBuilder creates a new Config builder with options
func NewBuilder(opts ...Option) *Builder {
	o := defaultOptions()

	for _, opt := range opts {
		opt.apply(&o)
	}

	return &Builder{
		opts: o,
	}
}

// Build creates a Config from the builder and writes it to file
// Returns error if building or writing fails
func (b *Builder) Build(ctx context.Context) error {
	cfg := b.buildConfig()

	return b.writeConfigToFile(ctx, cfg)
}

// buildConfig creates a Config struct from viper, excluding technical flags
func (b *Builder) buildConfig() *Config {
	var cfg Config

	if b.opts.viper == nil {
		return &cfg
	}

	// Only include values that are set and not in excluded list
	if dsn := b.opts.viper.GetString("dsn"); dsn != "" && !b.isExcluded("dsn") {
		cfg.DSN = dsn
	}

	if source := b.opts.viper.GetString("source"); source != "" && !b.isExcluded("source") {
		cfg.Source = source
	}

	if dir := b.opts.viper.GetString("dir"); dir != "" {
		cfg.Dir = dir
	}

	if strict := b.opts.viper.GetBool("strict"); strict {
		cfg.Strict = strict
	}

	// Logger configuration
	cfg.Logger = b.buildLogger()

	// Linters configuration
	cfg.Linters = b.buildLinters()

	return &cfg
}

// buildLogger builds logger configuration from viper
func (b *Builder) buildLogger() *LoggerConfig {
	if b.opts.viper == nil {
		return nil
	}

	loggerHandler := b.opts.viper.GetString("logger.handler")
	loggerLevel := b.opts.viper.GetInt("logger.level")
	loggerAddSource := b.opts.viper.GetBool("logger.add_source")

	if loggerHandler != "" || loggerLevel != 0 || loggerAddSource {
		return &LoggerConfig{
			Handler:   loggerHandler,
			Level:     loggerLevel,
			AddSource: loggerAddSource,
		}
	}

	return nil
}

// buildLinters builds linters configuration from viper
func (b *Builder) buildLinters() map[string]map[string]any {
	if b.opts.viper == nil {
		return nil
	}

	linters := b.opts.viper.GetStringMap("linters")
	if len(linters) == 0 {
		return nil
	}

	cfg := make(map[string]map[string]any)

	for key, value := range linters {
		if settingsMap, ok := value.(map[string]any); ok {
			cfg[key] = settingsMap
		}
	}

	return cfg
}

// isExcluded checks if a flag should be excluded from config using switch
func (b *Builder) isExcluded(flag string) bool {
	switch flag {
	case configFlag, helpFlag, nameFlag:
		return true
	default:
		return false
	}
}

// getLinterComment returns the comment for a linter rule
func (b *Builder) getLinterComment(linterName string) string {
	switch linterName {
	case postgresql.LayoutSpacing:
		return "# LT01 - Inappropriate spacing"
	case postgresql.LayoutIndent:
		return "# LT02 - Incorrect indentation"
	case postgresql.LayoutOperators:
		return "# LT03 - Operators should follow a standard for being before/after newlines"
	case postgresql.LayoutCommas:
		return "# LT04 - Commas should follow a standard for being before/after newlines"
	case postgresql.LayoutLongLines:
		return "# LT05 - Line is too long"
	case postgresql.LayoutFunctions:
		return "# LT06 - Function spacing"
	case postgresql.LayoutCTEBracket:
		return "# LT07 - CTE bracket positioning"
	case postgresql.LayoutCTENewline:
		return "# LT08 - CTE newlines"
	case postgresql.LayoutSelectTargets:
		return "# LT09 - SELECT targets should be on a new line unless there is only one select target"
	case postgresql.LayoutSelectModifiers:
		return "# LT10 - SELECT modifiers (e.g. DISTINCT) must be on the same line as SELECT"
	case postgresql.LayoutSetOperators:
		return "# LT11 - Set operators should be surrounded by newlines"
	case postgresql.LayoutEndOfFile:
		return "# LT12 - Files must end with a single trailing newline"
	case postgresql.LayoutStartOfFile:
		return "# LT13 - Files must not begin with newlines or whitespace"
	case postgresql.LayoutKeywordNewline:
		return "# LT14 - Inconsistent newline before keyword"
	case postgresql.LayoutNewlines:
		return "# LT15 - Multiple consecutive newlines"
	default:
		return ""
	}
}

// getLinterDefaults returns default values for a specific linter
func (b *Builder) getLinterDefaults(linterName string) map[string]any {
	switch linterName {
	case postgresql.LayoutSpacing:
		return map[string]any{
			"align_types":         false,
			"align_default":       false,
			"align_nullabilities": false,
		}
	case postgresql.LayoutIndent:
		return map[string]any{
			"indent_unit":    "space",
			"tab_space_size": defaultIndent,
		}
	case postgresql.LayoutOperators:
		return map[string]any{
			"line_position": "leading",
		}
	case postgresql.LayoutCommas:
		return map[string]any{
			"line_position": "trailing",
		}
	case postgresql.LayoutLongLines:
		return map[string]any{
			"max_line_length":        defaultMaxLineLength,
			"ignore_comment_clauses": true,
			"ignore_comment_lines":   true,
		}
	case postgresql.LayoutSelectTargets:
		return map[string]any{
			"wildcard_policy": "single",
		}
	default:
		return nil
	}
}

// getAllLinterNames returns all supported linter names
func (b *Builder) getAllLinterNames() []string {
	return []string{
		postgresql.LayoutSpacing,
		postgresql.LayoutIndent,
		postgresql.LayoutOperators,
		postgresql.LayoutCommas,
		postgresql.LayoutLongLines,
		postgresql.LayoutFunctions,
		postgresql.LayoutCTEBracket,
		postgresql.LayoutCTENewline,
		postgresql.LayoutSelectTargets,
		postgresql.LayoutSelectModifiers,
		postgresql.LayoutSetOperators,
		postgresql.LayoutEndOfFile,
		postgresql.LayoutStartOfFile,
		postgresql.LayoutKeywordNewline,
		postgresql.LayoutNewlines,
	}
}

// writeConfigToFile writes a Config to YAML file with comments
func (b *Builder) writeConfigToFile(ctx context.Context, cfg *Config) error {
	var sb strings.Builder

	sb.WriteString("# Migraine Configuration File\n")
	sb.WriteString("# Generated by 'migraine init'\n\n")

	// Write main config fields
	if cfg.DSN != "" {
		fmt.Fprintf(&sb, "dsn: %s\n", b.quoteIfNeeded(cfg.DSN))
	} else {
		sb.WriteString("# dsn: postgres://user:password@localhost:5432/dbname?sslmode=disable\n")
	}

	if cfg.Source != "" {
		fmt.Fprintf(&sb, "source: %s\n", cfg.Source)
	}

	if cfg.Dir != "" {
		fmt.Fprintf(&sb, "dir: %s\n", cfg.Dir)
	}

	if cfg.Strict {
		fmt.Fprintf(&sb, "strict: %t\n", cfg.Strict)
	}

	// Write logger section
	b.writeLoggerSection(&sb, cfg.Logger)

	// Write linters section
	b.writeLintersSection(ctx, &sb)

	// Write to file
	return os.WriteFile(b.opts.filename, []byte(sb.String()), defaultFileMode)
}

// writeLoggerSection writes the logger configuration section
func (b *Builder) writeLoggerSection(sb *strings.Builder, logger *LoggerConfig) {
	sb.WriteString("\nlogger:\n")

	if logger != nil && logger.Handler != "" {
		fmt.Fprintf(sb, "    handler: %s\n", logger.Handler)
	} else {
		sb.WriteString("    handler: json\n")
	}

	if logger != nil && logger.Level != 0 {
		fmt.Fprintf(sb, "    level: %d\n", logger.Level)
	} else {
		sb.WriteString("    # level: 0  # -4=DEBUG, 0=INFO, 4=WARN, 8=ERROR\n")
	}

	if logger != nil && logger.AddSource {
		fmt.Fprintf(sb, "    add_source: %t\n", logger.AddSource)
	}
}

// writeLintersSection writes the linters configuration section
func (b *Builder) writeLintersSection(_ context.Context, sb *strings.Builder) {
	sb.WriteString("\nlinters:\n")

	enabledLinters := b.opts.viper.GetStringMap("linters")

	// Write enabled linters with their settings
	if len(enabledLinters) > 0 {
		for _, linterName := range b.getAllLinterNames() {
			if settings, exists := enabledLinters[linterName]; exists {
				comment := b.getLinterComment(linterName)
				fmt.Fprintf(sb, "    %s: %s\n", linterName, comment)

				if settingsMap, ok := settings.(map[string]any); ok && len(settingsMap) > 0 {
					b.writeSettings(sb, settingsMap, indentForLinters)
				}
			}
		}
	}

	for _, linterName := range b.getAllLinterNames() {
		if _, exists := enabledLinters[linterName]; !exists {
			comment := b.getLinterComment(linterName)
			fmt.Fprintf(sb, "    # %s: %s\n", linterName, comment)

			if defaults := b.getLinterDefaults(linterName); defaults != nil {
				for key, value := range defaults {
					fmt.Fprintf(sb, "    #     %s: %v\n", key, value)
				}
			}
		}
	}
}

// writeSettings writes nested settings with proper indentation
func (b *Builder) writeSettings(sb *strings.Builder, settings map[string]any, indent int) {
	indentStr := strings.Repeat(" ", indent)

	for key, value := range settings {
		switch v := value.(type) {
		case map[string]any:
			fmt.Fprintf(sb, "%s%s:\n", indentStr, key)
			b.writeSettings(sb, v, indent+defaultIndent)
		case string:
			fmt.Fprintf(sb, "%s%s: %s\n", indentStr, key, b.quoteIfNeeded(v))
		case bool:
			fmt.Fprintf(sb, "%s%s: %t\n", indentStr, key, v)
		case int, int32, int64:
			fmt.Fprintf(sb, "%s%s: %d\n", indentStr, key, v)
		case float32, float64:
			fmt.Fprintf(sb, "%s%s: %v\n", indentStr, key, v)
		default:
			yamlBytes, err := yaml.Marshal(v)
			if err == nil {
				fmt.Fprintf(sb, "%s%s: %s\n", indentStr, key, strings.TrimSpace(string(yamlBytes)))
			}
		}
	}
}

// quoteIfNeeded adds quotes to a string if it contains special characters
func (b *Builder) quoteIfNeeded(s string) string {
	if strings.ContainsAny(s, " :@?&=") {
		return fmt.Sprintf("%q", s)
	}

	return s
}
