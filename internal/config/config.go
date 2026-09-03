package config

// Config represents the migraine configuration structure
type Config struct {
	DSN     string                    `yaml:"dsn,omitempty"`
	Source  string                    `yaml:"source,omitempty"`
	Dir     string                    `yaml:"dir,omitempty"`
	Strict  bool                      `yaml:"strict,omitempty"`
	Logger  *LoggerConfig             `yaml:"logger,omitempty"`
	Linters map[string]map[string]any `yaml:"linters,omitempty"`
}

// LoggerConfig represents logger configuration
type LoggerConfig struct {
	Handler string `yaml:"handler,omitempty"`
	Level   int    `yaml:"level,omitempty"`
	//nolint:tagliatelle // add_source is the key people write in migraine.yml
	AddSource bool `yaml:"add_source,omitempty"`
}
