package config

// Config represents the migraine configuration structure
type Config struct {
	DSN      string                    `yaml:"dsn,omitempty"`
	Mode     string                    `yaml:"mode,omitempty"`
	Source   string                    `yaml:"source,omitempty"`
	Strategy string                    `yaml:"strategy,omitempty"`
	Dir      string                    `yaml:"dir,omitempty"`
	Strict   bool                      `yaml:"strict,omitempty"`
	Logger   *LoggerConfig             `yaml:"logger,omitempty"`
	Linters  map[string]map[string]any `yaml:"linters,omitempty"`
}

// LoggerConfig represents logger configuration
type LoggerConfig struct {
	Handler   string `yaml:"handler,omitempty"`
	Level     int    `yaml:"level,omitempty"`
	AddSource bool   `yaml:"add_source,omitempty"`
}
