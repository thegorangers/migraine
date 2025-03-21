package root

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const (
	StrategyFlag = "strategy"
	DSNFlag      = "dsn"
	SourceFlag   = "source"
	ModeFlag     = "mode"
	ConfigFlag   = "config"

	EnvPrefix = "MIGRAINE"
)

func NewCommand(_ context.Context, v *viper.Viper) (*cobra.Command, error) {
	const commandName = "migraine"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "The best medicine for migraine with migrations",
	}

	return cmd, setConfig(cmd, v)
}

func setConfig(cmd *cobra.Command, v *viper.Viper) error {
	var cfgFile string

	cmd.PersistentFlags().StringVarP(&cfgFile, ConfigFlag, "c", "migraine.yaml", "config file")
	cmd.PersistentFlags().String(StrategyFlag, "", "Migration strategy. migraine|golang-migrate|goose|etc")
	cmd.PersistentFlags().String(DSNFlag, "", "DSN string for your db")
	cmd.PersistentFlags().StringP(SourceFlag, "s", "", "Your migrations source type. file|s3|etc")
	cmd.PersistentFlags().StringP(ModeFlag, "m", "", "Migration mode. change-set|plain")

	v.BindPFlag(StrategyFlag, cmd.PersistentFlags().Lookup(StrategyFlag))
	v.BindPFlag(DSNFlag, cmd.PersistentFlags().Lookup(DSNFlag))
	v.BindPFlag(SourceFlag, cmd.PersistentFlags().Lookup(SourceFlag))
	v.BindPFlag(ModeFlag, cmd.PersistentFlags().Lookup(ModeFlag))

	v.SetDefault("strategy", "migraine")
	v.SetDefault("dsn", "postgres://postgres:postgres@localhost:5432/service_test?sslmode=disable")
	v.SetDefault("source", "file")
	v.SetDefault("mode", "change-set")

	v.SetConfigFile(cfgFile)

	v.SetEnvPrefix(EnvPrefix)
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return v.WriteConfig()
	}

	return nil
}
