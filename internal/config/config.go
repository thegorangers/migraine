package config

import (
	"os"
	"path"

	"github.com/Apologiz/migraine/internal/utils"

	"gopkg.in/yaml.v3"
)

const (
	configName = "config.yml"
)

type MigraineConfig struct {
	Strategy string `yaml:"strategy"`
	DSN      string `yaml:"dsn"`
	Source   string `yaml:"source"`
	Mode     string `yaml:"mode"`
}

func GetMigraineConfig() *MigraineConfig {
	configFilePath := path.Join(utils.GetPWD(), configName)

	if _, err := os.Stat(configFilePath); os.IsNotExist(err) {
		seedConfigFile()
	}

	var cfg *MigraineConfig

	cfg, err := parseConfig(configFilePath)
	if err != nil {
		panic("Couldn't parse config")
	}

	return cfg
}

func seedConfigFile() {
	file, err := os.Create(path.Join(utils.GetPWD(), configName))
	if err != nil {
		panic(err)
	}
	defer file.Close()

	configStr := `strategy: migraine
dsn: connect_str
source: source_path
mode: change-set`

	_, err = file.WriteString(configStr)
	if err != nil {
		panic(err)
	}
}

func parseConfig(filePath string) (*MigraineConfig, error) {
	var config *MigraineConfig

	// Открываем файл
	file, err := os.Open(filePath)
	if err != nil {
		return config, err
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	err = decoder.Decode(&config)
	if err != nil {
		return config, err
	}

	return config, nil
}
