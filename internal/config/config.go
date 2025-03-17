package config

type MigraineConfig struct {
	Strategy string `yaml:"strategy"`
	DSN      string `yaml:"dsn"`
	Source   string `yaml:"source"`
	Mode     string `yaml:"mode"`
}
