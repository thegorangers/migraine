package config

import (
	"github.com/spf13/viper"
)

func ProcessConfig(v *viper.Viper) error {
	return v.WriteConfig()
}
