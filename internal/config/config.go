package config

import (
	"fmt"

	"github.com/spf13/viper"
)

func ProcessConfig(v *viper.Viper) error {
	fmt.Printf("config.ProcessConfig: %+v\n", v.AllSettings())
	return v.WriteConfig()
}
